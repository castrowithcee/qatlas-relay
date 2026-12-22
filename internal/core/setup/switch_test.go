package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

var (
	toDirect = Request{Direct: true}
	toAny    = Request{Proxy: proxy.Any}
)

func install(k proxy.Kind) Request { return Request{Install: k} }
func use(k proxy.Kind) Request     { return Request{Proxy: k} }

// change carries out a request that has to work.
func (b *bareMachine) change(r Request) Plan {
	b.t.Helper()
	p, err := b.prepare(b.t.Context(), r)
	if err != nil {
		b.t.Fatalf("%+v: %v", r, err)
	}
	got, err := b.apply(b.t.Context(), p, true)
	if err != nil || got.Warning != "" || got.Address != "https://relay.example" {
		b.t.Fatalf("%+v: got %+v, err %v", r, got, err)
	}
	return p
}

// holder names who has port 443.
func (b *bareMachine) holder() string {
	b.t.Helper()
	switch {
	case b.direct && len(b.running) == 0:
		return "relay"
	case !b.direct && len(b.running) == 1:
		return b.running[0].Name
	}
	b.t.Fatalf("relay %v, proxies %v", b.direct, b.running)
	return ""
}

func (b *bareMachine) wantHolder(want string) {
	b.t.Helper()
	if got := b.holder(); got != want {
		b.t.Fatalf("port 443 belongs to %s, want %s", got, want)
	}
	b.login("relay.example")
}

// TestSwitchInEveryDirection goes from each way to each other one; a client logs in after each step.
func TestSwitchInEveryDirection(t *testing.T) {
	b := newBareMachine(t)
	b.change(Request{Domain: "relay.example", Direct: true, Relay: "Home"})
	b.wantHolder("relay")
	for _, step := range []struct {
		to            Request
		holder        string
		stops, starts proxy.Kind
	}{
		{to: install(proxy.Caddy), holder: "caddy"},
		{to: toDirect, holder: "relay", stops: proxy.Caddy},
		{to: Request{}, holder: "relay"}, // nothing given keeps the way
		{to: toAny, holder: "caddy", starts: proxy.Caddy},
		{to: install(proxy.Traefik), holder: "traefik", stops: proxy.Caddy},
		{to: use(proxy.Caddy), holder: "caddy", stops: proxy.Traefik, starts: proxy.Caddy},
		{to: use(proxy.Traefik), holder: "traefik", stops: proxy.Caddy, starts: proxy.Traefik},
		{to: toDirect, holder: "relay", stops: proxy.Traefik},
		{to: install(proxy.Traefik), holder: "traefik", starts: proxy.Traefik}, // it is there already
		{to: toAny, holder: "traefik"},
	} {
		p := b.change(step.to)
		for what, c := range map[string]struct {
			got  *proxy.Stopped
			want proxy.Kind
		}{"stops": {p.Stops, step.stops}, "starts": {p.Starts, step.starts}} {
			if (c.got != nil) != (c.want != "") || c.got != nil && (c.got.Kind != c.want || !strings.Contains(strings.ToLower(p.Preview()), what+" "+string(c.want))) {
				t.Fatalf("%+v %s %v, preview:\n%s", step.to, what, c.got, p.Preview())
			}
		}
		b.wantHolder(step.holder)
		if config, err := server.LoadConfig(state.ModeSystem); err != nil || config.Relay != "Home" || config.Direct != (step.holder == "relay") {
			t.Fatalf("config %+v, err %v", config, err)
		}
	}
}

// TestAFailedSwitchKeepsTheWay breaks a switch in every direction after the old way was given up.
func TestAFailedSwitchKeepsTheWay(t *testing.T) {
	breakProxy := func(b *bareMachine) { b.broken = true }
	breakDirect := func(b *bareMachine) { b.refuse = true }
	for name, c := range map[string]struct {
		before  []Request
		to      Request
		breakIt func(*bareMachine)
	}{
		"proxy to port 443":          {[]Request{install(proxy.Caddy)}, toDirect, breakDirect},
		"port 443 to installed":      {[]Request{toDirect}, install(proxy.Traefik), breakProxy},
		"port 443 to stopped proxy":  {[]Request{install(proxy.Caddy), toDirect}, toAny, breakProxy},
		"proxy to installed":         {[]Request{install(proxy.Caddy)}, install(proxy.Traefik), breakProxy},
		"installed to stopped proxy": {[]Request{install(proxy.Caddy), install(proxy.Traefik)}, use(proxy.Caddy), breakProxy},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBareMachine(t)
			for _, r := range c.before {
				r.Domain = "relay.example"
				b.change(r)
			}
			holder := b.holder()
			before, err := server.LoadConfig(state.ModeSystem)
			if err != nil {
				t.Fatal(err)
			}
			p, err := b.prepare(t.Context(), c.to)
			if err != nil {
				t.Fatal(err)
			}
			c.breakIt(b)
			if _, err := b.apply(t.Context(), p, true); err == nil || strings.Contains(err.Error(), "failed as well") {
				t.Fatalf("got %v", err)
			}
			b.broken, b.refuse = false, false
			after, err := server.LoadConfig(state.ModeSystem)
			if err != nil {
				t.Fatal(err)
			}
			wantEqual(t, after, before)
			b.wantHolder(holder)
		})
	}
}

