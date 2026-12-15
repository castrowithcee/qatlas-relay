//go:build !windows

package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestSetupAndUpdateExcludeEachOther(t *testing.T) {
	f := newFakeHost(t)
	dir, err := state.UpdatesDir(state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	release, err := LockProgram(t.Context(), dir, state.ModeSystem, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockProgram(t.Context(), dir, state.ModeSystem, 0); !errors.Is(err, ErrInstalling) {
		t.Fatalf("got %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lockPoll)
	defer cancel()
	_, installErr := f.install(ctx, state.RoleClient)
	_, removeErr := f.remove(ctx, state.RoleClient)
	if calls := f.take(); !errors.Is(installErr, context.DeadlineExceeded) || !errors.Is(removeErr, context.DeadlineExceeded) || len(calls) != 0 {
		t.Fatalf("the service changed during an update: %q, err %v, %v", calls, installErr, removeErr)
	}
	// The setup goes on once the update has ended.
	time.AfterFunc(lockPoll, release)
	if _, err := f.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
}

// The process of the previous release would put its units beside the new program.
func TestNoSetupByAReplacedProgram(t *testing.T) {
	f := newFakeHost(t)
	f.replaced = func() bool { return true }
	if _, err := f.install(t.Context(), state.RoleClient); err == nil || len(f.take()) != 0 {
		t.Fatalf("got %v", err)
	}
}

func TestReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qrelay")
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(name, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(path)
	file := FileOf(path)
	if Replaced(path, file) {
		t.Fatal("the same file counts as another one")
	}
	write(path + ".new")
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	if !Replaced(path, file) || !Replaced(path, nil) {
		t.Fatal("the new file was not seen")
	}
}

func TestUpdaterGoesAlthoughTheRemovalFails(t *testing.T) {
	f := newFakeHost(t)
	if _, err := f.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.manager().companions(state.RoleClient)[0].Path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.remove(t.Context(), state.RoleClient); err == nil || f.manager().hasUpdater(t.Context()) {
		t.Fatalf("the job is left without a service, err %v", err)
	}
}

// A service that starts just after the look at it must already have the new unit.
func TestUpdateReadsTheUnitBeforeTheLook(t *testing.T) {
	f := newFakeHost(t)
	if _, err := f.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	f.take()
	run := f.run
	f.show = "ActiveState=inactive\n"
	f.run = func(ctx context.Context, name string, args ...string) (string, error) {
		out, err := run(ctx, name, args...)
		if args[0] == "daemon-reload" {
			f.show = "ActiveState=activating\n" // it starts for the first time meanwhile
		}
		return out, err
	}
	m := f.manager()
	result := selfupdate.Result{Latest: "v1.1.0", Updated: true, Companions: []string{m.companions(state.RoleClient)[0].Path}}
	if err := m.restart(t.Context(), state.RoleClient, result); err != nil {
		t.Fatal(err)
	}
	if got := f.take(); !slices.Equal(got, []string{"systemctl daemon-reload", "systemctl restart qrelay"}) {
		t.Fatalf("commands %q", got)
	}
}

func TestRolesThatStartedDuringAFailedUpdateRestart(t *testing.T) {
	f := newFakeHost(t)
	for _, role := range roles {
		f.accounts[Name(role)] = "998"
		if _, err := f.install(t.Context(), role); err != nil {
			t.Fatal(err)
		}
	}
	f.take()
	if err := f.restartStarted(t.Context(), f.program(), "v1.0.0", []state.Role{state.RoleServer}); err != nil {
		t.Fatal(err)
	}
	if got := f.take(); !slices.Equal(got, []string{"systemctl restart qrelay-server"}) {
		t.Fatalf("commands %q", got)
	}
}
