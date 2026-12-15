package setup

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const caddyfile = "other.example {\n}\n"

// fakeMachine runs a Caddy below a temporary folder and remembers what happened to the service.
type fakeMachine struct {
	machine
	t         *testing.T
	root      string
	calls     []string
	isSetUp   bool
	failProxy bool
	failStart bool
	viaProxy  func() (protocol.PublicKey, error) // what answers behind the proxy
	key       protocol.PublicKey
}

func newFakeMachine(t *testing.T) *fakeMachine {
	t.Helper()
	key, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeMachine{t: t, root: t.TempDir(), key: key.Public()}
	t.Setenv(state.RootEnv, f.root)
	f.viaProxy = func() (protocol.PublicKey, error) { return f.key, nil }
	if err := os.MkdirAll(filepath.Join(f.root, "etc/caddy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, "etc/caddy/Caddyfile"), []byte(caddyfile), 0o644); err != nil {
		t.Fatal(err)
	}
	f.machine = machine{
		proxies: proxy.Host{Root: f.root,
			Processes: func() ([]proxy.Process, error) {
				return []proxy.Process{{Name: "caddy", Executable: "/usr/bin/caddy", Args: []string{"run", "--config", "/etc/caddy/Caddyfile"}}}, nil
			},
			Run: func(_ context.Context, c proxy.Command) (string, error) {
				if f.failProxy && slices.Contains(c.Argv, "validate") {
					return "", errors.New("bad syntax")
				}
				return "", nil
			}},
		changeable: func() error { return nil },
		installed:  func(context.Context) bool { return f.isSetUp },
		install: func(context.Context) error {
			f.calls = append(f.calls, "install")
			if f.failStart {
				return errors.New("does not start")
			}
			f.isSetUp = true
			return nil
		},
		remove: func(context.Context) (string, error) {
			f.calls = append(f.calls, "remove")
			if !f.isSetUp {
				return "", &core.Error{Code: output.CodeNotFound, Message: "not set up", NextStep: "Nothing."}
			}
			f.isSetUp = false
			return "state", nil
		},
		replace:  f.replaceState,
		freePort: func(ip string) (string, error) { return ip + ":4481", nil },
		probe: func(_ context.Context, address, via string) (protocol.PublicKey, error) {
			if via == "" {
				return f.key, nil
			}
			return f.viaProxy()
		},
		timeout: 10 * time.Millisecond,
	}
	return f
}

func (f *fakeMachine) replaceState(_ context.Context, from string) (func(context.Context) error, error) {
	f.calls = append(f.calls, "replace")
	if there, err := state.Exists(from); !there || err != nil {
		return nil, errors.Join(errors.New("no state"), err)
	}
	return func(context.Context) error { f.calls = append(f.calls, "put back"); return nil }, nil
}

func (f *fakeMachine) caddyfile() string {
	b, err := os.ReadFile(filepath.Join(f.root, "etc/caddy/Caddyfile"))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *fakeMachine) plan(r Request) Plan {
	f.t.Helper()
	p, err := f.prepare(f.t.Context(), r)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

// wantNothing fails unless the machine is as it was before the setup.
func (f *fakeMachine) wantNothing() {
	f.t.Helper()
	config, err := server.LoadConfig(state.ModeSystem)
	if err != nil || config.Domain != "" || f.isSetUp || f.caddyfile() != caddyfile {
		f.t.Fatalf("left: config %+v, err %v, service %v, Caddyfile:\n%s", config, err, f.isSetUp, f.caddyfile())
	}
}

func TestWithoutAConfirmationNothingIsSetUp(t *testing.T) {
	f := newFakeMachine(t)
	p := f.plan(Request{Domain: "Relay.Example"})
	_, err := f.apply(t.Context(), p, false)
	var e *core.Error
	if !errors.As(err, &e) || e.Code != output.CodeConfirmationRequired {
		t.Fatalf("got %v", err)
	}
	f.wantNothing()
	if len(f.calls) != 0 {
		t.Fatalf("calls %v", f.calls)
	}
	// The package refuses as well on the real machine, whoever asks.
	if _, err := Apply(t.Context(), p, false); !errors.As(err, &e) || e.Code != output.CodeConfirmationRequired {
		t.Fatalf("got %v", err)
	}
}

// setUp carries out a setup that has to work and returns the configuration after it.
func (f *fakeMachine) setUp(r Request) (Result, server.Config) {
	f.t.Helper()
	got, err := f.apply(f.t.Context(), f.plan(r), true)
	if err != nil {
		f.t.Fatal(err)
	}
	config, err := server.LoadConfig(state.ModeSystem)
	if err != nil || config.Route == nil {
		f.t.Fatalf("got %+v, err %v", config, err)
	}
	config.Route, config.Proxies = nil, nil
	return got, config
}

func wantEqual[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetupAndRemoval(t *testing.T) {
	f := newFakeMachine(t)
	got, config := f.setUp(Request{Domain: "relay.example", Operator: "Ada"})
	wantEqual(t, got, Result{Address: "https://relay.example", Proxy: "caddy", Listen: "127.0.0.1:4481"})
	want := server.Config{Domain: "relay.example", Relay: "relay.example", Operator: "Ada", Listen: "127.0.0.1:4481"}
	wantEqual(t, config, want)
	if !strings.HasPrefix(f.caddyfile(), caddyfile) || f.caddyfile() == caddyfile {
		t.Fatalf("Caddyfile:\n%s", f.caddyfile())
	}

	// Another domain keeps the names and the line in the Caddyfile.
	before := f.caddyfile()
	_, config = f.setUp(Request{Domain: "new.example"})
	want.Domain = "new.example"
	wantEqual(t, config, want)
	wantEqual(t, f.caddyfile(), before)

	if dir, err := f.removeAll(t.Context()); err != nil || dir != "state" {
		t.Fatalf("dir %q, err %v", dir, err)
	}
	f.wantNothing()
}

func TestAFailedSetupLeavesNothing(t *testing.T) {
	for name, breakIt := range map[string]func(f *fakeMachine){
		"service": func(f *fakeMachine) { f.failStart = true },
		"proxy":   func(f *fakeMachine) { f.failProxy = true },
		"no WebSocket": func(f *fakeMachine) {
			f.viaProxy = func() (protocol.PublicKey, error) { return f.key, errors.New("502") }
		},
		"another relay": func(f *fakeMachine) {
			f.viaProxy = func() (protocol.PublicKey, error) { return protocol.PublicKey{}, nil }
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeMachine(t)
			breakIt(f)
			if _, err := f.apply(t.Context(), f.plan(Request{Domain: "relay.example"}), true); err == nil {
				t.Fatal("no error")
			}
			f.wantNothing()
		})
	}
}

func TestAFailedChangeKeepsTheServer(t *testing.T) {
	f := newFakeMachine(t)
	if _, err := f.apply(t.Context(), f.plan(Request{Domain: "relay.example"}), true); err != nil {
		t.Fatal(err)
	}
	f.failProxy = true
	if _, err := f.apply(t.Context(), f.plan(Request{Domain: "new.example"}), true); err == nil {
		t.Fatal("no error")
	}
	config, err := server.LoadConfig(state.ModeSystem)
	if err != nil || config.Domain != "relay.example" || !f.isSetUp {
		t.Fatalf("got %+v, err %v, service %v", config, err, f.isSetUp)
	}
}

func TestAMissingCertificateIsAWarning(t *testing.T) {
	f := newFakeMachine(t)
	f.viaProxy = func() (protocol.PublicKey, error) { return f.key, &url.Error{Err: noTLS{errors.New("no certificate")}} }
	got, err := f.apply(t.Context(), f.plan(Request{Domain: "relay.example"}), true)
	if err != nil || !strings.Contains(got.Warning, "no certificate for relay.example") || !f.isSetUp {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

// TestProbe runs the real test connection through a proxy with TLS, with and without the headers of a WebSocket.
func TestProbe(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err := server.LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	relay := httptest.NewServer(server.New(settings, store, "v0.1.0"))
	defer relay.Close()
	target, err := url.Parse(relay.URL)
	if err != nil {
		t.Fatal(err)
	}
	forward := httputil.NewSingleHostReverseProxy(target)
	good := httptest.NewTLSServer(forward)
	defer good.Close()
	plain := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Upgrade")
		forward.ServeHTTP(w, r)
	}))
	defer plain.Close()
	via := func(s *httptest.Server) string { return s.Listener.Addr().String() }
	for _, address := range [][2]string{{relay.URL, ""}, {"https://relay.example", via(good)}} {
		if key, err := probe(t.Context(), address[0], address[1]); err != nil || key != settings.Key.Public() {
			t.Fatalf("%v: key %v, err %v", address, key, err)
		}
	}
	if _, err := probe(t.Context(), "https://relay.example", via(plain)); err == nil || untested(err) {
		t.Fatalf("got %v", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	defer l.Close()
	if _, err := probe(t.Context(), "https://relay.example", l.Addr().String()); !untested(err) {
		t.Fatalf("got %v", err)
	}
}
