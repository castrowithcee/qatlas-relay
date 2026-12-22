package service

import (
	"context"
	"encoding/json"
	"os/user"
	"slices"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// errNoPorts refuses ports of the service under Windows, whose account may not see who connects to them.
var errNoPorts = &core.Error{Code: output.CodeInvalidRequest,
	Message:  "under Windows a client that runs as a service of the system opens no ports, because it cannot tell which user connects",
	NextStep: "Use the client for the signed-in user: qrelay service install client --mode user"}

var errOwnPort = &core.Error{Code: output.CodePermission, Message: "this client works for the signed-in user alone",
	NextStep: "Use a client of your own."}

// PortsUnavailable is why the client of mode opens no ports on this machine, or nil.
func PortsUnavailable(mode state.Mode) error {
	if e := thisHost().noPorts(mode); e != nil {
		return e
	}
	return nil
}

func (h host) noPorts(mode state.Mode) *core.Error {
	if mode == state.ModeSystem && h.goos == "windows" {
		return errNoPorts
	}
	return nil
}

// portHost returns what opens the ports of the client of m.
func (h host) portHost(store *state.Store, mode state.Mode, m *membership) (*ports.Host, error) {
	p := &ports.Host{Store: store, Client: m.current}
	if mode == state.ModeSystem {
		p.Unavailable = h.noPorts(mode)
		p.Enter = func(opener, user string) (string, error) {
			if opener == user && h.manages(user) {
				return "", nil
			}
			return user, nil // needs an assigned right
		}
		return p, nil
	}
	me, err := user.Current()
	if err != nil {
		return nil, err
	}
	p.Enter = func(_, user string) (string, error) {
		if user != me.Uid {
			return "", errOwnPort
		}
		return "", nil
	}
	return p, nil
}

// manages reports whether the user with the ID manages the client service at the moment. Whatever is in doubt does not.
func (h host) manages(id string) bool {
	if id == "0" {
		return true
	}
	u, err := h.lookupID(id)
	if err != nil {
		return false
	}
	group, err := h.groups(h.endpoint(state.RoleClient).Group)
	if err != nil {
		return false
	}
	ids, err := h.memberOf(u)
	return err == nil && slices.Contains(ids, group.Gid)
}

// handlePorts adds the requests about ports to handlers. Who reaches them manages the client, if manages says so.
func (h host) handlePorts(handlers control.Handlers, p *ports.Host, manages bool) {
	caller := func(ctx context.Context) (ports.Caller, error) {
		id, err := control.Caller(ctx)
		return ports.Caller{User: id, Manages: manages}, err
	}
	handlers[control.OpPorts] = func(ctx context.Context, _ json.RawMessage) (any, error) {
		c, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		list, err := p.List(ctx, c)
		for i := range list {
			h.nameUsers(&list[i])
		}
		return list, err
	}
	handlers[control.OpOpenPort] = taking(func(ctx context.Context, r control.PortRequest) (ports.Port, error) {
		c, err := caller(ctx)
		if err != nil {
			return ports.Port{}, err
		}
		opened, err := p.Open(ctx, c, r.Port, r.Destination)
		h.nameUsers(&opened)
		return opened, err
	})
	handlers[control.OpCheckPort] = taking(func(ctx context.Context, number int) (core.Check, error) {
		c, err := caller(ctx)
		if err != nil {
			return core.Check{}, err
		}
		return p.Check(ctx, c, number)
	})
	handlers[control.OpClosePort] = taking(func(ctx context.Context, number int) (any, error) {
		c, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		return nil, p.Close(ctx, c, number)
	})
}

// nameUsers completes the names of the users in p. One who is gone keeps the ID.
func (h host) nameUsers(p *ports.Port) {
	name := func(id string) string {
		if u, err := h.lookupID(id); err == nil {
			return u.Username
		}
		return id
	}
	p.UserName = name(p.User)
	if p.Last != nil && p.Last.User != "" {
		last := *p.Last
		last.UserName = name(last.User)
		p.Last = &last
	}
}
