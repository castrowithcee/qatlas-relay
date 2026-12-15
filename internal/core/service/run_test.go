package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/transition"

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
	go func() { done <- h.serve(ctx, state.RoleClient) }()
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
