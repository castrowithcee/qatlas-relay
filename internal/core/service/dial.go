package service

import (
	"context"
	"errors"
	"net"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// errNoChannel refuses to manage a client service on a system where it has no local channel.
var errNoChannel = &core.Error{Code: output.CodeInvalidRequest,
	Message:  "a client that runs as a service of the system can be managed only under Linux so far",
	NextStep: "Run the client for the signed-in user to manage it."}

// DialClient returns the way to the running client of mode.
func DialClient(mode state.Mode) control.Dialer { return thisHost().dial(state.RoleClient, mode) }

// DialServer returns the way to the running server of mode.
func DialServer(mode state.Mode) control.Dialer { return thisHost().dial(state.RoleServer, mode) }

func (h host) dial(role state.Role, mode state.Mode) control.Dialer {
	switch {
	case mode == state.ModeSystem && !h.hasChannel():
		return func(context.Context) (net.Conn, error) { return nil, errNoChannel }
	case mode == state.ModeSystem:
		return control.DialService(role, h.endpoint(role))
	}
	return func(ctx context.Context) (net.Conn, error) {
		e, err := control.UserEndpoint(role)
		if err != nil {
			return nil, err
		}
		return control.DialUser(role, e)(ctx)
	}
}

// DialManagedClient returns the way to the client that the person who asks manages, if there is exactly one.
func DialManagedClient(ctx context.Context) (control.Dialer, error) {
	return dialManaged(ctx, state.RoleClient)
}

// DialManagedServer does the same for the server.
func DialManagedServer(ctx context.Context) (control.Dialer, error) {
	return dialManaged(ctx, state.RoleServer)
}

// DialConnecting returns the way to the client through which the person who asks connects to services: the one they
// manage, or else the one that runs as a service of the system.
func DialConnecting(ctx context.Context) (control.Dialer, error) {
	dial, err := DialManagedClient(ctx)
	if denied(err) {
		return DialConnectingClient(state.ModeSystem), nil
	}
	return dial, err
}

// DialConnectingClient does the same for the client of mode.
func DialConnectingClient(mode state.Mode) control.Dialer {
	h := thisHost()
	dial := h.dial(state.RoleClient, mode)
	if mode != state.ModeSystem || !h.hasChannel() {
		return dial
	}
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := dial(ctx)
		if denied(err) {
			return control.DialUsers(h.users())(ctx)
		}
		return conn, err
	}
}

func denied(err error) bool {
	e, ok := errors.AsType[*core.Error](err)
	return ok && e.Code == output.CodePermission
}

func dialManaged(ctx context.Context, role state.Role) (control.Dialer, error) {
	h := thisHost()
	infos, err := h.status(ctx)
	if err != nil {
		return nil, err
	}
	mode, err := managed(infos, role)
	if err != nil {
		return nil, err
	}
	return h.dial(role, mode), nil
}

func managed(infos []RoleInfo, role state.Role) (state.Mode, error) {
	var modes []state.Mode
	var refused error
	for _, i := range infos {
		switch {
		case i.Role != role:
		case i.Access == Manage:
			modes = append(modes, i.Mode)
		case i.Access == Denied:
			refused = i.Err
		case i.Mode == state.ModeSystem && i.Service == Running && i.Err == nil && refused == nil:
			refused = errNoChannel
		}
	}
	switch {
	case len(modes) == 1:
		return modes[0], nil
	case len(modes) > 1:
		return "", &core.Error{Code: output.CodeUsage, Message: "two " + string(role) + "s run on this machine",
			NextStep: "Choose one with --mode user or --mode system."}
	case refused != nil:
		return "", refused
	}
	return "", &core.Error{Code: output.CodeUnreachable, Message: "no " + string(role) + " runs on this machine",
		NextStep: "See the roles of this machine with: qrelay status"}
}
