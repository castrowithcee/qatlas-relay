package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
	"github.com/castrowithcee/qatlas-relay/internal/releasefake"
)

// programEnv makes the test binary act as the newly installed program: the self-update runs the program it just
// installed, and here that program is a copy of the test binary.
const programEnv = "QRELAY_TEST_AS_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(programEnv) != "" {
		// Log the arguments next to the program, then run the real command.
		if f, err := os.OpenFile(os.Args[0]+".steps", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.WriteString(strings.Join(os.Args[1:], " ") + "\n")
			_ = f.Close()
		}
		os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// updateEnv installs a copy of the test binary as the running program at version running and serves tags, signed
// by signer, from a fake release server. It returns the installed program.
func updateEnv(t *testing.T, running string, signer, trusted ssh.Signer, tags ...string) string {
	t.Helper()
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	name := "qrelay"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(t.TempDir(), "bin", name)
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, self, 0o755); err != nil {
		t.Fatal(err)
	}
	var releases []releasefake.Release
	for _, tag := range tags {
		releases = append(releases, releasefake.Release{Tag: tag, Program: self})
	}
	srv := releasefake.New(t, signer, releases...)
	old := updateHost
	t.Cleanup(func() { updateHost = old })
	updateHost = func() (update.Host, error) {
		return update.Host{API: srv.API(), Keys: []ssh.PublicKey{trusted.PublicKey()}, Executable: exe, Version: running}, nil
	}
	t.Setenv(state.RootEnv, t.TempDir())
	t.Setenv(programEnv, "1")
	return exe
}

func steps(t *testing.T, exe string) string {
	t.Helper()
	b, err := os.ReadFile(exe + ".steps")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdateRefusedInDevelopmentBuild(t *testing.T) {
	for _, flag := range []string{"--yes", "--check", "--list"} {
		code, _, errOut := run(t, "update", flag)
		if code == 0 || !strings.Contains(errOut, "development build") {
			t.Fatalf("%s: code %d, stderr %q", flag, code, errOut)
		}
	}
}

func TestUpdateInstallsAndRunsTransitions(t *testing.T) {
	signer := releasetest.NewSigner(t)
	exe := updateEnv(t, "v0.1.0", signer, signer, "v0.1.1", "v0.1.0")
	code, out, errOut := run(t, "--output", "json", "update", "--yes")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["version"] != "v0.1.1" || got["updated"] != true {
		t.Fatalf("output %q, err %v", out, err)
	}
	// The new program ran the transition step with the previous version appended.
	if got := steps(t, exe); got != "update migrate v0.1.0\n" {
		t.Fatalf("transition step arguments %q", got)
	}
	if runtime.GOOS != "windows" {
		man, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "..", "share", "man", "man1", "qrelay.1"))
		if err != nil || !strings.Contains(string(man), "v0.1.1") {
			t.Fatalf("manpage %q, err %v", man, err)
		}
	}
}

func TestUpdateCheckAndListChangeNothing(t *testing.T) {
	signer := releasetest.NewSigner(t)
	exe := updateEnv(t, "v0.1.0", signer, signer, "v0.2.0-rc.1", "v0.1.1", "v0.1.0")
	code, out, _ := run(t, "--output", "json", "update", "--check")
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || got["version"] != "v0.1.1" ||
		got["update_available"] != true || got["updated"] != false {
		t.Fatalf("code %d, output %q, err %v", code, out, err)
	}
	code, out, _ = run(t, "--output", "json", "update", "--list")
	var list []struct {
		Version                      string
		Installed, Older, Prerelease bool
	}
	if err := json.Unmarshal([]byte(out), &list); code != 0 || err != nil || len(list) != 3 ||
		list[0].Version != "v0.2.0-rc.1" || !list[0].Prerelease || list[1].Version != "v0.1.1" || !list[2].Installed {
		t.Fatalf("code %d, output %q, err %v", code, out, err)
	}
	if s := steps(t, exe); s != "" {
		t.Fatalf("the new program ran: %q", s)
	}
}

func TestUpdateUpToDate(t *testing.T) {
	signer := releasetest.NewSigner(t)
	exe := updateEnv(t, "v0.1.1", signer, signer, "v0.1.1")
	code, out, _ := run(t, "update", "--yes")
	if code != 0 || !strings.Contains(out, "up to date") || steps(t, exe) != "" {
		t.Fatalf("code %d, output %q", code, out)
	}
}

func TestUpdateToOlderAndPrereleaseNeedExplicitVersion(t *testing.T) {
	signer := releasetest.NewSigner(t)
	exe := updateEnv(t, "v0.1.1", signer, signer, "v0.2.0-rc.1", "v0.1.1", "v0.1.0")
	if code, out, _ := run(t, "update", "--yes"); code != 0 || !strings.Contains(out, "up to date") {
		t.Fatalf("the release candidate was taken: code %d, output %q", code, out)
	}
	for _, tag := range []string{"v0.1.0", "v0.2.0-rc.1"} {
		if code, _, errOut := run(t, "update", "--version", tag, "--yes"); code != 0 {
			t.Fatalf("%s: code %d, stderr %q", tag, code, errOut)
		}
	}
	if got := steps(t, exe); got != strings.Repeat("update migrate v0.1.1\n", 2) {
		t.Fatalf("transition step arguments %q", got)
	}
}

func TestUpdateUnknownVersionIsUsageError(t *testing.T) {
	signer := releasetest.NewSigner(t)
	updateEnv(t, "v0.1.0", signer, signer, "v0.1.1")
	if code, _, _ := run(t, "update", "--version", "v9.9.9", "--yes"); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
}

func TestUpdateRefusesUntrustedSignature(t *testing.T) {
	exe := updateEnv(t, "v0.1.0", releasetest.NewSigner(t), releasetest.NewSigner(t), "v0.1.1")
	before, _ := os.ReadFile(exe)
	code, _, errOut := run(t, "update", "--yes")
	after, _ := os.ReadFile(exe)
	if code == 0 || string(before) != string(after) || steps(t, exe) != "" {
		t.Fatalf("code %d, stderr %q: an unverified release changed the installation", code, errOut)
	}
}

func TestMigrateFailureTellsWhetherItWasTakenBack(t *testing.T) {
	for _, c := range []struct {
		err      error
		reverted bool
	}{
		{&transition.RunError{ID: "x", Err: errors.New("boom"), RolledBack: true}, true},
		{&transition.RunError{ID: "x", Err: errors.New("boom")}, false},
		{transition.ErrBackupsKept, false},
		{transition.ErrLogDamaged, true},
	} {
		exit, ok := errors.AsType[*cobracli.Exit](migrateFailure(c.err))
		if ok != c.reverted || ok && exit.Code != selfupdate.ExitTransitionReverted {
			t.Errorf("%v: reverted %v, want %v", c.err, ok, c.reverted)
		}
	}
}

func TestMigrateRepeats(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	for range 2 {
		if code, _, errOut := run(t, "update", "migrate", "v0.1.0"); code != 0 {
			t.Fatalf("code %d, stderr %q", code, errOut)
		}
	}
}
