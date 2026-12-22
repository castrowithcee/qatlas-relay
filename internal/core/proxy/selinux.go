package proxy

import (
	"context"
	"fmt"
	"strings"
)

// connectBoolean is the SELinux switch that lets a web server open connections, also to the relay.
const connectBoolean = "httpd_can_network_connect"

// ConnectCommand is what AllowConnect runs, for people to read.
func ConnectCommand(on bool) string { return strings.Join(connectArgs(on), " ") }

func connectArgs(on bool) []string {
	value := "off"
	if on {
		value = "on"
	}
	return []string{"setsebool", "-P", connectBoolean, value}
}

// AllowConnect sets the switch for good.
func (h Host) AllowConnect(ctx context.Context, on bool) error { return h.do(ctx, connectArgs(on)...) }

// Confined reports whether SELinux holds the proxy in the domain of web servers. Containers have their own.
func (h Host) Confined(p Proxy) bool {
	if p.Container != "" {
		return false
	}
	label, err := read(h.path(fmt.Sprintf("/proc/%d/attr/current", p.process.PID)))
	parts := strings.Split(string(label), ":")
	return err == nil && len(parts) > 2 && parts[2] == "httpd_t"
}

// ConnectBlocked reports whether SELinux is enforcing and the switch is off. Debian and Ubuntu are left alone.
func (h Host) ConnectBlocked(ctx context.Context) bool {
	if h.debian() || h.output(ctx, "getenforce") != "Enforcing" {
		return false
	}
	return strings.HasSuffix(h.output(ctx, "getsebool", connectBoolean), "--> off")
}

// SELinux reports whether the system has it switched on, enforcing or not.
func (h Host) SELinux(ctx context.Context) bool {
	mode := h.output(ctx, "getenforce")
	return mode == "Enforcing" || mode == "Permissive"
}

// output returns what a command printed, or nothing where it failed, as on a system that does not have it.
func (h Host) output(ctx context.Context, argv ...string) string {
	out, err := h.Run(ctx, Command{Argv: argv})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (h Host) debian() bool {
	release, err := read(h.path("/etc/os-release"))
	return err == nil && isDebian(string(release))
}
