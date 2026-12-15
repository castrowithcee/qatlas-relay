// Package setup gives a machine the role of the server: its service, its configuration and the route in the reverse
// proxy that already serves port 443. Either all of it is in place afterwards or nothing.
package setup

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Request is what a person decides about the server. Only Domain is needed.
type Request struct {
	Domain   string
	Relay    string // name of the relay; the domain where empty
	Operator string
	Proxy    proxy.Kind // whichever runs where empty
	// Certificate, Key and Resolver are for proxy.Route.
	Certificate, Key, Resolver string
}

// Plan is a server that is not set up yet. Nobody but this package makes one.
type Plan struct {
	Config server.Config
	Route  proxy.Plan
	old    server.Config
}

// Result is a server after its setup.
type Result struct {
	Address string
	Proxy   string
	Listen  string
	// Warning is why the route could not be checked up to the relay, empty after a full check.
	Warning string
}

// machine is what the package changes; tests replace it.
type machine struct {
	proxies    proxy.Host
	changeable func() error
	installed  func(ctx context.Context) bool
	install    func(ctx context.Context) error // also restarts a service that runs
	remove     func(ctx context.Context) (string, error)
	freePort   func(ip string) (string, error)
	// probe returns the key of the relay that answers at address. via is where the connection goes instead of the
	// host in the address, if it is not empty.
	probe   func(ctx context.Context, address, via string) (protocol.PublicKey, error)
	timeout time.Duration
}

func thisMachine() machine {
	return machine{proxies: proxy.ThisHost(), changeable: Check,
		installed: func(ctx context.Context) bool { return service.IsInstalled(ctx, state.RoleServer) },
		install: func(ctx context.Context) error {
			_, err := service.Install(ctx, state.RoleServer, true)
			return err
		},
		remove:   func(ctx context.Context) (string, error) { return service.Remove(ctx, state.RoleServer) },
		freePort: freePort, probe: probe, timeout: 20 * time.Second}
}

// Check reports why the server cannot be set up here by the person who asks, or nil.
func Check() error { return service.Changeable(state.RoleServer) }

// Prepare works out the setup and changes nothing.
func Prepare(ctx context.Context, r Request) (Plan, error) { return thisMachine().prepare(ctx, r) }

// Apply carries out a plan. The server relays the connections of other people, so it needs confirmed.
func Apply(ctx context.Context, p Plan, confirmed bool) (Result, error) {
	return thisMachine().apply(ctx, p, confirmed)
}

// Remove takes the route and the service back. The state with the key of the server stays; Remove returns its folder.
func Remove(ctx context.Context) (string, error) { return thisMachine().removeAll(ctx) }

func (m machine) prepare(ctx context.Context, r Request) (Plan, error) {
	if err := m.changeable(); err != nil {
		return Plan{}, err
	}
	r.Domain = strings.ToLower(strings.TrimSpace(r.Domain))
	route := proxy.Route{Domain: r.Domain, Certificate: r.Certificate, Key: r.Key, Resolver: r.Resolver}
	if err := route.Check(); err != nil {
		return Plan{}, err
	}
	old, err := server.LoadConfig(state.ModeSystem)
	if err != nil {
		return Plan{}, err
	}
	p, err := m.proxies.Find(ctx, r.Proxy)
	if err != nil {
		return Plan{}, err
	}
	next := old
	next.Domain, next.Proxies = r.Domain, p.Sources
	if next.Listen, err = m.listen(ctx, old, p.Listen); err != nil {
		return Plan{}, err
	}
	for _, name := range []struct {
		given, fallback string
		to              *string
	}{{r.Relay, r.Domain, &next.Relay}, {r.Operator, old.Operator, &next.Operator}} {
		switch {
		case name.given != "":
			*name.to = name.given
		case old.Domain == "":
			*name.to = name.fallback
		}
	}
	// The server sends both names to its clients, which accept no others.
	for what, name := range map[string]*string{"relay": &next.Relay, "operator": &next.Operator} {
		if len(*name) > protocol.MaxName && what == "relay" && r.Relay == "" {
			*name = (*name)[:protocol.MaxName] // a long domain
		}
		if !protocol.ValidName(*name) {
			return Plan{}, &core.Error{Code: output.CodeUsage, Message: "the name of the " + what + " is not valid",
				NextStep: fmt.Sprintf("Use 1 to %d printable characters.", protocol.MaxName)}
		}
	}
	route.Target = next.Listen
	plan, err := m.proxies.Plan(ctx, p, route, old.Route)
	if err != nil {
		return Plan{}, err
	}
	next.Route = &plan.Record
	return Plan{Config: next, Route: plan, old: old}, nil
}

// listen keeps the port of a server that is set up already; another program has not taken that one.
func (m machine) listen(ctx context.Context, old server.Config, ip string) (string, error) {
	if host, port, err := net.SplitHostPort(old.Listen); err == nil && host == ip && m.installed(ctx) {
		return net.JoinHostPort(ip, port), nil
	}
	return m.freePort(ip)
}

