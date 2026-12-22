package setup

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// planSELinux finds out whether the switch has to be turned on for the proxy, or off again for port 443.
func (m machine) planSELinux(ctx context.Context, p *Plan) {
	switch {
	case p.Config.Direct:
		p.Revokes = p.old.ConnectAllowed
	case p.Starts != nil:
		p.Allows = p.old.Parked.Confined && m.proxies.ConnectBlocked(ctx)
	case p.Route.Install == nil:
		p.Allows = m.proxies.Confined(p.Route.Proxy) && m.proxies.ConnectBlocked(ctx)
	}
}

// allow turns the switch on where it is still off and remembers that the relay did.
func (m machine) allow(ctx context.Context, p Plan, done *proxy.Steps) (Plan, error) {
	if !p.Allows || !m.proxies.ConnectBlocked(ctx) {
		return p, nil
	}
	if err := m.proxies.AllowConnect(ctx, true); err != nil {
		return Plan{}, err
	}
	done.Add(func(ctx context.Context) error { return m.proxies.AllowConnect(ctx, false) })
	p.Config.ConnectAllowed = true
	return p, server.SaveConfig(state.ModeSystem, p.Config)
}

// revoke turns the switch off for a server that goes to port 443.
func (m machine) revoke(ctx context.Context, p Plan, done *proxy.Steps) (Plan, error) {
	if !p.Revokes {
		return p, nil
	}
	if err := m.takeBack(ctx, &p.Config); err != nil {
		return Plan{}, err
	}
	done.Add(func(ctx context.Context) error {
		if !m.proxies.SELinux(ctx) {
			return nil
		}
		return m.proxies.AllowConnect(ctx, true)
	})
	return p, server.SaveConfig(state.ModeSystem, p.Config)
}

// takeBack turns the switch off if the relay turned it on, and forgets that in config, which the caller saves.
func (m machine) takeBack(ctx context.Context, config *server.Config) error {
	if !config.ConnectAllowed {
		return nil
	}
	// Without SELinux by now there is nothing to set.
	if m.proxies.SELinux(ctx) {
		if err := m.proxies.AllowConnect(ctx, false); err != nil {
			return err
		}
	}
	config.ConnectAllowed = false
	return nil
}
