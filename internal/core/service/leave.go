package service

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Left is this machine after it left its relay. Its key and everything else it kept for the relay are gone.
type Left struct {
	Mode state.Mode
	// Stays says that a client without a relay still runs, because this process did not start it and may not end it.
	Stays bool
	// DisableLinger is the command that ends lingering, where the removed client of the user leaves it on.
	DisableLinger string
	// Problem is why the client could not be removed from this machine, though it left.
	Problem error
}

// Leave takes this machine out of its relay, or with person all machines of its person. Then it removes the client from
// this machine.
func Leave(ctx context.Context, mode state.Mode, person bool) (Left, error) {
	return thisHost().leave(ctx, mode, person)
}

func (h host) leave(ctx context.Context, mode state.Mode, person bool) (Left, error) {
	if err := control.Leave(ctx, h.dial(state.RoleClient, mode), person); err != nil {
		return Left{}, err
	}
	done := Left{Mode: mode}
	remove := h.removeForUser
	if mode == state.ModeSystem {
		done.Stays = !h.admin()
		remove = func(ctx context.Context) (string, error) { return h.remove(ctx, state.RoleClient) }
	} else {
		_, s := h.userClient(ctx, "")
		done.Stays = !s.Installed
	}
	if done.Stays {
		return done, nil
	}
	dir, err := remove(context.WithoutCancel(ctx))
	if err == nil {
		err = state.Erase(dir)
	}
	done.Problem = err
	if err == nil && mode == state.ModeUser {
		if m, err := h.user(); err == nil {
			done.DisableLinger = disableLinger(context.WithoutCancel(ctx), m)
		}
	}
	return done, nil
}

// leave takes the machine out of the relay and clears the state. The client then runs on without a relay.
func (m *membership) leave(ctx context.Context, r control.LeaveRequest) (any, error) {
	m.joining.Lock()
	defer m.joining.Unlock()
	c := m.current()
	if c == nil {
		return nil, errNoRelay
	}
	if err := c.Leave(ctx, r.Person); err != nil {
		return nil, err
	}
	m.stop()
	ctx = context.WithoutCancel(ctx)
	return nil, errors.Join(client.Forget(ctx, m.store), m.ports.Sync(ctx), m.start())
}
