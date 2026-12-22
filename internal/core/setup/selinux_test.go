package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// rhel is a fake machine with SELinux enforcing, a confined Caddy and firewalld.
type rhel struct {
	*fakeMachine
	on   bool // the switch
	zone string
	sets []string
}

func newRHEL(t *testing.T) *rhel {
	t.Helper()
	r := &rhel{fakeMachine: newFakeMachine(t), zone: "ssh http https"}
	label := filepath.Join(r.root, "proc/0/attr")
	if err := os.MkdirAll(label, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(label, "current"), []byte("system_u:system_r:httpd_t:s0\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	caddy := r.proxies.Run
	r.proxies.Run = func(ctx context.Context, c proxy.Command) (string, error) {
		switch line := strings.Join(c.Argv, " "); {
		case line == "getenforce":
			return "Enforcing\n", nil
		case line == "getsebool httpd_can_network_connect":
			if r.on {
				return "httpd_can_network_connect --> on\n", nil
			}
			return "httpd_can_network_connect --> off\n", nil
		case c.Argv[0] == "setsebool":
			r.sets = append(r.sets, line)
			r.on = c.Argv[len(c.Argv)-1] == "on"
		case line == "firewall-cmd --state":
			return "running\n", nil
		case line == "firewall-cmd --get-default-zone":
			return "public\n", nil
		case strings.HasSuffix(line, "--list-all"):
			return "public\n  target: default\n  services: " + r.zone + "\n", nil
		}
		return caddy(ctx, c)
	}
	return r
}

func (r *rhel) remembered() bool {
	r.t.Helper()
	config, err := server.LoadConfig(state.ModeSystem)
	if err != nil {
		r.t.Fatal(err)
	}
	return config.ConnectAllowed
}

const allows = "setsebool -P httpd_can_network_connect on"

func TestTheSwitchIsSetAndTakenBack(t *testing.T) {
	r := newRHEL(t)
	p := r.plan(Request{Domain: "relay.example"})
	if !p.Allows || !strings.Contains(p.Preview(), allows) || len(r.sets) != 0 {
		t.Fatalf("allows %v, sets %v, preview:\n%s", p.Allows, r.sets, p.Preview())
	}
	r.viaProxy = func() (protocol.PublicKey, error) {
		if !r.on {
			return protocol.PublicKey{}, errors.New("502")
		}
		return r.key, nil
	}
	got, _ := r.setUp(Request{Domain: "relay.example"})
	if got.Warning != "" || !r.on || !r.remembered() {
		t.Fatalf("got %+v, on %v", got, r.on)
	}
	// Another setup keeps what is remembered.
	r.setUp(Request{Domain: "new.example"})
	if !r.remembered() || len(r.sets) != 1 {
		t.Fatalf("sets %v", r.sets)
	}
	if _, err := r.removeAll(t.Context()); err != nil || r.on || len(r.sets) != 2 {
		t.Fatalf("on %v, sets %v, err %v", r.on, r.sets, err)
	}
}

func TestAFailedSetupTakesTheSwitchBack(t *testing.T) {
	r := newRHEL(t)
	r.viaProxy = func() (protocol.PublicKey, error) { return r.key, errors.New("502") }
	if _, err := r.apply(t.Context(), r.plan(Request{Domain: "relay.example"}), true); err == nil {
		t.Fatal("no error")
	}
	if r.on || len(r.sets) != 2 {
		t.Fatalf("on %v, sets %v", r.on, r.sets)
	}
	r.wantNothing()
}

func TestASwitchThatWasOnStays(t *testing.T) {
	r := newRHEL(t)
	r.on = true
	if p := r.plan(Request{Domain: "relay.example"}); p.Allows {
		t.Fatal("asks for it")
	}
	r.setUp(Request{Domain: "relay.example"})
	if _, err := r.removeAll(t.Context()); err != nil || !r.on || len(r.sets) != 0 || r.remembered() {
		t.Fatalf("on %v, sets %v, err %v", r.on, r.sets, err)
	}
}

func TestAClosedFirewallIsAWarning(t *testing.T) {
	r := newRHEL(t)
	r.zone = "ssh"
	got, _ := r.setUp(Request{Domain: "relay.example"})
	if !strings.Contains(got.Warning, "firewalld blocks port 443") || slices.ContainsFunc(r.sets, func(s string) bool { return strings.Contains(s, "firewall") }) {
		t.Fatalf("got %q", got.Warning)
	}
}

// TestAnOlderConfigurationLeavesTheSwitch reads a file from before the field existed.
func TestAnOlderConfigurationLeavesTheSwitch(t *testing.T) {
	r := newRHEL(t)
	r.on = true
	dir, err := state.ConfigDir(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := `{"format": 1, "domain": "relay.example", "relay": "Home", "operator": "Ada", "listen": "127.0.0.1:4481", "proxies": []}`
	if err := os.WriteFile(filepath.Join(dir, "server.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	r.isSetUp = true
	if _, err := r.removeAll(t.Context()); err != nil || !r.on || len(r.sets) != 0 {
		t.Fatalf("on %v, sets %v, err %v", r.on, r.sets, err)
	}
}
