//go:build !windows

package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/userservice"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// switchHost is a fake host whose user has a client that never really runs. The steps with administrator rights run in
// this process, unless refuse names the one that fails.
type switchHost struct {
	*fakeHost
	own    *fakeUser
	steps  []Step
	refuse Step
}

func newSwitchHost(t *testing.T) *switchHost {
	t.Helper()
	f := newFakeHost(t)
	program := filepath.Join(f.root, "home", ".local", "bin", "qrelay")
	s := &switchHost{fakeHost: f, own: &fakeUser{t: t, silent: true, paths: userservice.Paths{Program: program}}}
	if err := errors.Join(os.MkdirAll(filepath.Dir(program), 0o700), os.WriteFile(program, []byte("program"), 0o755)); err != nil {
		t.Fatal(err)
	}
	f.user = func() (userManager, error) { return s.own, nil }
	f.installAs = func(ctx context.Context, _ string) error {
		return errors.Join(s.own.Install(ctx), s.own.Restart(ctx))
	}
	f.elevate = func(program string, args ...string) error {
		step := Step(args[2])
		s.steps = append(s.steps, step)
		if step == s.refuse {
			return errors.New("no rights")
		}
		h := s.host
		h.executable = func() (string, error) { return program, nil }
		from := ""
		if len(args) > 4 {
			from = args[4]
		}
		if err := h.move(t.Context(), step, args[3], from); err != nil {
			return errors.Join(err, report(args[3], err))
		}
		return nil
	}
	return s
}

// key returns the key of the machine in the state of a client, or nothing where there is none.
func (s *switchHost) key(mode state.Mode) string {
	s.own.t.Helper()
	dir, err := state.Dir(state.RoleClient, mode)
	if err != nil {
		s.own.t.Fatal(err)
	}
	if there, err := state.Exists(dir); err != nil || !there {
		return ""
	}
	return machineKey(s.own.t, mode)
}