func TestRemovalGivesPort443Back(t *testing.T) {
	b := newBareMachine(t)
	b.change(Request{Domain: "relay.example", Install: proxy.Caddy})
	b.change(toDirect)
	// A proxy that does not start is no dead end.
	b.stuck = true
	if _, err := b.removeAll(t.Context()); err == nil || b.direct {
		t.Fatalf("err %v, relay %v", err, b.direct)
	}
	b.stuck = false
	if _, err := b.removeAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := b.holder(); got != "caddy" {
		t.Fatalf("port 443 belongs to %s", got)
	}
	_, err := os.Stat(filepath.Join(b.root, routeOf[proxy.Caddy].file))
	if text, _ := os.ReadFile(filepath.Join(b.root, "etc/caddy/Caddyfile")); !errors.Is(err, os.ErrNotExist) || string(text) != ":80 {\n}\n" {
		t.Fatalf("route: %v, Caddyfile:\n%s", err, text)
	}

	// A proxy that stays stopped beside another one only loses its route.
	b = newBareMachine(t)
	b.change(Request{Domain: "relay.example", Install: proxy.Caddy})
	b.change(install(proxy.Traefik))
	if _, err := b.removeAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	for kind, r := range routeOf {
		if _, err := os.Stat(filepath.Join(b.root, r.file)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the route of %s is left: %v", kind, err)
		}
	}
	if got := b.holder(); got != "traefik" {
		t.Fatalf("port 443 belongs to %s", got)
	}
}

func TestSwitchRefuses(t *testing.T) {
	want := func(b *bareMachine, r Request, code output.Code, text string) {
		t.Helper()
		_, err := b.prepare(t.Context(), r)
		var e *core.Error
		if !errors.As(err, &e) || e.Code != code || !strings.Contains(e.Message, text) {
			t.Fatalf("%+v: got %v", r, err)
		}
	}
	b := newBareMachine(t)
	want(b, Request{Domain: "relay.example", Proxy: proxy.Caddy, Install: proxy.Caddy}, output.CodeUsage, "only one")
	want(b, toDirect, output.CodeUsage, "not a domain name")

	// Somebody else has the port.
	b.put("etc/caddy/Caddyfile", "")
	if err := b.serve(proxy.Caddy); err != nil {
		t.Fatal(err)
	}
	want(b, Request{Domain: "relay.example", Direct: true}, output.CodeInvalidRequest, "port 443 is in use by caddy")

	b = newBareMachine(t)
	b.change(Request{Domain: "relay.example", Install: proxy.Caddy})
	want(b, install(proxy.Caddy), output.CodeInvalidRequest, "already")
	b.change(toDirect)
	want(b, Request{Domain: "new.example", Proxy: proxy.Any}, output.CodeInvalidRequest, "still has the route for relay.example")
}

// TestPort443TakesTheSwitchBack goes to port 443 and back to the parked proxy, also without success.
func TestPort443TakesTheSwitchBack(t *testing.T) {
	r := newRHEL(t)
	r.setUp(Request{Domain: "relay.example"})
	r.asService()
	p := r.plan(toDirect)
	if !p.Revokes || !strings.Contains(p.Preview(), "setsebool -P httpd_can_network_connect off") {
		t.Fatalf("preview:\n%s", p.Preview())
	}
	r.failStart = true
	if _, err := r.apply(t.Context(), p, true); err == nil || !r.on || !r.remembered() {
		t.Fatalf("on %v, err %v", r.on, err)
	}
	r.failStart = false
	if _, err := r.apply(t.Context(), r.plan(toDirect), true); err != nil || r.on || r.remembered() {
		t.Fatalf("on %v, err %v", r.on, err)
	}
	if back := r.plan(toAny); !back.Allows {
		t.Fatalf("preview:\n%s", back.Preview())
	}
	if _, err := r.apply(t.Context(), r.plan(toAny), true); err != nil || !r.on || !r.remembered() {
		t.Fatalf("on %v, err %v", r.on, err)
	}
}

// asService makes Caddy a unit of systemd, which a switch can stop.
func (r *rhel) asService() {
	caddy := r.proxies.Processes
	stopped := false
	r.proxies.Processes = func() ([]proxy.Process, error) {
		if stopped {
			return nil, nil
		}
		list, err := caddy()
		list[0].Cgroup = "0::/system.slice/caddy.service\n"
		return list, err
	}
	run := r.proxies.Run
	r.proxies.Run = func(ctx context.Context, c proxy.Command) (string, error) {
		if c.Argv[0] == "systemctl" {
			stopped = slices.Contains(c.Argv, "stop") || slices.Contains(c.Argv, "disable")
		}
		return run(ctx, c)
	}
}
