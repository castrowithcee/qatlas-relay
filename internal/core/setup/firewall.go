package setup

import (
	"context"
	"net/netip"
	"slices"
)

// firewallHint is about the ports this server needs from the outside: 443, and 80 where the proxy takes it.
func (m machine) firewallHint(ctx context.Context, p Plan) string {
	if p.Config.Direct {
		return m.proxies.FirewallHint(ctx, "443")
	}
	// Docker opens the ports of a container with its own network itself, past firewalld.
	if listen, err := netip.ParseAddrPort(p.Config.Listen); err != nil || !listen.Addr().IsLoopback() {
		return ""
	}
	ports := []string{"443"}
	if slices.Contains(m.proxies.Owners(ctx, "80"), string(p.kind())) {
		ports = []string{"80", "443"}
	}
	return m.proxies.FirewallHint(ctx, ports...)
}
