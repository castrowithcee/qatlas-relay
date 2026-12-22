package client_test

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

const wait = 20 * time.Second

// relay is a server on loopback that can stop and start again at the same address.
type relay struct {
	t        *testing.T
	store    *state.Store
	settings server.Settings
	addr     string
	setup    func(*server.Server)
	config   *tls.Config
	stop     func()
}

func newRelay(t *testing.T) *relay {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	settings, err := server.LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	again, err := server.LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil || again.Key.Public() != settings.Key.Public() {
		t.Fatalf("the settings changed: %+v, err %v", again, err)
	}
	return &relay{t: t, store: store, settings: settings, addr: "127.0.0.1:0", setup: func(*server.Server) {}}
}

func (r *relay) start() {
	r.t.Helper()
	l, err := net.Listen("tcp", r.addr)
	if err != nil {
		r.t.Fatal(err)
	}
	r.addr = l.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	srv := server.New(r.settings, r.store, "v0.1.0")
	r.setup(srv)
	go func() { done <- srv.Serve(ctx, l, r.config) }()
	r.stop = sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			r.t.Errorf("server: %v", err)
		}
	})
	r.t.Cleanup(r.stop)
}

func (r *relay) admit(key protocol.PublicKey) {
	r.t.Helper()
	if err := server.Admit(r.t.Context(), r.store, key, "Ada "+key.Machine().SecurityCode(), "laptop"); err != nil {
		r.t.Fatal(err)
	}
}

func newKey(t *testing.T) protocol.PrivateKey {
	t.Helper()
	key, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// client returns a client of r that waits only briefly between two attempts.
func (r *relay) client(key protocol.PrivateKey) *client.Client {
	c := client.New(client.Relay{Address: "http://" + r.addr, ServerKey: r.settings.Key.Public()}, key, "v0.1.0")
	c.SetPause(briefly)
	return c
}

func briefly(ctx context.Context, _ time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(20 * time.Millisecond):
	}
}

// once lets a client make one attempt and then wait until the end of the test.
func once(ctx context.Context, _ time.Duration) { <-ctx.Done() }

func run(t *testing.T, c *client.Client) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

func waitPhase(t *testing.T, c *client.Client, want client.Phase) client.Status {
	t.Helper()
	testwait.Until(t, wait, "the client to be "+string(want), func() bool { return c.Status().Phase == want })
	return c.Status()
}

func wantProblem(t *testing.T, c *client.Client, want client.Reason) client.Problem {
	t.Helper()
	s := waitPhase(t, c, client.Waiting)
	if s.Problem == nil || s.Problem.Reason != want || s.Retry == nil {
		t.Fatalf("got %+v with %+v, want the problem %s", s, s.Problem, want)
	}
	return *s.Problem
}

func TestAdmittedClientConnectsAndComesBack(t *testing.T) {
	r := newRelay(t)
	r.start()
	key := newKey(t)
	r.admit(key.Public())
	c := r.client(key)
	run(t, c)
	got := waitPhase(t, c, client.Connected)
	if got.Relay != r.settings.Relay || got.ServerRelease != "v0.1.0" || got.Problem != nil || got.Retry != nil {
		t.Fatalf("got %+v", got)
	}

	r.stop()
	testwait.Until(t, wait, "the client to notice", func() bool { return c.Status().Problem != nil })
	r.start()
	waitPhase(t, c, client.Connected)
}

func TestConnectionLostWithoutFarewell(t *testing.T) {
	r := newRelay(t)
	r.start()
	key := newKey(t)
	r.admit(key.Public())
	var mu sync.Mutex
	var conns []net.Conn
	c := r.client(key)
	c.SetTransport(&http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		mu.Lock()
		defer mu.Unlock()
		conns = append(conns, conn)
		return conn, err
	}})
	run(t, c)
	waitPhase(t, c, client.Connected)
	mu.Lock()
	_ = conns[0].Close()
	mu.Unlock()
	testwait.Until(t, wait, "a second connection", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(conns) > 1 && c.Status().Phase == client.Connected
	})
}

