package setup

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// exported is the export of another server.
func exported(t *testing.T) *server.Backup {
	t.Helper()
	dir := t.TempDir()
	store, err := state.OpenIn(dir, state.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err := server.LoadSettings(t.Context(), store, state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	settings.Domain, settings.Relay, settings.Operator = "moved.example", "Home", "Ada"
	file, err := server.New(settings, store, "v0.1.0").Export(t.Context(), "a long enough password")
	if err != nil {
		t.Fatal(err)
	}
	b, err := server.OpenExport(t.Context(), bytes.NewReader(file), "a long enough password")
	if err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestImportSetsTheServerUp(t *testing.T) {
	f := newFakeMachine(t)
	b := exported(t)
	f.key = b.Key
	p := f.plan(Request{Import: b})
	if p.Replaces || p.Config.Domain != "moved.example" || p.Config.Relay != "Home" || p.Config.Operator != "Ada" || !strings.Contains(p.Preview(), `server "Home"`) {
		t.Fatalf("got %+v", p)
	}
	if _, err := f.apply(t.Context(), p, true); err != nil || !slices.Equal(f.calls, []string{"replace", "install"}) {
		t.Fatalf("calls %v, err %v", f.calls, err)
	}

	// Now there is a server, which an import replaces only after a word about it.
	_, err := f.prepare(t.Context(), Request{Import: b})
	if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != output.CodeConfirmationRequired || !strings.Contains(e.NextStep, "--replace") {
		t.Fatalf("got %v", err)
	}
	if p := f.plan(Request{Import: b, Replace: true}); !p.Replaces || !strings.Contains(p.Preview(), "Replaces the server") {
		t.Fatalf("got %+v", p)
	}
}

func TestImportThatFailsLeavesNothing(t *testing.T) {
	b := exported(t)
	for name, spoil := range map[string]func(*fakeMachine){
		"another key answers":        func(*fakeMachine) {},
		"the service does not start": func(f *fakeMachine) { f.key, f.failStart = b.Key, true },
		"no way through the proxy": func(f *fakeMachine) {
			f.key = b.Key
			f.viaProxy = func() (protocol.PublicKey, error) { return protocol.PublicKey{}, errors.New("refused") }
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeMachine(t)
			spoil(f)
			if _, err := f.apply(t.Context(), f.plan(Request{Import: b}), true); err == nil {
				t.Fatal("the import went through")
			}
			if i, j := slices.Index(f.calls, "put back"), slices.Index(f.calls, "remove"); i < 0 || j < i {
				t.Fatalf("calls %v", f.calls)
			}
			f.wantNothing()
		})
	}
}

func TestImportForUser(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv(state.RootEnv, t.TempDir())
	b := exported(t)
	config := server.DefaultConfig()
	config.Listen = "127.0.0.1:4499"
	if err := server.SaveConfig(state.ModeUser, config); err != nil {
		t.Fatal(err)
	}
	keyNow := func() protocol.PublicKey {
		t.Helper()
		store, err := state.Open(state.RoleServer, state.ModeUser)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		settings, err := server.LoadSettings(t.Context(), store, state.ModeUser)
		if err != nil {
			t.Fatal(err)
		}
		if settings.Listen != "127.0.0.1:4499" {
			t.Errorf("the server listens on %s", settings.Listen)
		}
		return settings.Key.Public()
	}
	old := keyNow()
	err := ImportForUser(t.Context(), b, false)
	if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != output.CodeConfirmationRequired || keyNow() != old {
		t.Fatalf("got %v", err)
	}
	if err := ImportForUser(t.Context(), b, true); err != nil || keyNow() != b.Key {
		t.Fatalf("the server has another key, err %v", err)
	}
	dir, _ := state.Dir(state.RoleServer, state.ModeUser)
	if kept, _ := filepath.Glob(filepath.Join(dir, "replaced-*", "state.db")); len(kept) != 1 {
		t.Fatalf("the old state is lost: %v", kept)
	}
}
