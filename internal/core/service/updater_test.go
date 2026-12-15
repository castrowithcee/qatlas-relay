//go:build !windows

package service

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestUpdaterComesWithTheFirstServiceAndGoesWithTheLast(t *testing.T) {
	f := newFakeHost(t)
	for _, role := range roles {
		f.users[Name(role)] = "998"
		if done, err := f.install(t.Context(), role); err != nil || done.Updater != UpdaterName || done.NoUpdater != "" {
			t.Fatalf("got %+v, err %v", done, err)
		}
	}
	off := "systemctl disable --quiet --now qrelay-update.timer"
	f.take()
	if _, err := f.remove(t.Context(), state.RoleServer); err != nil || slices.Contains(f.take(), off) {
		t.Fatalf("the job went before the last service, err %v", err)
	}
	if _, err := f.remove(t.Context(), state.RoleClient); err != nil || !slices.Contains(f.take(), off) {
		t.Fatalf("the job is left, err %v", err)
	}
	if left, err := os.ReadDir(filepath.Join(f.root, "usr/local/lib/systemd/system")); err != nil || len(left) != 0 {
		t.Fatalf("left %v, err %v", left, err)
	}
}

// The job would run whatever someone else puts in the place of the program.
func TestNoUpdaterForAProgramThatOthersChange(t *testing.T) {
	f := newFakeHost(t)
	if _, err := f.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	f.users[Name(state.RoleClient)] = "998"
	f.secure = func(string) error { return errors.New("others can change it") }
	done, err := f.install(t.Context(), state.RoleClient)
	if err != nil || done.Updater != "" || done.NoUpdater != "others can change it" || f.manager().hasUpdater(t.Context()) {
		t.Fatalf("got %+v, err %v", done, err)
	}
}

func TestOnlyAdminsChange(t *testing.T) {
	if err := onlyAdminsChange("/"); err != nil {
		t.Skipf("the root folder of this machine does not belong to root alone: %v", err)
	}
	path := filepath.Join(t.TempDir(), "qrelay")
	if err := os.WriteFile(path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	// The temporary folder lies below one that everyone writes to, also for root.
	if err := onlyAdminsChange(path); err == nil {
		t.Fatal("a program of a user counts as safe")
	}
}

func TestUpdaterTakesOverItsNewFiles(t *testing.T) {
	f := newFakeHost(t)
	if _, err := f.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	files := f.manager().updaterCompanions()
	f.take()
	result := selfupdate.Result{Latest: "v1.1.0", Updated: true, Companions: []string{files[1].Path}}
	if err := f.restart(t.Context(), f.program(), result); err != nil {
		t.Fatal(err)
	}
	if got := f.take(); !slices.Equal(got, []string{"systemctl restart qrelay", "systemctl daemon-reload", "systemctl restart qrelay-update.timer"}) {
		t.Fatalf("commands %q", got)
	}
}

func TestLaunchdUpdater(t *testing.T) {
	f, _ := daemonHost(t)
	m := f.manager()
	load := "/bin/launchctl bootstrap system " + filepath.Join(f.root, "Library/LaunchDaemons/qrelay-update.plist")
	unload := "/bin/launchctl bootout system/qrelay-update"
	if m.hasUpdater(t.Context()) {
		t.Fatal("a job without a setup")
	}
	for _, want := range [][]string{{load}, {unload, load}} {
		if err := m.installUpdater(t.Context()); err != nil || !slices.Equal(f.calls, want) {
			t.Fatalf("commands %q, want %q, err %v", f.calls, want, err)
		}
		f.take()
	}
	if files := f.companions(f.program()); len(files) != 2 || files[1].Entry != "Library/LaunchDaemons/qrelay-update.plist" {
		t.Fatalf("got %+v", files)
	}
	if err := m.removeUpdater(t.Context()); err != nil || !slices.Equal(f.take(), []string{unload}) || m.hasUpdater(t.Context()) {
		t.Fatalf("the job is left, err %v", err)
	}
}

// What the job may do on Linux: it writes to /usr/local and its own folder, never to the folder of a service.
func TestUpdaterUnit(t *testing.T) {
	files, err := updaterFiles()
	if err != nil {
		t.Fatal(err)
	}
	unit := strings.Split(string(files["lib/systemd/system/qrelay-update.service"]), "\n")
	for _, line := range []string{"ExecStart=/usr/local/bin/qrelay " + strings.Join(updaterArguments, " "), "ProtectSystem=strict",
		"ReadWritePaths=/usr/local", "StateDirectory=qrelay-update", "PrivateTmp=yes", "ProtectHome=yes", "NoNewPrivileges=yes"} {
		if !slices.Contains(unit, line) {
			t.Errorf("the unit lacks %q", line)
		}
	}
	if n := strings.Count(strings.Join(unit, "\n"), "ReadWritePaths="); n != 1 {
		t.Errorf("%d lines open folders", n)
	}
	plist := string(files["Library/LaunchDaemons/qrelay-update.plist"])
	if want := "<string>update</string>\n\t\t<string>auto</string>\n\t\t<string>run</string>"; !strings.Contains(plist, want) {
		t.Errorf("the property list does not call the job: %s", plist)
	}
}
