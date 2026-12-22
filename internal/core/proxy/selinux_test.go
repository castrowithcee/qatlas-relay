package proxy

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestConfined(t *testing.T) {
	w := newWorld(t)
	w.write("/proc/7/attr/current", "system_u:system_r:httpd_t:s0\x00")
	w.write("/proc/8/attr/current", "system_u:system_r:unconfined_service_t:s0\x00")
	for _, c := range []struct {
		p    Proxy
		want bool
	}{
		{Proxy{process: Process{PID: 7}}, true},
		{Proxy{process: Process{PID: 7}, Container: "web"}, false},
		{Proxy{process: Process{PID: 8}}, false},
		{Proxy{process: Process{PID: 9}}, false},
	} {
		if got := w.Confined(c.p); got != c.want {
			t.Errorf("%+v: got %v", c.p, got)
		}
	}
}

// answers plays the commands of a RHEL system; a command that is not named does not exist.
func answers(commands map[string]string) func(context.Context, Command) (string, error) {
	return func(_ context.Context, c Command) (string, error) {
		out, ok := commands[strings.Join(c.Argv, " ")]
		if !ok {
			return "", errors.New("not found")
		}
		return out, nil
	}
}

func TestConnectBlocked(t *testing.T) {
	for name, c := range map[string]struct {
		release, mode, boolean string
		want                   bool
	}{
		"blocked":    {"ID=rocky\n", "Enforcing\n", "off", true},
		"on already": {"ID=rocky\n", "Enforcing\n", "on", false},
		"permissive": {"ID=rocky\n", "Permissive\n", "off", false},
		"no SELinux": {"ID=rocky\n", "", "off", false},
		"Ubuntu":     {"ID=ubuntu\n", "Enforcing\n", "off", false},
	} {
		w := newWorld(t)
		w.write("/etc/os-release", c.release)
		commands := map[string]string{"getsebool " + connectBoolean: connectBoolean + " --> " + c.boolean + "\n"}
		if c.mode != "" {
			commands["getenforce"] = c.mode
		}
		w.Run = answers(commands)
		if got := w.ConnectBlocked(t.Context()); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestFirewallHint(t *testing.T) {
	zone := func(services, ports, rules string) string {
		return "public (active)\n  target: default\n  services: " + services + "\n  ports: " + ports + "\n  rich rules: \n" + rules
	}
	for name, c := range map[string]struct {
		zone, want string
	}{
		"closed":    {zone("ssh", "", ""), "ports 80 and 443 in the zone public"},
		"half":      {zone("ssh http", "", ""), "port 443 in the zone public. Open with: sudo firewall-cmd --permanent --zone=public --add-service=https &&"},
		"services":  {zone("ssh http https", "", ""), ""},
		"ports":     {zone("ssh", "80/tcp 400-500/tcp", ""), ""},
		"rich rule": {zone("ssh http", "", "\trule family=\"ipv4\" service name=\"https\" accept\n"), ""},
		"accept":    {"trusted\n  target: ACCEPT\n  services: \n", ""},
		"unknown":   {"", ""},
	} {
		w := newWorld(t)
		commands := map[string]string{"firewall-cmd --state": "running\n", "firewall-cmd --get-default-zone": "public\n"}
		if c.zone != "" {
			commands["firewall-cmd --zone=public --list-all"] = c.zone
		}
		w.Run = answers(commands)
		got := w.FirewallHint(t.Context(), "80", "443")
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestFirewallHintUsesTheZoneOfTheInterface(t *testing.T) {
	w := newWorld(t)
	w.Run = answers(map[string]string{
		"firewall-cmd --state": "running", "ip -o route show default": "default via 192.0.2.1 dev eth0 proto dhcp\n",
		"firewall-cmd --get-zone-of-interface=eth0": "external\n",
		"firewall-cmd --zone=external --list-all":   "external\n  target: default\n  services: ssh\n",
	})
	if got := w.FirewallHint(t.Context(), "443"); !strings.Contains(got, "zone external") {
		t.Fatalf("got %q", got)
	}
	w.write("/etc/os-release", "ID=debian\n")
	if got := w.FirewallHint(t.Context(), "443"); got != "" {
		t.Fatalf("on Debian: %q", got)
	}
	w = newWorld(t)
	w.Run = answers(nil)
	if got := w.FirewallHint(t.Context(), "443"); got != "" {
		t.Fatalf("without firewalld: %q", got)
	}
}
