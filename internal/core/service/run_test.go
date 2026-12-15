package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/transitions"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// An update by the administrator leaves the state of a service alone, so the service itself brings it to the new
// release, under every system.
func TestServiceRunsTheTransitionsAtItsStart(t *testing.T) {
	root := t.TempDir()
	t.Setenv(state.RootEnv, root)
	t.Setenv("NOTIFY_SOCKET", "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	want, err := state.Dir(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	old := transitions.Register
	t.Cleanup(func() { transitions.Register = old })
	transitions.Register = func(dir string) []transition.Transition {
		return []transition.Transition{{
			ID:    "v0.1.0-example",
			Done:  func(context.Context, transition.Host) (bool, error) { return false, nil },
			Apply: func(context.Context, transition.Host) error { dirs = append(dirs, dir); return nil },
		}}
	}
	h := thisHost()
	// The client without a channel, as under macOS and Windows, works until it is stopped.
	h.goos = "darwin"
	done := make(chan error, 1)
	go func() { done <- h.serve(ctx, state.RoleClient, state.ModeSystem) }()
	testwait.Until(t, 10*time.Second, "the state of the service", func() bool {
		ok, err := exists(filepath.Join(want, "state.db"))
		return ok && err == nil
	})
	cancel()
	<-done
	if len(dirs) != 1 || dirs[0] != want {
		t.Fatalf("transitions ran for %q, want once for %s", dirs, want)
	}
}

// TestUserClientTellsItsConnection runs the client for the signed-in user, which works on every system, and asks it
// over its channel.
func TestUserClientTellsItsConnection(t *testing.T) {
	home, err := os.MkdirTemp("", "qrelay") // short, for the path of the socket
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, home)
	}
	store, err := state.Open(state.RoleClient, state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	key, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	const address = "http://127.0.0.1:1" // nothing answers there
	err = client.SaveRelay(t.Context(), store, client.Relay{Address: address, ServerKey: key.Public()})
	if err := errors.Join(err, store.Close()); err != nil {
		t.Fatal(err)
	}

	only := func() RoleInfo {
		t.Helper()
		infos, err := Status(t.Context())
		if err != nil || len(infos) != 1 {
			t.Fatalf("got %+v, err %v", infos, err)
		}
		return infos[0]
	}
	if got := only(); got.Connection != nil || got.Err != nil {
		t.Fatalf("a client that does not run answers: %+v", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, state.RoleClient, state.ModeUser) }()
	var got RoleInfo
	testwait.Until(t, 20*time.Second, "the client to tell its problem", func() bool {
		got = only()
		return got.Connection != nil && got.Connection.Problem != nil
	})
	if got.Access != Manage || got.Connection.Address != address || got.Connection.Problem.Reason != client.Unreachable {
		t.Fatalf("got %+v with %+v", got, got.Connection)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
