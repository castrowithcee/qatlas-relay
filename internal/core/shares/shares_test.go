package shares

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func newStore(t *testing.T) *state.Store {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func wantInvalid(t *testing.T, err error, want Reason) {
	t.Helper()
	var i *Invalid
	var e *core.Error
	if !errors.As(err, &i) || i.Reason != want || !errors.As(err, &e) || e.Code != output.CodeInvalidRequest || e.NextStep == "" {
		t.Errorf("want the refusal %s, got %v", want, err)
	}
}

func TestNames(t *testing.T) {
	for _, name := range []string{"ssh", "web-2", "0", strings.Repeat("a", protocol.MaxName)} {
		if _, err := (Share{Name: name, Target: "22"}).Check(); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "SSH", "a b", "a_b", "-a", "a-", "a--b", "ü", "a\n", strings.Repeat("a", protocol.MaxName+1)} {
		_, err := Share{Name: name, Target: "22"}.Check()
		wantInvalid(t, err, BadName)
	}
}

func TestTargets(t *testing.T) {
	for target, want := range map[string]string{
		"22": "localhost:22", ":22": "", "0022": "localhost:22", "LocalHost:80": "localhost:80", "127.0.0.1:22": "127.0.0.1:22",
		"127.1.2.3:1": "127.1.2.3:1", "[::1]:65535": "[::1]:65535",
	} {
		s, err := Share{Name: "a", Target: target}.Check()
		if want == "" {
			wantInvalid(t, err, Elsewhere)
		} else if err != nil || s.Target != want {
			t.Errorf("%q: got %q, err %v", target, s.Target, err)
		}
	}
	for _, target := range []string{"", "0", "65536", "-1", "ssh", "localhost", "localhost:", "127.0.0.1:ssh", "::1:22", "http://localhost:80"} {
		_, err := Share{Name: "a", Target: target}.Check()
		wantInvalid(t, err, BadTarget)
	}
	// 192.0.2.0/24 and 2001:db8::/32 are for documentation and belong to no machine.
	for _, target := range []string{"192.0.2.1:22", "[2001:db8::1]:22", "example.com:22", "0.0.0.0:22", "[::]:22", "[::ffff:192.0.2.1]:22"} {
		_, err := Share{Name: "a", Target: target}.Check()
		wantInvalid(t, err, Elsewhere)
	}
}

func TestOwnAddressesAreTargets(t *testing.T) {
	own, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range own {
		p, err := netip.ParsePrefix(a.String())
		if err != nil {
			t.Fatal(err)
		}
		if !onThisMachine(p.Addr()) {
			t.Errorf("%s is refused", p.Addr())
		}
	}
}

func TestChangesOfTheList(t *testing.T) {
	ctx, store := t.Context(), newStore(t)
	want := func(want ...Share) {
		t.Helper()
		if got, err := List(ctx, store); err != nil || got == nil || !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v, err %v", got, want, err)
		}
	}
	want() // A new machine shares nothing.
	for _, s := range []Share{{Name: "web", Target: "8080"}, {Name: "ssh", Target: "127.0.0.1:22"}} {
		if _, err := Add(ctx, store, s); err != nil {
			t.Fatal(err)
		}
	}
	want(Share{Name: "ssh", Target: "127.0.0.1:22"}, Share{Name: "web", Target: "localhost:8080"})

	_, err := Add(ctx, store, Share{Name: "ssh", Target: "23"})
	wantInvalid(t, err, NameTaken)
	_, err = Change(ctx, store, Share{Name: "ssh", Target: "192.0.2.1:22"})
	wantInvalid(t, err, Elsewhere)
	want(Share{Name: "ssh", Target: "127.0.0.1:22"}, Share{Name: "web", Target: "localhost:8080"})

	if got, err := Change(ctx, store, Share{Name: "ssh", Target: "2222"}); err != nil || got.Target != "localhost:2222" {
		t.Fatalf("got %v, err %v", got, err)
	}
	if _, err := Remove(ctx, store, Share{Name: "web"}); err != nil {
		t.Fatal(err)
	}
	want(Share{Name: "ssh", Target: "localhost:2222"})

	_, changeErr := Change(ctx, store, Share{Name: "web", Target: "80"})
	_, removeErr := Remove(ctx, store, Share{Name: "web"})
	for _, err := range []error{changeErr, removeErr} {
		var e *core.Error
		if !errors.As(err, &e) || e.Code != output.CodeNotFound {
			t.Errorf("a share that does not exist: %v", err)
		}
	}
}

func TestTheListIsBounded(t *testing.T) {
	ctx, store := t.Context(), newStore(t)
	for i := range protocol.MaxServices {
		if _, err := Add(ctx, store, Share{Name: fmt.Sprintf("s%d", i), Target: "22"}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := Add(ctx, store, Share{Name: "more", Target: "22"})
	wantInvalid(t, err, TooMany)
}