func TestServerLearnsTheNamesOfTheServices(t *testing.T) {
	r := newRelay(t)
	r.start()
	key := newKey(t)
	r.admit(key.Public())
	var mu sync.Mutex
	var names []string
	set := func(n ...string) { mu.Lock(); defer mu.Unlock(); names = n }
	known := func(want string) {
		t.Helper()
		testwait.Until(t, wait, "the server to know "+want, func() bool {
			var got string
			err := r.store.SQL().QueryRow(`SELECT coalesce(group_concat(services.name, ' ' ORDER BY services.name), '') FROM services
				JOIN machines ON machines.id = services.machine`).Scan(&got)
			return err == nil && got == want
		})
	}
	c := r.client(key)
	c.Names = func(context.Context) ([]string, error) { mu.Lock(); defer mu.Unlock(); return names, nil }
	set("ssh", "web")
	run(t, c)
	known("ssh web")
	set("web", "db")
	c.NamesChanged()
	known("db web")

	// What changes while the server is away, it learns with the next connection.
	r.stop()
	set()
	c.NamesChanged()
	r.start()
	known("")
}

func TestUnknownKeyIsRefused(t *testing.T) {
	r := newRelay(t)
	r.start()
	key := newKey(t)
	attempt := func(want client.Reason) {
		t.Helper()
		c := r.client(key)
		c.SetPause(once)
		stop := run(t, c)
		defer stop()
		wantProblem(t, c, want)
	}
	for range 4 {
		attempt(client.NotAdmitted)
	}
	attempt(client.TooMany)

	// Only the failing key is slowed down.
	other := newKey(t)
	r.admit(other.Public())
	c := r.client(other)
	run(t, c)
	waitPhase(t, c, client.Connected)
}

func TestFailingSourceHasToWait(t *testing.T) {
	r := newRelay(t)
	r.start()
	for range 12 {
		c := r.client(newKey(t))
		c.SetPause(once)
		stop := run(t, c)
		waitPhase(t, c, client.Waiting)
		stop()
	}

	// The refusal comes before the handshake, so even an admitted key waits.
	key := newKey(t)
	r.admit(key.Public())
	c := r.client(key)
	var waited time.Duration
	c.SetPause(func(ctx context.Context, d time.Duration) { waited = d; once(ctx, d) })
	stop := run(t, c)
	wantProblem(t, c, client.TooMany)
	stop()
	if waited < time.Second {
		t.Fatalf("the client waits only %v", waited)
	}
}

func TestWrongServerIsRefusedByTheClient(t *testing.T) {
	r := newRelay(t)
	r.start()
	key := newKey(t)
	r.admit(key.Public())
	c := client.New(client.Relay{Address: "http://" + r.addr, ServerKey: newKey(t).Public()}, key, "v0.1.0")
	c.SetPause(once)
	run(t, c)
	wantProblem(t, c, client.WrongServer)
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		name           string
		server, client protocol.Range
		want           client.Reason // empty when they work together
	}{
		{"same range", protocol.Range{Min: 1, Max: 1}, protocol.Range{Min: 1, Max: 1}, ""},
		{"newer server", protocol.Range{Min: 1, Max: 3}, protocol.Range{Min: 1, Max: 1}, ""},
		{"newer client", protocol.Range{Min: 1, Max: 1}, protocol.Range{Min: 1, Max: 2}, ""},
		{"server too old", protocol.Range{Min: 1, Max: 1}, protocol.Range{Min: 2, Max: 2}, client.ServerTooOld},
		{"client too old", protocol.Range{Min: 2, Max: 3}, protocol.Range{Min: 1, Max: 1}, client.ClientTooOld},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRelay(t)
			r.setup = func(s *server.Server) { s.Versions = c.server }
			r.start()
			key := newKey(t)
			r.admit(key.Public())
			cl := r.client(key)
			cl.SetVersions(c.client)
			cl.SetPause(once)
			run(t, cl)
			if c.want == "" {
				waitPhase(t, cl, client.Connected)
				return
			}
			wantProblem(t, cl, c.want)
		})
	}
}

