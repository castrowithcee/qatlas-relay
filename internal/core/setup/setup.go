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

// Request is what a person decides about the server. The first setup needs only Domain, a later one keeps what is not
// given. At most one of Proxy, Install and Direct says who serves port 443.
type Request struct {
	Domain   string
	Relay    string // name of the relay; the domain where empty
	Operator string
	Proxy    proxy.Kind // the one that runs or was stopped for another way
	Install  proxy.Kind // installs this one
	Direct   bool       // the relay has port 443 to itself
	// Certificate, Key and Resolver are for proxy.Route.
	Certificate, Key, Resolver string
	// Import is the server to go on with, nil for a new one or the one there is. Replace agrees to lose the server that
	// is set up here.
	Import  *server.Backup
	Replace bool
}

// Plan is a server that is not set up yet. Nobody but this package makes one.
type Plan struct {
	Config server.Config
	// Route is empty for a server that has port 443 to itself and for a proxy that starts again.
	Route proxy.Plan
	// Stops is the proxy that gives up port 443, and Starts one that takes it again.
	Stops, Starts *proxy.Stopped
	// Import is the server that the machine goes on with, and Replaces says that it had another one. nil keeps the one
	// there is.
	Import   *server.Backup
	Replaces bool
	// Allows turns the SELinux switch on that lets the proxy reach the relay, and Revokes turns it off again.
	Allows, Revokes bool

	old   server.Config
	route proxy.Route
	entry string // address on which this machine reaches port 443
}

// Result is a server after its setup.
type Result struct {
	Address string
	Proxy   string // empty for a server that has port 443 to itself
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
	// replace stops the service and gives it the state in a folder, as service.ReplaceServer does.
	replace  func(ctx context.Context, from string) (back func(context.Context) error, err error)
	freePort func(ip string) (string, error)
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
		remove:  func(ctx context.Context) (string, error) { return service.Remove(ctx, state.RoleServer) },
		replace: service.ReplaceServer, freePort: freePort, probe: probe, timeout: 20 * time.Second}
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
	old, err := server.LoadConfig(state.ModeSystem)
	if err != nil {
		return Plan{}, err
	}
	r.takeNames()
	if r.Domain = strings.ToLower(strings.TrimSpace(r.Domain)); r.Domain == "" {
		r.Domain = old.Domain
	}
	route := proxy.Route{Domain: r.Domain, Certificate: r.Certificate, Key: r.Key, Resolver: r.Resolver}
	if err := route.Check(); err != nil {
		return Plan{}, err
	}
	p := Plan{Config: old, old: old, route: route}
	p.Config.Domain = r.Domain
	if err := r.names(old, &p.Config); err != nil {
		return Plan{}, err
	}
	if err := m.planImport(ctx, r, &p); err != nil {
		return Plan{}, err
	}
	if err := m.choose(ctx, r, &p); err != nil {
		return Plan{}, err
	}
	m.planSELinux(ctx, &p)
	return p, nil
}

// planRoute finds the proxy or plans its installation, and sets the target of the route.
func (m machine) planRoute(ctx context.Context, r Request, old server.Config, route *proxy.Route) (proxy.Plan, error) {
	p, err := m.proxies.Find(ctx, r.Proxy)
	if err == nil && old.Route != nil && p.Kind == old.Route.Kind && p.Container == old.Route.Container && r.Install != "" {
		if p.Kind == r.Install {
			return proxy.Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " serves the relay already", NextStep: "Nothing has to be installed."}
		}
		err = &proxy.NoneError{} // it makes room
	}
	if r.Install == "" {
		if err == nil {
			route.Target, err = m.listen(ctx, old, p.Listen)
		}
		if err != nil {
			return proxy.Plan{}, err
		}
		return m.proxies.Plan(ctx, p, *route, old.Route)
	}
	var none *proxy.NoneError
	if err == nil {
		return proxy.Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " runs on this machine already",
			NextStep: "Repeat the command without --install to use it."}
	}
	if !errors.As(err, &none) {
		return proxy.Plan{}, err
	}
	if route.Target, err = m.listen(ctx, old, "127.0.0.1"); err != nil {
		return proxy.Plan{}, err
	}
	return m.proxies.PlanInstallation(ctx, r.Install, *route)
}

// names puts the names of the relay and its operator into next. What is not given stays as it was.
func (r Request) names(old server.Config, next *server.Config) error {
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
			return &core.Error{Code: output.CodeUsage, Message: "the name of the " + what + " is not valid",
				NextStep: fmt.Sprintf("Use 1 to %d printable characters.", protocol.MaxName)}
		}
	}
	return nil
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
	var done proxy.Steps
	out, err := m.carryOut(ctx, p, &done)
	if err == nil {
		return out, nil
	}
	if failed := done.Back(ctx); failed != nil {
		err = &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("%v; taking the setup back failed as well: %v", err, failed),
			NextStep: "See what is left with: qrelay status"}
	}
	return Result{}, err
}

// carryOut makes the changes of a plan and adds the way back of each one to done.
func (m machine) carryOut(ctx context.Context, p Plan, done *proxy.Steps) (Result, error) {
	if p.Stops != nil {
		if err := m.proxies.Stop(ctx, *p.Stops); err != nil {
			return Result{}, err
		}
		done.Add(func(ctx context.Context) error { return m.proxies.Start(ctx, *p.Stops) })
	}
	key, err := m.start(ctx, p, done)
	if err != nil {
		return Result{}, err
	}
	if p, err = m.enter(ctx, p, done); err != nil {
		return Result{}, err
	}
	out := Result{Address: "https://" + p.Config.Domain, Proxy: p.Way(), Listen: p.Config.Listen}
	if out.Warning, err = m.checkWay(ctx, p, key); err != nil {
		return Result{}, err
	}
	for _, more := range []string{m.dropRoutes(ctx, p.old, p.Config), m.firewallHint(ctx, p)} {
		out.Warning = strings.TrimSpace(out.Warning + " " + more)
	}
	return out, nil
}

