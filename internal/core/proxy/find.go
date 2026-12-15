package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// Proxy is a reverse proxy that runs on this machine.
type Proxy struct {
	Kind Kind
	// Container is the name of the Docker container it runs in, empty for a program of the system.
	Container string
	// Listen is the IP address of this machine on which the proxy reaches the relay.
	Listen string
	// Sources are the networks its connections to the relay come from.
	Sources []netip.Prefix
	// Entry is the address on which it takes HTTPS connections.
	Entry string

	process Process
	mounts  []mount
	port    string // the port it uses for HTTPS itself
	restart string // restart policy of the container
}

type mount struct{ Source, Destination string }

// maxSystemUID is the highest user ID that Linux distributions give to system users.
const maxSystemUID = 999

var loopback = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}

// NoneError says that no proxy serves port 443 of this machine. Only then one can be installed.
type NoneError struct{ Reason *core.Error }

func (e *NoneError) Error() string { return e.Reason.Error() }

func (e *NoneError) Unwrap() error { return e.Reason }

// Find returns the proxy that serves port 443 of this machine, or could. want limits the choice to one kind.
func (h Host) Find(ctx context.Context, want Kind) (Proxy, error) {
	list, err := h.Processes()
	if err != nil {
		return Proxy{}, err
	}
	found, unread := h.candidates(ctx, list)
	if want != "" && want != Any {
		found = slices.DeleteFunc(found, func(p Proxy) bool { return p.Kind != want })
	}
	switch len(found) {
	case 0:
		message := "no reverse proxy that serves port 443 runs on this machine"
		if unread != nil {
			message += fmt.Sprintf(" (a container could not be read: %v)", unread)
		}
		return Proxy{}, &NoneError{&core.Error{Code: output.CodeNotFound, Message: message,
			NextStep: "Start Caddy, Traefik or nginx, then repeat the command. Or let qrelay install one with --install caddy or --install traefik."}}
	case 1:
		return found[0], nil
	}
	var names []string
	for _, p := range found {
		names = append(names, p.String())
	}
	return Proxy{}, &core.Error{Code: output.CodeInvalidRequest, Message: "several reverse proxies run on this machine: " + strings.Join(names, ", "),
		NextStep: "Name the one that serves port 443 with --proxy, or stop the others."}
}

// candidates lists the proxies that serve port 443 or could, and why a container could not be read. A container that
// has the port comes before programs of the system, which then do not have it.
func (h Host) candidates(ctx context.Context, list []Process) (found []Proxy, unread error) {
	var inside, outside []Proxy
	for _, p := range list {
		// Only the main process of nginx knows the configuration.
		if p.Foreign || p.Name == string(Nginx) && !slices.Contains(p.Args, "master") {
			continue
		}
		if p.Container == "" {
			// The program of a person could name any file as its configuration, and qrelay writes as root.
			if p.UID > maxSystemUID {
				continue
			}
			outside = append(outside, Proxy{Kind: Kind(p.Name), Listen: "127.0.0.1", Sources: loopback, Entry: "127.0.0.1:443", process: p, port: "443"})
			continue
		}
		found, ok, err := h.inspect(ctx, p)
		unread = errors.Join(unread, err)
		if ok {
			inside = append(inside, found)
		}
	}
	if len(inside) > 0 {
		return inside, unread
	}
	owners := h.Owners(ctx, "443")
	return slices.DeleteFunc(outside, func(p Proxy) bool { return len(owners) > 0 && !slices.Contains(owners, string(p.Kind)) }), unread
}

// String names the proxy for people.
func (p Proxy) String() string {
	if p.Container != "" {
		return fmt.Sprintf("%s in the container %s", p.Kind, p.Container)
	}
	return string(p.Kind)
}

