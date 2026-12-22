package setup

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// ways counts what the request says about port 443.
func (r Request) ways() int {
	n := 0
	for _, is := range []bool{r.Direct, r.Proxy != "", r.Install != ""} {
		if is {
			n++
		}
	}
	return n
}

// choose works out who serves port 443 from now on, and what has to give it up for that.
func (m machine) choose(ctx context.Context, r Request, p *Plan) error {
	given := r.ways()
	if given > 1 {
		return &core.Error{Code: output.CodeUsage, Message: "only one can serve port 443", NextStep: "Use one of --proxy, --install and --port-443."}
	}
	if p.old.Direct {
		// systemd opened the port for the relay.
		m.proxies.Leaving = []string{"qrelay", "systemd"}
	}
	if r.Direct || given == 0 && p.old.Direct {
		return m.chooseDirect(ctx, p)
	}
	if parked := p.old.Parked; parked != nil && r.wants(parked.Proxy, p.old) {
		return m.chooseParked(ctx, p)
	}
	if r.Install != "" {
		if err := m.leaveProxy(ctx, p); err != nil {
			return err
		}
	}
	p.Config.Direct = false
	var err error
	if p.Route, err = m.planRoute(ctx, r, p.old, &p.route); err != nil {
		return err
	}
	p.Config.Listen, p.Config.Proxies, p.Config.Route = p.route.Target, p.Route.Proxy.Sources, &p.Route.Record
	if parked := p.Config.Parked; parked != nil && parked.Route.File == p.Route.Record.File {
		p.Config.Parked = nil // somebody started it again
	}
	if p.Route.Install != nil {
		p.Config.Route = nil // known as soon as the proxy runs
	}
	return nil
}

// wants reports whether the request means the proxy that was stopped and not the one that runs.
func (r Request) wants(stopped proxy.Stopped, old server.Config) bool {
	switch {
	case r.Proxy == proxy.Any:
		return old.Direct
	case r.Proxy != "":
		return r.Proxy == stopped.Kind && (old.Route == nil || old.Route.Kind != stopped.Kind)
	}
	return r.Install == stopped.Kind && stopped.Unit != ""
}

// leaveProxy plans to stop the proxy that serves the relay now. Its route stays, so it can serve the relay again.
// It takes the place of a proxy that was parked before.
func (m *machine) leaveProxy(ctx context.Context, p *Plan) error {
	if p.old.Route == nil {
		return nil
	}
	running, err := m.proxies.Find(ctx, p.old.Route.Kind)
	var none *proxy.NoneError
	if errors.As(err, &none) || err == nil && running.Container != p.old.Route.Container {
		return nil // whoever has the port is found by its name
	}
	if err != nil {
		return err
	}
	stopped, err := m.proxies.Stoppable(ctx, running)
	if err != nil {
		return err
	}
	p.Stops = &stopped
	p.Config.Parked = &server.Parked{Proxy: stopped, Domain: p.old.Domain, Listen: p.old.Listen, Sources: p.old.Proxies, Entry: running.Entry, Route: *p.old.Route, Confined: m.proxies.Confined(running)}
	m.proxies.Leaving = append(m.proxies.Leaving, string(stopped.Kind))
	if stopped.Container != "" {
		m.proxies.Leaving = append(m.proxies.Leaving, "docker-proxy")
	}
	return nil
}

func (m machine) chooseDirect(ctx context.Context, p *Plan) error {
	if !p.old.Direct {
		if err := m.leaveProxy(ctx, p); err != nil {
			return err
		}
	}
	if owners := m.proxies.Owners(ctx, "443"); len(owners) > 0 {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "port 443 is in use by " + strings.Join(owners, ", "),
			NextStep: "Stop this program, or set the server up behind a reverse proxy: repeat the command without --port-443."}
	}
	p.Config.Direct, p.Config.Listen, p.Config.Proxies, p.Config.Route = true, server.DirectListen, nil, nil
	return nil
}

func (m machine) chooseParked(ctx context.Context, p *Plan) error {
	parked := *p.old.Parked
	if parked.Domain != p.Config.Domain {
		return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%s still has the route for %s", parked.Proxy, parked.Domain),
			NextStep: "Switch to it with this domain first, then change the domain."}
	}
	p.Config.Parked = nil
	if err := m.leaveProxy(ctx, p); err != nil {
		return err
	}
	p.Starts = &parked.Proxy
	p.Config.Direct, p.Config.Listen, p.Config.Proxies, p.Config.Route = false, parked.Listen, parked.Sources, &parked.Route
	return nil
}

