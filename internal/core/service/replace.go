package service

import (
	"context"
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// ReplaceServer stops the service of the server, if there is one, and gives it the state in the folder from. Install
// starts it with that. The state there was stays aside, because it holds the key of another server. back undoes it and
// leaves the service stopped; it is nil after an error, which changes nothing but that the service stopped.
func ReplaceServer(ctx context.Context, from string) (back func(context.Context) error, err error) {
	h, err := changeable()
	if err != nil {
		return nil, err
	}
	return h.replaceServer(ctx, from)
}

func (h host) replaceServer(ctx context.Context, from string) (back func(context.Context) error, err error) {
	dir, err := state.Dir(state.RoleServer, state.ModeSystem)
	if err != nil {
		return nil, err
	}
	// An update at the same time would start the service again.
	err = h.exclusively(ctx, state.ModeSystem, h.manager().program(), func() error {
		if err := h.stopServer(ctx); err != nil {
			return err
		}
		aside, err := state.SetAside(dir)
		if err != nil {
			return err
		}
		if err := state.Copy(from, dir); err != nil {
			return errors.Join(err, state.PutBack(dir, aside))
		}
		back = func(ctx context.Context) error {
			if err := h.stopServer(ctx); err != nil {
				return err
			}
			return state.PutBack(dir, aside)
		}
		return nil
	})
	return back, err
}

// stopServer stops the service and the socket that would start it again with the next connection.
func (h host) stopServer(ctx context.Context) error {
	if h.manager().condition(ctx, state.RoleServer) == NotInstalled {
		return nil
	}
	name := Name(state.RoleServer)
	socket := strings.TrimSuffix(h.under(sysservice.ServicePaths(program, name).Unit), ".service") + ".socket"
	units := []string{"stop", name}
	if there, err := exists(socket); err != nil {
		return err
	} else if there {
		units = []string{"stop", name + ".socket", name}
	}
	_, err := h.run(ctx, "systemctl", units...)
	return err
}
