package service

import (
	"context"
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
func DialClient(mode state.Mode) control.Dialer { return thisHost().dialClient(mode) }

func (h host) dialClient(mode state.Mode) control.Dialer {
	switch {
	case mode == state.ModeSystem && !h.hasChannel():
		return func(context.Context) (net.Conn, error) { return nil, errNoChannel }
	case mode == state.ModeSystem:
		return control.DialService(h.endpoint)
	}
	return func(ctx context.Context) (net.Conn, error) {
		e, err := control.UserEndpoint()
		if err != nil {
			return nil, err
		}
		return control.DialUser(e)(ctx)
	}
}

// DialManagedClient returns the way to the client that the person who asks manages, if there is exactly one.
func DialManagedClient(ctx context.Context) (control.Dialer, error) {
	h := thisHost()
	infos, err := h.status(ctx)
	if err != nil {
		return nil, err
	}
	mode, err := managed(infos)
	if err != nil {
		return nil, err
	}
	return h.dialClient(mode), nil
}

func managed(infos []RoleInfo) (state.Mode, error) {
	var modes []state.Mode
	var refused error
	for _, i := range infos {
		switch {
		case i.Role != state.RoleClient:
		case i.Access == Manage:
			modes = append(modes, i.Mode)
		case i.Access == Denied:
			refused = i.Err
		case i.Service == Running && i.Err == nil && refused == nil:
			refused = errNoChannel
		}
	}
	switch {
	case len(modes) == 1:
		return modes[0], nil
	case len(modes) > 1:
		return "", &core.Error{Code: output.CodeUsage, Message: "two clients run on this machine",
			NextStep: "Choose one with --mode user or --mode system."}
	case refused != nil:
		return "", refused
	}
	return "", &core.Error{Code: output.CodeUnreachable, Message: "no client runs on this machine",
		NextStep: "See the roles of this machine with: qrelay status"}
}
