package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
)

// fakeServer answers the setup without a machine and returns the plans it carried out.
func fakeServer(t *testing.T) *[]setup.Plan {
	t.Helper()
	var applied []setup.Plan
	oldPrepare, oldApply := prepareServer, applyServer
	t.Cleanup(func() { prepareServer, applyServer = oldPrepare, oldApply })
	prepareServer = func(_ context.Context, r setup.Request) (setup.Plan, error) {
		return setup.Plan{Config: server.Config{Domain: r.Domain, Relay: r.Relay, Listen: "127.0.0.1:4480", Direct: r.Direct},
			Import: r.Import, Route: proxy.Plan{Proxy: proxy.Proxy{Kind: max(r.Proxy, r.Install)}}}, nil
	}
	applyServer = func(_ context.Context, p setup.Plan, confirmed bool) (setup.Result, error) {
		if !confirmed {
			t.Error("the confirmation is missing")
		}
		applied = append(applied, p)
		return setup.Result{Address: "https://" + p.Config.Domain, Proxy: p.Way(), Listen: p.Config.Listen}, nil
	}
	return &applied
}

func TestServerSetupNeedsAConfirmation(t *testing.T) {
	applied := fakeServer(t)
	code, _, _ := run(t, "server", "setup", "relay.example", "--proxy", "caddy")
	if code == 0 || len(*applied) != 0 {
		t.Fatalf("code %d, applied %v", code, *applied)
	}
	code, out, errOut := run(t, "--output", "json", "server", "setup", "relay.example", "--proxy", "caddy", "--name", "Home", "--yes")
	if code != 0 || len(*applied) != 1 || (*applied)[0].Config.Relay != "Home" {
		t.Fatalf("code %d, stderr %q, applied %v", code, errOut, *applied)
	}
	for _, want := range []string{`"address":"https://relay.example"`, `"port_443":"proxy","proxy":"caddy"`, `"listen":"127.0.0.1:4480"`} {
		if !strings.Contains(out, want) {
			t.Errorf("%q misses %s", out, want)
		}
	}
	if code, _, _ := run(t, "server", "setup", "relay.example", "--proxy", "other", "--yes"); code != 2 || len(*applied) != 1 {
		t.Fatalf("code %d for an unknown proxy", code)
	}
	if code, _, _ := run(t, "server", "setup", "relay.example", "--install", "traefik", "--yes"); code != 0 || (*applied)[1].Route.Proxy.Kind != proxy.Traefik {
		t.Fatalf("code %d, applied %v", code, *applied)
	}
}

func TestServerSwitchNeedsNoDomain(t *testing.T) {
	applied := fakeServer(t)
	code, out, _ := run(t, "--output", "json", "server", "setup", "--port-443", "--yes")
	if code != 0 || len(*applied) != 1 || !(*applied)[0].Config.Direct || !strings.Contains(out, `"port_443":"relay"`) {
		t.Fatalf("code %d, output %q, applied %v", code, out, *applied)
	}
}