// owners names the programs that listen on a port, as far as this can be found out.
func (h Host) owners(ctx context.Context, port string) []string {
	out, err := h.Run(ctx, Command{Argv: []string{"ss", "-H", "-ltnp", "sport = :" + port}})
	if err != nil {
		return nil
	}
	var names []string
	for _, part := range strings.Split(out, `("`)[1:] {
		name, _, _ := strings.Cut(part, `"`)
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// container is the part of docker inspect that counts here.
type container struct {
	Name       string
	State      struct{ Pid int }
	HostConfig struct {
		NetworkMode   string
		RestartPolicy struct {
			Name              string
			MaximumRetryCount int
		}
	}
	Mounts []mount

	NetworkSettings struct {
		Ports    map[string][]struct{ HostIp, HostPort string }
		Networks map[string]struct {
			Gateway, IPAddress string
			IPPrefixLen        int
		}
	}
}

// restartPolicy is the policy as docker update takes it.
func (c container) restartPolicy() string {
	p := c.HostConfig.RestartPolicy
	switch {
	case p.Name == "":
		return "no"
	case p.Name == "on-failure" && p.MaximumRetryCount > 0:
		return fmt.Sprintf("%s:%d", p.Name, p.MaximumRetryCount)
	}
	return p.Name
}

// inspect returns the proxy of a container, or false when the container does not serve port 443 of this machine.
func (h Host) inspect(ctx context.Context, p Process) (Proxy, bool, error) {
	text, err := h.Run(ctx, Command{Argv: []string{"docker", "inspect", "--type", "container", p.Container}})
	if err != nil {
		return Proxy{}, false, err
	}
	var all []container
	if err := json.Unmarshal([]byte(text), &all); err != nil || len(all) != 1 {
		return Proxy{}, false, fmt.Errorf("read docker inspect: %d containers, %w", len(all), err)
	}
	c := all[0]
	// Anyone can name a control group of their own like one of Docker, but not move into the real one.
	if real, err := h.Cgroup(c.State.Pid); err != nil || real != p.Cgroup {
		return Proxy{}, false, err
	}
	out := Proxy{Kind: Kind(p.Name), Container: strings.TrimPrefix(c.Name, "/"), process: p, mounts: c.Mounts,
		restart: c.restartPolicy()}
	if c.HostConfig.NetworkMode == "host" {
		out.Listen, out.Sources, out.Entry, out.port = "127.0.0.1", loopback, "127.0.0.1:443", "443"
		return out, true, nil
	}
	for inner, bindings := range c.NetworkSettings.Ports {
		for _, b := range bindings {
			if b.HostPort != "443" || !strings.HasSuffix(inner, "/tcp") {
				continue
			}
			ip, err := netip.ParseAddr(b.HostIp)
			if err != nil || ip.IsUnspecified() {
				ip = netip.MustParseAddr("127.0.0.1")
			}
			out.Entry, out.port = netip.AddrPortFrom(ip, 443).String(), strings.TrimSuffix(inner, "/tcp")
		}
	}
	if out.Entry == "" {
		return Proxy{}, false, nil
	}
	err = out.reach(c)
	return out, err == nil, err
}

// reach sets how the container and the relay reach each other: over the first network that has an address of this
// machine.
func (p *Proxy) reach(c container) error {
	var names []string
	for name, n := range c.NetworkSettings.Networks {
		if n.Gateway != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " has no network that reaches this machine",
			NextStep: "Connect the container to a bridge network, then repeat the command."}
	}
	slices.Sort(names)
	n := c.NetworkSettings.Networks[names[0]]
	ip, err := netip.ParseAddr(n.IPAddress)
	if err != nil {
		return err
	}
	p.Listen, p.Sources = n.Gateway, []netip.Prefix{netip.PrefixFrom(ip, n.IPPrefixLen).Masked()}
	return nil
}

// hostPath translates a path the proxy sees into one of this machine. Within a container only a mounted folder
// works: a single mounted file cannot be replaced, and another file beside it would stay invisible.
func (h Host) hostPath(p Proxy, file string) (string, error) {
	if p.Container == "" {
		return h.path(file), nil
	}
	file = path.Clean(file)
	best := mount{}
	for _, m := range p.mounts {
		if strings.HasPrefix(file, strings.TrimSuffix(m.Destination, "/")+"/") && len(m.Destination) > len(best.Destination) {
			best = m
		}
	}
	if best.Destination == "" {
		return "", &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("the folder %s of %s is not mounted from this machine", path.Dir(file), p),
			NextStep: "Mount the whole folder with the configuration into the container, then repeat the command."}
	}
	return h.path(path.Join(best.Source, strings.TrimPrefix(file, strings.TrimSuffix(best.Destination, "/")))), nil
}

// command runs the program of the proxy beside the running one.
func (h Host) command(ctx context.Context, p Proxy, args ...string) (string, error) {
	if p.Container != "" {
		return h.Run(ctx, Command{Argv: append([]string{"docker", "exec", p.Container, string(p.Kind)}, args...)})
	}
	return h.Run(ctx, Command{Argv: append([]string{p.process.Executable}, args...), As: &p.process})
}

// option returns the value of the first of names among the arguments, given as "name value" or "name=value".
func option(args []string, names ...string) string {
	for i, a := range args {
		for _, n := range names {
			if a == n && i+1 < len(args) {
				return args[i+1]
			}
			if v, ok := strings.CutPrefix(a, n+"="); ok {
				return v
			}
		}
	}
	return ""
}
