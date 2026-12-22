package proxy

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// services are the names firewalld gives to the ports of a web server.
var services = map[string]string{"80": "http", "443": "https"}

// FirewallHint says how to open those of the ports that firewalld closes for incoming connections. It is empty where
// all are open or this cannot be found out, and on Debian and Ubuntu. It changes nothing.
func (h Host) FirewallHint(ctx context.Context, ports ...string) string {
	if h.debian() || h.output(ctx, "firewall-cmd", "--state") != "running" {
		return ""
	}
	zone := h.incomingZone(ctx)
	if zone == "" {
		return ""
	}
	closed, known := closedPorts(h.output(ctx, "firewall-cmd", "--zone="+zone, "--list-all"), ports)
	if !known || len(closed) == 0 {
		return ""
	}
	open := "sudo firewall-cmd --permanent --zone=" + zone
	for _, port := range closed {
		open += " --add-service=" + services[port]
	}
	noun := "port"
	if len(closed) > 1 {
		noun = "ports"
	}
	return fmt.Sprintf("firewalld blocks %s %s in the zone %s. Open with: %s && sudo firewall-cmd --reload",
		noun, strings.Join(closed, " and "), zone, open)
}

// incomingZone is the zone of the interface of the default route, or else the default zone.
func (h Host) incomingZone(ctx context.Context) string {
	fields := strings.Fields(h.output(ctx, "ip", "-o", "route", "show", "default"))
	if i := slices.Index(fields, "dev"); i >= 0 && i+1 < len(fields) {
		if zone := h.output(ctx, "firewall-cmd", "--get-zone-of-interface="+fields[i+1]); zone != "" {
			return zone
		}
	}
	return h.output(ctx, "firewall-cmd", "--get-default-zone")
}

// closedPorts reads what firewall-cmd --list-all prints. known is false for a text without the list of services.
func closedPorts(zone string, ports []string) (closed []string, known bool) {
	var names, numbers, rules []string
	for line := range strings.Lines(zone) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch {
		case key == "target" && strings.TrimSpace(value) == "ACCEPT":
			return nil, true
		case key == "services":
			names, known = strings.Fields(value), true
		case key == "ports":
			numbers = strings.Fields(value)
		case strings.HasPrefix(strings.TrimSpace(line), "rule ") && strings.Contains(line, "accept"):
			rules = append(rules, line)
		}
	}
	for _, port := range ports {
		name := services[port]
		open := slices.Contains(names, name) || slices.ContainsFunc(numbers, func(r string) bool { return covers(r, port) }) ||
			slices.ContainsFunc(rules, func(r string) bool {
				return strings.Contains(r, `name="`+name+`"`) || strings.Contains(r, `port="`+port+`"`)
			})
		if !open {
			closed = append(closed, port)
		}
	}
	return closed, known
}

// covers reports whether an entry such as "443/tcp" or "400-500/tcp" includes the port.
func covers(entry, port string) bool {
	span, protocol, _ := strings.Cut(entry, "/")
	first, last, ok := strings.Cut(span, "-")
	if !ok {
		last = first
	}
	n, _ := strconv.Atoi(port)
	low, err1 := strconv.Atoi(first)
	high, err2 := strconv.Atoi(last)
	return protocol == "tcp" && err1 == nil && err2 == nil && low <= n && n <= high
}
