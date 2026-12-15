//go:build !windows

package service

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// stateWith stands in for the state of a role in dir.
func stateWith(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.db"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceTheServer(t *testing.T) {
	f := newFakeHost(t)
	dir, err := state.Dir(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	holds := func(want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "state.db"))
		if want == "" && os.IsNotExist(err) {
			return
		}
		if string(b) != want {
			t.Fatalf("got %q, want %q, err %v", b, want, err)
		}
	}
	from := t.TempDir()
	stateWith(t, from, "new")

	// Without a service nothing has to stop, and the way back leaves nothing.
	back, err := f.replaceServer(t.Context(), from)
	if err != nil || slices.ContainsFunc(f.take(), func(c string) bool { return strings.Contains(c, "stop") }) {
		t.Fatalf("err %v", err)
	}
	holds("new")
	if err := back(t.Context()); err != nil {
		t.Fatal(err)
	}
	holds("")

	stateWith(t, dir, "old")
	unit := f.under("/usr/local/lib/systemd/system/qrelay-server")
	for _, name := range []string{unit + ".service", unit + ".socket"} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	back, err = f.replaceServer(t.Context(), from)
	// The socket stops first, or the next connection starts the service again.
	if want := []string{"systemctl stop qrelay-server.socket qrelay-server"}; err != nil || !slices.Equal(f.take(), want) {
		t.Fatalf("err %v", err)
	}
	holds("new")
	if err := back(t.Context()); err != nil {
		t.Fatal(err)
	}
	holds("old")

	// A failure leaves the old state where it was.
	if _, err := f.replaceServer(t.Context(), t.TempDir()); err == nil {
		t.Fatal("an empty folder was taken for a state")
	}
	holds("old")
}
