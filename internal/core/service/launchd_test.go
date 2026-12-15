//go:build !windows

package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice/launchd"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const launchdRunning = "system/qrelay = {\n\tactive count = 1\n\tstate = running\n\n\tendpoints = {\n\t\tstate = waiting\n\t}\n\tpid = 42\n}\n"

// The release archive carries the file in units, so an update replaces the installed one.
func TestPlistIsTheOneOfTheKit(t *testing.T) {
	want, err := launchd.Plist(daemon(state.RoleClient))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := unitFiles.ReadFile("units/qrelay.plist"); err != nil || string(got) != string(want) {
		t.Fatalf("units/qrelay.plist is not the property list of the service, err %v", err)
	}
}

func TestLaunchdCondition(t *testing.T) {
	for print, want := range map[string]Condition{
		launchdRunning: Running,
		"x = {\n\tstate = spawn scheduled\n\tlast exit code = (never exited)\n}\n":              Starting,
		"x = {\n\tstate = spawn scheduled\n\tlast exit code = 0\n}\n":                           Starting,
		"x = {\n\tstate = spawn scheduled\n\tlast exit code = 1\n}\n":                           Failed,
		"x = {\n\tstate = not running\n\tlast terminating signal = Killed: 9\n}\n":              Failed,
		"x = {\n\tstate = running\n\tlast exit code = 1\n\tlast terminating signal = Term\n}\n": Running,
		"": Unknown,
	} {
		if got := launchdCondition(print); got != want {
			t.Errorf("%q: %s, want %s", print, got, want)
		}
	}
}

// daemonHost is a fake host under macOS whose client service is installed.
func daemonHost(t *testing.T) (*fakeHost, launchd.Paths) {
	t.Helper()
	f := newFakeHost(t)
	f.goos, f.show = "darwin", launchdRunning
	f.chown = func(_ *os.Root, name string, uid, gid int) error {
		call := "chown " + strconv.Itoa(uid)
		if gid != uid {
			call += ":" + strconv.Itoa(gid)
		}
		f.calls = append(f.calls, call+" "+name)
		return nil
	}
	p := daemons{f.host}.paths(state.RoleClient)
	text, err := unitFiles.ReadFile("units/qrelay.plist")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Dir(p.Plist), p.State} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.WriteFile(p.Plist, text, 0o644), os.WriteFile(filepath.Join(p.State, "state.db"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	return f, p
}

func TestLaunchdUpdate(t *testing.T) {
	f, p := daemonHost(t)
	files := f.companions(f.program())
	if len(files) != 1 || files[0].Path != p.Plist || files[0].Entry != launchd.PlistEntry("qrelay") {
		t.Fatalf("got %+v", files)
	}
	if err := f.restart(t.Context(), f.program(), selfupdate.Result{Latest: "v1.1.0", Updated: true}); err != nil {
		t.Fatal(err)
	}
	if got, want := f.take(), []string{"/bin/launchctl kickstart -k system/qrelay"}; !slices.Equal(got, want) {
		t.Fatalf("commands %q, want %q", got, want)
	}
}

func TestLaunchdChannel(t *testing.T) {
	f, _ := daemonHost(t)
	e := localipc.ServiceEndpoint{Dir: filepath.Join(f.root, "var", "db", "qrelay-admins"), ServiceUser: "_qrelay", Group: "qrelay-admins"}
	var group string
	record := f.run
	f.run = func(ctx context.Context, name string, args ...string) (string, error) {
		_, _ = record(ctx, name, args...)
		switch {
		case name == dscl && group == "", args[1] == "checkmember" && !strings.Contains(group, "member"):
			return "", errors.New("exit status 64")
		case name == dscl:
			return "PrimaryGroupID: 501\n", nil
		case args[1] == "create":
			group = "empty"
		case args[1] == "edit":
			group = "with member"
		}
		return "", nil
	}
	const read, check = dscl + " . -read /Groups/qrelay-admins PrimaryGroupID", dseditgroup + " -o checkmember -m _qrelay qrelay-admins"
	for _, want := range [][]string{
		{read, dseditgroup + " -o create qrelay-admins", read, check,
			dseditgroup + " -o edit -a _qrelay -t user qrelay-admins", "chown 300:501 ."},
		{read, check, "chown 300:501 ."},
	} {
		if err := (daemons{f.host}).openChannel(t.Context(), e, 300); err != nil {
			t.Fatal(err)
		}
		if got := f.take(); !slices.Equal(got, want) {
			t.Fatalf("commands %q, want %q", got, want)
		}
		if info, err := os.Stat(e.Dir); err != nil || info.Mode().Perm() != 0o750 {
			t.Fatalf("folder %v, err %v", info, err)
		}
	}
	f.endpoint = func(state.Role) localipc.ServiceEndpoint { return e }
	if _, err := f.remove(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	if ok, err := exists(e.Dir); ok || err != nil {
		t.Fatalf("the folder of the channel is left, err %v", err)
	}
}

func TestLaunchdRemoveKeepsTheStateForRoot(t *testing.T) {
	f, p := daemonHost(t)
	dir, err := f.remove(t.Context(), state.RoleClient)
	if err != nil || dir != p.State {
		t.Fatalf("state %q, err %v", dir, err)
	}
	if got := f.take(); !slices.Contains(got, "/bin/launchctl bootout system/qrelay") ||
		!strings.HasSuffix(strings.Join(got, ";"), "chown 0 .;chown 0 state.db") {
		t.Fatalf("commands %q", got)
	}
	_, err = f.remove(t.Context(), state.RoleClient)
	wantCode(t, err, output.CodeNotFound)
}

func TestOwnRefusesAFileWithAnotherName(t *testing.T) {
	f, p := daemonHost(t)
	other := filepath.Join(f.root, "other")
	if err := errors.Join(os.WriteFile(other, nil, 0o600), os.Link(other, filepath.Join(p.State, "linked"))); err != nil {
		t.Fatal(err)
	}
	err := f.own(p.State, 0)
	if got := f.take(); err == nil || !slices.Equal(got, []string{"chown 0 .", "chown 0 state.db"}) {
		t.Fatalf("got %q, err %v, want every file but the linked one and an error", got, err)
	}
}

func TestAwaitRunning(t *testing.T) {
	f, _ := daemonHost(t)
	if err := f.awaitRunning(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	f.show = "x = {\n\tstate = spawn scheduled\n\tlast exit code = 1\n}\n"
	if err := f.awaitRunning(t.Context(), state.RoleClient); err == nil {
		t.Fatal("a service that keeps failing counts as running")
	}
}

func TestOnlyLinuxRunsTheServer(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		wantCode(t, supported(goos, state.RoleServer), output.CodeInvalidRequest)
		if err := supported(goos, state.RoleClient); err != nil {
			t.Error(err)
		}
	}
	if err := supported("linux", state.RoleServer); err != nil {
		t.Error(err)
	}
}
