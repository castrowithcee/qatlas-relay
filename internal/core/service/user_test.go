package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/userservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeUser stands in for the service manager of the signed-in user and runs the client in this process.
type fakeUser struct {
	t          *testing.T
	paths      userservice.Paths
	installed  bool
	stop       func() // nil while the client does not run
	starts     int
	fail       error
	onRemove   func()
	stuck      error // why Remove fails
	silent     bool  // the client runs, but does not answer this program
	lingering  bool
	refuses    error // why EnableLinger fails
	unreadable error // why Linger fails
}

func (f *fakeUser) Paths() userservice.Paths { return f.paths }

func (f *fakeUser) Install(context.Context) error {
	if f.fail != nil {
		return errors.Join(f.fail, os.WriteFile(f.paths.Definition, nil, 0o600))
	}
	f.installed = true
	return nil
}

func (f *fakeUser) Restart(context.Context) error {
	f.end()
	if f.silent {
		f.starts++
		f.stop = func() {}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, state.RoleClient, state.ModeUser) }()
	f.starts++
	f.stop = func() {
		cancel()
		// One that is ended while it starts says so.
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			f.t.Error(err)
		}
	}
	return nil
}

func (f *fakeUser) end() {
	if f.stop != nil {
		f.stop()
		f.stop = nil
	}
}

func (f *fakeUser) Remove(context.Context) error {
	if f.stuck != nil {
		return f.stuck
	}
	f.end()
	f.installed = false
	if f.onRemove != nil {
		f.onRemove()
	}
	return nil
}

func (f *fakeUser) Status(context.Context) (userservice.Status, error) {
	return userservice.Status{Installed: f.installed, Running: f.stop != nil}, nil
}

// userClientHost is this machine with a home of its own and a fake service manager of the user.
func userClientHost(t *testing.T) (host, *fakeUser) {
	t.Helper()
	userHome(t)
	dir := t.TempDir()
	f := &fakeUser{t: t, paths: userservice.Paths{Program: filepath.Join(dir, "qrelay"), Definition: filepath.Join(dir, "definition")}}
	if err := os.WriteFile(f.paths.Program, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.end)
	h := thisHost()
	h.run = func(context.Context, string, ...string) (string, error) { return "", nil }
	h.poll = 20 * time.Millisecond
	h.executable = func() (string, error) { return f.paths.Program, nil }
	h.replaced = func() bool { return false }
	h.user = func() (userManager, error) { return f, nil }
	return h, f
}

func codeOf(err error) output.Code {
	if e, ok := errors.AsType[*core.Error](err); ok && e.NextStep != "" {
		return e.Code
	}
	return ""
}

// wantOwn compares what the status tells about the client of the signed-in user.
func wantOwn(t *testing.T, h host, service Condition, start Start, access Access) {
	t.Helper()
	infos, err := h.status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range infos {
		if i.Role == state.RoleClient && i.Mode == state.ModeUser {
			if i.Service != service || i.Start != start || i.Access != access || i.Err != nil {
				t.Fatalf("got %+v", i)
			}
			return
		}
	}
	t.Fatalf("no client in %+v", infos)
}

func TestClientOfTheSignedInUser(t *testing.T) {
	h, f := userClientHost(t)
	ctx := t.Context()
	if _, err := h.removeForUser(ctx); codeOf(err) != output.CodeNotFound {
		t.Fatalf("removed nothing: %v", err)
	}
	done, err := h.installForUser(ctx)
	if err != nil || done.Mode != state.ModeUser || done.Program != f.paths.Program || done.State == "" {
		t.Fatalf("got %+v, err %v", done, err)
	}
	wantOwn(t, h, Running, AtSignIn, Manage)
	// The command of the installation can be repeated.
	if _, err := h.installForUser(ctx); err != nil || f.starts != 2 {
		t.Fatalf("started %d times, err %v", f.starts, err)
	}
	if _, err := h.removeForUser(ctx); err != nil {
		t.Fatal(err)
	}
	wantOwn(t, h, Stopped, ByHand, "")
}

func TestUpdateRestartsTheClientOfTheUser(t *testing.T) {
	h, f := userClientHost(t)
	ctx := t.Context()
	if _, err := h.installForUser(ctx); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "qrelay")
	if err := os.WriteFile(other, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	updated := func(path string, starts int) {
		t.Helper()
		if err := h.restartUserClient(ctx, path); err != nil || f.starts != starts {
			t.Fatalf("started %d times, want %d, err %v", f.starts, starts, err)
		}
	}
	updated(other, 1)
	updated(f.paths.Program, 2)
	f.end()
	updated(f.paths.Program, 2) // a stopped one stays stopped
	wantOwn(t, h, Stopped, AtSignIn, "")
}

func TestTheClientUpdatesItselfDuringItsSetup(t *testing.T) {
	h, f := userClientHost(t)
	f.silent = true
	h.replaced = func() bool { return f.starts > 0 }
	if _, err := h.installForUser(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestRefusedSetupForTheUser(t *testing.T) {
	h, f := userClientHost(t)
	ctx := t.Context()
	f.fail = errors.New("no service manager")
	if _, err := h.installForUser(ctx); codeOf(err) != output.CodeRuntime {
		t.Fatalf("got %v", err)
	}
	if there, _ := exists(f.paths.Definition); there {
		t.Error("a failed setup left its definition")
	}
	f.fail = nil

	stop := runRole(t, state.RoleClient)
	if _, err := h.installForUser(ctx); codeOf(err) != output.CodeInvalidRequest || f.installed {
		t.Fatalf("a client that a person started: installed %v, err %v", f.installed, err)
	}
	stop()

	h.executable = os.Executable
	if _, err := h.installForUser(ctx); codeOf(err) != output.CodeInvalidRequest || f.installed {
		t.Fatalf("another copy of the program: installed %v, err %v", f.installed, err)
	}
}

// The system would start the client with another home, so nothing may be set up here.
func TestOnlyTheHomeOfTheAccount(t *testing.T) {
	userHome(t)
	if _, err := signedIn(); codeOf(err) != output.CodeInvalidRequest {
		t.Fatalf("got %v", err)
	}
}

func TestJoinSetsTheClientUp(t *testing.T) {
	relay := testRelay(t)
	request := invite(t, relay, "Ada")
	home := os.Getenv("HOME")
	h, f := userClientHost(t)
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, home) // the one in which the server runs
	}
	joined, err := h.join(t.Context(), state.ModeUser, request)
	if err != nil || joined.Idle != nil || !f.installed || f.starts != 1 {
		t.Fatalf("got %+v, started %d times, err %v", joined, f.starts, err)
	}
	f.end()
	f.fail = errors.New("no service manager")
	joined, err = h.join(t.Context(), state.ModeUser, request)
	if err != nil || joined.Idle == nil || joined.Address == "" {
		t.Fatalf("a setup that fails took the join back: %+v, err %v", joined, err)
	}
}