// A server that will drop the version of a client tells so while both still work together.
func TestServerAnnouncesANeededUpdate(t *testing.T) {
	r := newRelay(t)
	next := protocol.Supported.Max + 1
	r.setup = func(s *server.Server) { s.Versions, s.KeepFrom = protocol.Range{Min: 1, Max: next}, next }
	r.start()
	for max, want := range map[protocol.Version]string{next - 1: "v0.1.0", next: ""} {
		key := newKey(t)
		r.admit(key.Public())
		c := r.client(key)
		c.SetVersions(protocol.Range{Min: 1, Max: max})
		run(t, c)
		if s := waitPhase(t, c, client.Connected); s.NeededRelease != want {
			t.Errorf("a client up to version %d is told to need %q, want %q", max, s.NeededRelease, want)
		}
	}
}

func TestSecondConnectionReplacesTheFirst(t *testing.T) {
	r := newRelay(t)
	r.start()
	key := newKey(t)
	r.admit(key.Public())
	first := r.client(key)
	first.SetPause(once)
	run(t, first)
	waitPhase(t, first, client.Connected)
	second := r.client(key)
	run(t, second)
	waitPhase(t, second, client.Connected)
	wantProblem(t, first, client.Replaced)
	if s := second.Status(); s.Phase != client.Connected {
		t.Fatalf("got %+v", s)
	}
}

func TestServerWithItsOwnTLS(t *testing.T) {
	r := newRelay(t)
	borrowed := httptest.NewUnstartedServer(nil)
	borrowed.StartTLS() // for its certificate, which its client trusts
	defer borrowed.Close()
	r.config = &tls.Config{Certificates: borrowed.TLS.Certificates}
	r.start()
	key := newKey(t)
	r.admit(key.Public())
	c := client.New(client.Relay{Address: "https://" + r.addr, ServerKey: r.settings.Key.Public()}, key, "v0.1.0")
	c.SetTransport(borrowed.Client().Transport)
	run(t, c)
	waitPhase(t, c, client.Connected)
}

func TestServerAnswersOnlyTheRelayPath(t *testing.T) {
	r := newRelay(t)
	r.start()
	res, err := http.Get("http://" + r.addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d", res.StatusCode)
	}
}

// TestNothingBeforeAdmission proves that the server ends the connection of an unknown key without reading a frame:
// the answer to a ping would come before the goodbye.
func TestNothingBeforeAdmission(t *testing.T) {
	r := newRelay(t)
	r.start()
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(wait))
	defer cancel()
	for intent, want := range map[protocol.Intent]protocol.Code{
		protocol.IntentLogin: protocol.CodeNotAdmitted, 0: protocol.CodeProtocol,
	} {
		conn, _, err := link.Dial(ctx, "http://"+r.addr, http.DefaultTransport, handshake.Config{Key: newKey(t), Intent: intent})
		if err != nil {
			t.Fatal(err)
		}
		ping, err := protocol.AppendFrame(nil, protocol.Frame{Type: protocol.FramePing, Token: 1})
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Write(ping)
		b, err := conn.Read()
		if err != nil {
			t.Fatal(err)
		}
		f, err := protocol.ParseFrame(b)
		if err != nil || f.Type != protocol.FrameGoAway || f.Code != want {
			t.Fatalf("intent %d: got %+v, err %v", intent, f, err)
		}
		if _, err := conn.Read(); err == nil {
			t.Fatal("the connection goes on")
		}
		_ = conn.Close()
	}
}

func TestRelayIsKept(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, ok, err := client.LoadRelay(t.Context(), store); ok || err != nil {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	if client.SaveRelay(t.Context(), store, client.Relay{Address: "http://relay.example", ServerKey: newKey(t).Public()}) == nil {
		t.Fatal("an address without TLS was accepted")
	}
	want := client.Relay{Address: "https://relay.example/a", ServerKey: newKey(t).Public()}
	if err := client.SaveRelay(t.Context(), store, want); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := client.LoadRelay(t.Context(), store); !ok || err != nil || got != want {
		t.Fatalf("got %+v, ok %v, err %v", got, ok, err)
	}
	a, errA := client.MachineKey(t.Context(), store)
	b, errB := client.MachineKey(t.Context(), store)
	if errA != nil || errB != nil || a.Public() != b.Public() {
		t.Fatalf("the key changed: %v, %v", errA, errB)
	}
}