// machineKey opens the state of a client, which makes one where there is none.
func machineKey(t *testing.T, mode state.Mode) string {
	t.Helper()
	store, err := state.Open(state.RoleClient, mode)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	key, err := client.MachineKey(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	return string(key.Encode())
}

// wantOnly checks that one client is set up and that it alone holds the key.
func (s *switchHost) wantOnly(mode state.Mode, key string) {
	t := s.own.t
	t.Helper()
	system := s.manager().condition(t.Context(), state.RoleClient) != NotInstalled
	if system != (mode == state.ModeSystem) || s.own.installed != (mode == state.ModeUser) {
		t.Fatalf("service of the system %v, client of the user %v, want only %s", system, s.own.installed, mode)
	}
	other := state.ModeUser
	if mode == state.ModeUser {
		other = state.ModeSystem
	}
	if s.key(mode) != key || s.key(other) != "" {
		t.Fatalf("the key is not only where the client runs: user %v, system %v", s.key(state.ModeUser) == key, s.key(state.ModeSystem) == key)
	}
}

func TestSwitchThereAndBack(t *testing.T) {
	s := newSwitchHost(t)
	ctx := t.Context()
	key := machineKey(t, state.ModeUser)
	if err := errors.Join(s.own.Install(ctx), s.own.Restart(ctx)); err != nil {
		t.Fatal(err)
	}
	s.own.lingering = true
	done, err := s.switchClient(ctx, state.ModeSystem)
	if err != nil || done.Left != nil || done.Program != s.program() || done.DisableLinger == "" || !s.own.lingering {
		t.Fatalf("got %+v, err %v", done, err)
	}
	s.wantOnly(state.ModeSystem, key)
	if same, err := sameContent(s.own.paths.Program, s.program()); !same || err != nil {
		t.Fatalf("the service runs another program, err %v", err)
	}
	if _, err := s.switchClient(ctx, state.ModeSystem); codeOf(err) != output.CodeInvalidRequest {
		t.Fatalf("switched twice: %v", err)
	}

	done, err = s.switchClient(ctx, state.ModeUser)
	if err != nil || done.Left != nil || done.Program != s.own.paths.Program {
		t.Fatalf("got %+v, err %v", done, err)
	}
	s.wantOnly(state.ModeUser, key)
	if left, _ := filepath.Glob(filepath.Join(s.root, "home", ".qatlas", "relay", "switch-*")); len(left) != 0 {
		t.Fatalf("the switch left %q", left)
	}
}

func TestAFailedSwitchLeavesTheClientOfTheUser(t *testing.T) {
	for name, prepare := range map[string]func(*switchHost){
		"no rights":         func(s *switchHost) { s.refuse = stepIn },
		"the service fails": func(s *switchHost) { s.fail = "systemctl restart" },
	} {
		s := newSwitchHost(t)
		key := machineKey(t, state.ModeUser)
		if err := errors.Join(s.own.Install(t.Context()), s.own.Restart(t.Context())); err != nil {
			t.Fatal(err)
		}
		prepare(s)
		if _, err := s.switchClient(t.Context(), state.ModeSystem); codeOf(err) == "" {
			t.Fatalf("%s: got %v", name, err)
		}
		s.wantOnly(state.ModeUser, key)
		if s.own.starts != 2 {
			t.Fatalf("%s: the client did not start again", name)
		}
	}
}

func TestAFailedSwitchLeavesTheService(t *testing.T) {
	for name, prepare := range map[string]func(*switchHost){
		"no rights":        func(s *switchHost) { s.refuse = stepOut },
		"the client fails": func(s *switchHost) { s.own.fail = errors.New("no service manager") },
	} {
		s := newSwitchHost(t)
		s.own.paths.Definition = filepath.Join(s.root, "definition")
		if _, err := s.install(t.Context(), state.RoleClient); err != nil {
			t.Fatal(err)
		}
		key := machineKey(t, state.ModeSystem)
		prepare(s)
		if _, err := s.switchClient(t.Context(), state.ModeUser); err == nil {
			t.Fatalf("%s: no error", name)
		}
		s.wantOnly(state.ModeSystem, key)
	}
}

func TestAnInterruptedSwitchGoesBack(t *testing.T) {
	s := newSwitchHost(t)
	key := machineKey(t, state.ModeUser)
	ctx, cancel := context.WithCancel(t.Context())
	s.own.installed = true
	s.own.onRemove = cancel
	if _, err := s.switchClient(ctx, state.ModeSystem); !errors.Is(err, context.Canceled) || len(s.steps) != 0 {
		t.Fatalf("steps %q, err %v", s.steps, err)
	}
	s.wantOnly(state.ModeUser, key)
}

// The user has a state of an earlier client, which must not keep the service from starting again.
func TestAnInterruptedSwitchBringsTheServiceBack(t *testing.T) {
	s := newSwitchHost(t)
	if _, err := s.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	key, older := machineKey(t, state.ModeSystem), machineKey(t, state.ModeUser)
	ctx, cancel := context.WithCancel(t.Context())
	elevate := s.elevate
	s.elevate = func(program string, args ...string) error {
		defer cancel()
		return elevate(program, args...)
	}
	if _, err := s.switchClient(ctx, state.ModeUser); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if s.manager().condition(t.Context(), state.RoleClient) == NotInstalled || s.own.installed {
		t.Fatal("the service did not come back alone")
	}
	if s.key(state.ModeSystem) != key || s.key(state.ModeUser) != older {
		t.Fatal("a key is lost")
	}
	if err := s.keptState(t.Context(), state.ModeSystem); err != nil {
		t.Fatalf("the service is still marked as moved: %v", err)
	}
}

// The state of an earlier client holds another key, which a switch must not destroy.
func TestASwitchKeepsAnOlderState(t *testing.T) {
	s := newSwitchHost(t)
	older := machineKey(t, state.ModeSystem)
	key := machineKey(t, state.ModeUser)
	if older == key {
		t.Fatal("both states hold the same key")
	}
	if _, err := s.switchClient(t.Context(), state.ModeSystem); err != nil {
		t.Fatal(err)
	}
	dir, err := state.Dir(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	if aside, _ := filepath.Glob(filepath.Join(dir, "replaced-*", "state.db")); s.key(state.ModeSystem) != key || len(aside) != 1 {
		t.Fatalf("set aside: %q", aside)
	}
}

func TestNothingToSwitch(t *testing.T) {
	s := newSwitchHost(t)
	for _, mode := range []state.Mode{state.ModeUser, state.ModeSystem} {
		if _, err := s.switchClient(t.Context(), mode); codeOf(err) != output.CodeNotFound || len(s.steps) != 0 {
			t.Fatalf("%s: steps %q, err %v", mode, s.steps, err)
		}
	}
	if _, err := Switch(t.Context(), state.ModeSystem, false); codeOf(err) != output.CodeConfirmationRequired {
		t.Fatalf("switched without a confirmation: %v", err)
	}
}

// A client that cannot be ended keeps the other one from starting again with the same key.
func TestNoSecondClientWhereOneCannotBeEnded(t *testing.T) {
	s := newSwitchHost(t)
	if _, err := s.install(t.Context(), state.RoleClient); err != nil {
		t.Fatal(err)
	}
	machineKey(t, state.ModeSystem)
	s.installAs = func(ctx context.Context, _ string) error {
		return errors.Join(s.own.Install(ctx), s.own.Restart(ctx), errors.New("it does not answer"))
	}
	s.own.stuck = errors.New("it does not end")
	if _, err := s.switchClient(t.Context(), state.ModeUser); err == nil {
		t.Fatal("no error")
	}
	if s.manager().condition(t.Context(), state.RoleClient) != NotInstalled {
		t.Fatal("the service came back beside the client of the user")
	}

	s = newSwitchHost(t)
	machineKey(t, state.ModeUser)
	if err := errors.Join(s.own.Install(t.Context()), s.own.Restart(t.Context())); err != nil {
		t.Fatal(err)
	}
	s.elevate = func(string, ...string) error {
		_, err := s.install(t.Context(), state.RoleClient)
		return errors.Join(err, errors.New("exit status 1"))
	}
	if _, err := s.switchClient(t.Context(), state.ModeSystem); err == nil || s.own.installed || s.own.starts != 1 {
		t.Fatalf("the client of the user came back beside the service, err %v", err)
	}
}

func TestAnOutdatedStateStartsNoClient(t *testing.T) {
	s := newSwitchHost(t)
	ctx := t.Context()
	s.executable = func() (string, error) { return s.own.paths.Program, nil }
	machineKey(t, state.ModeUser)
	machineKey(t, state.ModeSystem)
	user, err := state.Dir(state.RoleClient, state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	system, err := state.Dir(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(state.MarkMoved(user, system), state.MarkMoved(system, user)); err != nil {
		t.Fatal(err)
	}
	if err := s.keptState(ctx, state.ModeSystem); codeOf(err) != output.CodeInvalidRequest {
		t.Fatalf("the service starts with an outdated state: %v", err)
	}
	if err := state.Erase(user); err != nil {
		t.Fatal(err)
	}
	if err := s.keptState(ctx, state.ModeSystem); err != nil {
		t.Fatalf("a switch that was killed early blocks the service: %v", err)
	}

	machineKey(t, state.ModeUser)
	if err := state.MarkMoved(user, system); err != nil {
		t.Fatal(err)
	}
	if _, err := s.asInstalled().install(ctx, state.RoleClient); err != nil {
		t.Fatal(err)
	}
	if _, err := s.installForUser(ctx); codeOf(err) != output.CodeInvalidRequest || s.own.installed {
		t.Fatalf("the client of the user starts with an outdated state: %v", err)
	}
}