// Preview shows every change to a person.
func (p Plan) Preview() string {
	var parts []string
	if p.Revokes {
		parts = append(parts, "Turns off the SELinux switch that qrelay turned on: "+proxy.ConnectCommand(false))
	}
	if p.Import != nil {
		parts = append(parts, fmt.Sprintf("Goes on with the server %q as exported on %s, with its key, members, groups and rights.",
			p.Import.Relay, p.Import.Created.Local().Format("2006-01-02 15:04")))
	}
	if p.Replaces {
		parts = append(parts, "Replaces the server that this machine has. Its members cannot connect any more. Its state stays aside in its folder.")
	}
	if p.Stops != nil {
		parts = append(parts, fmt.Sprintf("Stops %s. Every other site behind it goes offline.", p.Stops))
	}
	switch {
	case p.Config.Direct:
		parts = append(parts, "The relay takes port 443 itself and gets the certificate for the domain from Let's Encrypt, whose terms of service apply. No other service can use the port.")
	case p.Starts != nil:
		parts = append(parts, fmt.Sprintf("Starts %s again, with the route that it still has.", p.Starts))
	default:
		parts = append(parts, p.Route.Preview())
	}
	if p.Allows {
		parts = append(parts, fmt.Sprintf("SELinux keeps %s from reaching the relay. Allows it for good, for every web server of this machine: %s",
			p.Way(), proxy.ConnectCommand(true)))
	}
	return strings.Join(parts, "\n\n")
}

// Way names who serves port 443 after the plan.
func (p Plan) Way() string {
	switch {
	case p.Config.Direct:
		return ""
	case p.Starts != nil:
		return p.Starts.String()
	}
	return p.Route.Proxy.String()
}

// kind is the proxy that serves the relay after the plan.
func (p Plan) kind() proxy.Kind {
	if p.Starts != nil {
		return p.Starts.Kind
	}
	return p.Route.Proxy.Kind
}

// enter makes the way to the relay that the plan names, after whoever had port 443 gave it up.
func (m machine) enter(ctx context.Context, p Plan, done *proxy.Steps) (Plan, error) {
	if p.Config.Direct {
		p.entry = directEntry
		return m.revoke(ctx, p, done)
	}
	p, err := m.allow(ctx, p, done)
	if err != nil {
		return Plan{}, err
	}
	if p.Starts != nil {
		// One that fails to start is enabled and would try again.
		done.Add(func(ctx context.Context) error { return m.proxies.Stop(ctx, *p.Starts) })
		if err := m.proxies.Start(ctx, *p.Starts); err != nil {
			return Plan{}, err
		}
		p.entry = p.old.Parked.Entry
		return p, nil
	}
	if p.Route.Install != nil {
		if p, err = m.bringProxy(ctx, p, done); err != nil {
			return Plan{}, err
		}
	}
	if err := m.proxies.Apply(ctx, p.Route); err != nil {
		return Plan{}, err
	}
	done.Add(func(ctx context.Context) error { return m.proxies.Undo(ctx, p.Route) })
	p.entry = p.Route.Proxy.Entry
	return p, nil
}

// directEntry is where this machine reaches a server that has port 443 to itself.
const directEntry = "127.0.0.1:443"

// routes are the routes that a configuration still needs.
func routes(c server.Config) []proxy.Record {
	var out []proxy.Record
	if c.Route != nil {
		out = append(out, *c.Route)
	}
	if c.Parked != nil {
		out = append(out, c.Parked.Route)
	}
	return out
}

// dropRoutes removes the routes that the new configuration does not need any more and says what is left.
func (m machine) dropRoutes(ctx context.Context, old, now server.Config) string {
	needed := map[string]bool{}
	for _, r := range routes(now) {
		needed[r.File] = true
	}
	var left []string
	for _, r := range routes(old) {
		if needed[r.File] {
			continue
		}
		if err := m.proxies.Remove(ctx, r); err != nil {
			left = append(left, fmt.Sprintf("The route in %s could not be removed: %v", r.Kind, err))
		}
	}
	return strings.Join(left, " ")
}