func freePort(ip string) (string, error) {
	var err error
	for port := server.DefaultPort; port < server.DefaultPort+20; port++ {
		address := net.JoinHostPort(ip, strconv.Itoa(port))
		l, e := net.Listen("tcp", address)
		if e == nil {
			return address, l.Close()
		}
		err = e
	}
	return "", fmt.Errorf("no port for the relay is free: %w", err)
}

func (m machine) apply(ctx context.Context, p Plan, confirmed bool) (Result, error) {
	if !confirmed {
		return Result{}, &core.Error{Code: output.CodeConfirmationRequired,
			Message: "the server role is set up only after a confirmation", NextStep: "Review the effects, then repeat this request with --yes."}
	}
	if err := m.changeable(); err != nil {
		return Result{}, err
	}
	first := !m.installed(ctx)
	back := func(reason error) error { return m.back(context.WithoutCancel(ctx), p, first, reason) }
	if err := server.SaveConfig(state.ModeSystem, p.Config); err != nil {
		return Result{}, err
	}
	if err := m.install(ctx); err != nil {
		return Result{}, back(err)
	}
	key, err := m.await(ctx, "http://"+p.Config.Listen, "")
	if err != nil {
		return Result{}, back(fmt.Errorf("the server does not answer on %s: %w", p.Config.Listen, err))
	}
	if err := m.proxies.Apply(ctx, p.Route); err != nil {
		return Result{}, back(err)
	}
	address := "https://" + p.Config.Domain
	out := Result{Address: address, Proxy: p.Route.Proxy.String(), Listen: p.Config.Listen}
	found, err := m.await(ctx, address, p.Route.Proxy.Entry)
	switch {
	case err != nil && untested(err):
		out.Warning = "The route is in place, but the proxy has no certificate for " + p.Config.Domain +
			" yet. Make sure that the domain leads to this machine, then run the setup again to check."
	case err != nil || found != key:
		reason := &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%s does not pass WebSocket connections on to the relay", out.Proxy),
			NextStep: "The route was removed again. Make sure that the proxy reaches " + p.Config.Listen + ", also through a firewall, then repeat the command."}
		if err != nil {
			reason.Message += ": " + err.Error()
		}
		return Result{}, back(errors.Join(reason, m.proxies.Undo(context.WithoutCancel(ctx), p.Route)))
	}
	if old := p.old.Route; old != nil && old.File != p.Config.Route.File {
		if err := m.proxies.Remove(ctx, *old); err != nil {
			out.Warning = strings.TrimSpace(out.Warning + fmt.Sprintf(" The route in %s could not be removed: %v", old.Kind, err))
		}
	}
	return out, nil
}

// back takes a failed setup back, so nothing of it stays behind, and returns the reason.
func (m machine) back(ctx context.Context, p Plan, first bool, reason error) error {
	var err error
	if first {
		_, err = m.remove(ctx)
		var missing *core.Error
		if errors.As(err, &missing) && missing.Code == output.CodeNotFound {
			err = nil
		}
		err = errors.Join(err, server.RemoveConfig(state.ModeSystem))
	} else {
		err = errors.Join(server.SaveConfig(state.ModeSystem, p.old), m.install(ctx))
	}
	if err == nil {
		return reason
	}
	return &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("%v; taking the setup back failed as well: %v", reason, err),
		NextStep: "See what is left with: qrelay status"}
}

// await repeats the probe until the relay answers: a service needs a moment to start and a proxy to load its routes.
func (m machine) await(ctx context.Context, address, via string) (protocol.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	for {
		key, err := m.probe(ctx, address, via)
		if err == nil || ctx.Err() != nil {
			return key, err
		}
		select {
		case <-ctx.Done():
			return key, err
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// noTLS is a proxy that ends the connection before HTTPS is agreed, as without a certificate for the domain.
type noTLS struct{ error }

func (e noTLS) Unwrap() error { return e.error }

func untested(err error) bool {
	var e noTLS
	return errors.As(err, &e)
}

// probe does not check the certificate: the domain may not lead here yet, and the key of the relay tells enough.
func probe(ctx context.Context, address, via string) (protocol.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dialer := &net.Dialer{}
	transport := &http.Transport{DisableKeepAlives: true}
	if via != "" {
		transport.DialTLSContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			conn, err := dialer.DialContext(ctx, "tcp", via)
			if err != nil {
				return nil, err
			}
			secure := tls.Client(conn, &tls.Config{ServerName: host, InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
			if err := secure.HandshakeContext(ctx); err != nil {
				return nil, errors.Join(noTLS{err}, conn.Close())
			}
			return secure, nil
		}
	}
	return link.Probe(ctx, address, transport)
}

func (m machine) removeAll(ctx context.Context) (string, error) {
	if err := m.changeable(); err != nil {
		return "", err
	}
	config, err := server.LoadConfig(state.ModeSystem)
	if err != nil {
		return "", err
	}
	if config.Route != nil {
		if err := m.proxies.Remove(ctx, *config.Route); err != nil {
			return "", err
		}
		// A later attempt must not look for the route again.
		config.Route = nil
		if err := server.SaveConfig(state.ModeSystem, config); err != nil {
			return "", err
		}
	}
	dir, err := m.remove(ctx)
	if err != nil {
		return "", err
	}
	return dir, server.RemoveConfig(state.ModeSystem)
}