// start brings the service up with the new configuration and returns the key of the relay. A server that has port 443
// to itself tells its key only there.
func (m machine) start(ctx context.Context, p Plan, done *proxy.Steps) (protocol.PublicKey, error) {
	if m.installed(ctx) {
		done.Add(func(ctx context.Context) error {
			return errors.Join(server.SaveConfig(state.ModeSystem, p.old), m.install(ctx))
		})
	} else {
		done.Add(m.forget)
	}
	if err := m.takeState(ctx, p, done); err != nil {
		return protocol.PublicKey{}, err
	}
	if err := server.SaveConfig(state.ModeSystem, p.Config); err != nil {
		return protocol.PublicKey{}, err
	}
	if err := m.install(ctx); err != nil {
		return protocol.PublicKey{}, err
	}
	if p.Config.Direct {
		return protocol.PublicKey{}, nil
	}
	key, err := m.await(ctx, "http://"+p.Config.Listen, "")
	if err != nil {
		err = fmt.Errorf("the server does not answer on %s: %w", p.Config.Listen, err)
	} else if p.Import != nil && key != p.Import.Key {
		err = errors.New("the server does not use the key of the export")
	}
	return key, err
}

// forget removes a service that was not there before.
func (m machine) forget(ctx context.Context) error {
	_, err := m.remove(ctx)
	var missing *core.Error
	if errors.As(err, &missing) && missing.Code == output.CodeNotFound {
		err = nil
	}
	return errors.Join(err, server.RemoveConfig(state.ModeSystem))
}

// bringProxy installs the proxy of the plan and returns the plan with the route for the one that runs now.
func (m machine) bringProxy(ctx context.Context, p Plan, done *proxy.Steps) (Plan, error) {
	back, err := m.proxies.Install(ctx, *p.Route.Install)
	if err != nil {
		return Plan{}, err
	}
	done.Add(back.Back)
	running, err := m.proxies.Find(ctx, p.Route.Install.Kind)
	if err != nil {
		return Plan{}, err
	}
	if p.Route, err = m.proxies.Plan(ctx, running, p.route, p.old.Route); err != nil {
		return Plan{}, err
	}
	p.Config.Route = &p.Route.Record
	return p, server.SaveConfig(state.ModeSystem, p.Config)
}

// checkWay connects to the relay as a client does. Without a certificate it only returns a warning.
func (m machine) checkWay(ctx context.Context, p Plan, key protocol.PublicKey) (warning string, err error) {
	found, err := m.await(ctx, "https://"+p.Config.Domain, p.entry)
	if err != nil && untested(err) {
		if p.Config.Direct {
			return "The relay runs, but there is no certificate for " + p.Config.Domain +
				" yet. Make sure that the domain leads to this machine and that port 443 is open, then run the setup again to check.", nil
		}
		return "The route is in place, but the proxy has no certificate for " + p.Config.Domain +
			" yet. Make sure that the domain leads to this machine, then run the setup again to check.", nil
	}
	if err == nil && (found == key || p.Config.Direct) {
		return "", nil
	}
	if p.Config.Direct {
		return "", fmt.Errorf("the relay does not answer on port 443: %w", err)
	}
	reason := &core.Error{Code: output.CodeInvalidRequest, Message: p.Way() + " does not pass WebSocket connections on to the relay",
		NextStep: "The route was removed again. Make sure that the proxy reaches " + p.Config.Listen + ", also through a firewall, then repeat the command."}
	if err != nil {
		reason.Message += ": " + err.Error()
	}
	return "", reason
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
	if config.Direct && config.Parked != nil {
		return m.removeDirect(ctx, config)
	}
	if left := routes(config); len(left) > 0 || config.ConnectAllowed {
		for _, r := range left {
			if err := m.proxies.Remove(ctx, r); err != nil {
				return "", err
			}
		}
		if err := m.takeBack(ctx, &config); err != nil {
			return "", err
		}
		// A later attempt must not look for the routes again.
		config.Route, config.Parked = nil, nil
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

// removeDirect removes a server that took port 443 from a proxy, and gives the port back. The configuration goes last,
// so a proxy that does not start can be fixed and the removal repeated.
func (m machine) removeDirect(ctx context.Context, config server.Config) (string, error) {
	dir, err := state.Dir(state.RoleServer, state.ModeSystem)
	if err != nil {
		return "", err
	}
	if m.installed(ctx) {
		if dir, err = m.remove(ctx); err != nil {
			return "", err
		}
	}
	if err := m.proxies.Start(ctx, config.Parked.Proxy); err != nil {
		return "", &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("the server is removed, but the proxy that had port 443 before did not come back: %v", err),
			NextStep: "Fix the cause, then repeat the command. It also takes the route to the relay out of the proxy."}
	}
	if err := m.proxies.Remove(ctx, config.Parked.Route); err != nil {
		return "", err
	}
	if err := m.takeBack(ctx, &config); err != nil {
		return "", err
	}
	return dir, server.RemoveConfig(state.ModeSystem)
}
