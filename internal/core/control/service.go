package control

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

const (
	// Group is the group whose members manage the client that runs as a system service, as root does. It is the
	// group of the service itself.
	Group = "qrelay"
	// JoinCommand makes the person who runs it a member.
	JoinCommand = `sudo usermod -aG ` + Group + ` "$USER"`
)

// ServiceEndpoint is the channel of the client that runs as a system service. The unit of the service creates the
// folder.
func ServiceEndpoint() localipc.ServiceEndpoint {
	return localipc.ServiceEndpoint{Dir: "/run/qrelay", SocketBase: "control", ServiceUser: "qrelay", Group: Group,
		ErrorName: "client service"}
}

// DialService connects to e and says in plain words who may manage the service and when it does not run.
func DialService(e localipc.ServiceEndpoint) Dialer {
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := e.Dial(ctx)
		switch {
		case err == nil:
			return conn, nil
		// The folder of the socket is closed to everyone else, so the system refuses before the service can.
		case errors.Is(err, fs.ErrPermission):
			return nil, &core.Error{Code: output.CodePermission,
				Message:  "only root and the members of the group " + e.Group + " manage the client service",
				NextStep: "Join the group with: " + JoinCommand + " and sign in again."}
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
			return nil, &core.Error{Code: output.CodeUnreachable, Message: "the client service does not run",
				NextStep: "See its state with: qrelay status"}
		}
		return nil, err
	}
}
