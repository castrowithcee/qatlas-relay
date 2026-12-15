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
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// Group is the group whose members manage the client that runs as a system service, as root does. It is the
	// group of the service itself.
	Group = "qrelay"
	// JoinCommand makes the person who runs it a member.
	JoinCommand = `sudo usermod -aG ` + Group + ` "$USER"`

	// UsersGroup is the group whose members reach the channel for connections of that client, without managing it. The
	// group alone opens nothing: a manager assigns each right to each user.
	UsersGroup = "qrelay-users"

	// ServerGroup and ServerJoinCommand are the same for the server.
	ServerGroup       = "qrelay-server"
	ServerJoinCommand = `sudo usermod -aG ` + ServerGroup + ` "$USER"`
)

// Access returns the group whose members manage the service of a role, and the command that joins it.
func Access(role state.Role) (group, command string) {
	if role == state.RoleServer {
		return ServerGroup, ServerJoinCommand
	}
	return Group, JoinCommand
}

// ServiceEndpoint is the channel of a role that runs as a system service. The unit of the service creates the folder.
func ServiceEndpoint(role state.Role) localipc.ServiceEndpoint {
	group, _ := Access(role)
	return localipc.ServiceEndpoint{Dir: "/run/" + state.ServiceName(role), SocketBase: "control",
		ServiceUser: state.ServiceName(role), Group: group, ErrorName: string(role) + " service"}
}

// UsersEndpoint is the second channel of the client that runs as a system service. It answers OpConnect alone.
func UsersEndpoint() localipc.ServiceEndpoint {
	return localipc.ServiceEndpoint{Dir: "/run/" + UsersGroup, SocketBase: "connect",
		ServiceUser: state.ServiceName(state.RoleClient), Group: UsersGroup, ErrorName: "client service"}
}

// JoinUsersCommand lets the user with the name reach the channel of UsersEndpoint.
func JoinUsersCommand(name string) string { return "sudo usermod -aG " + UsersGroup + " " + name }

// DialUsers connects to e, and says in plain words what a user needs for that.
func DialUsers(e localipc.ServiceEndpoint) Dialer {
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := e.Dial(ctx)
		switch {
		case err == nil:
			return conn, nil
		case errors.Is(err, fs.ErrPermission):
			return nil, &core.Error{Code: output.CodePermission,
				Message:  "your user may not connect through the client service: that needs the group " + e.Group + " and an assigned right",
				NextStep: "Ask whoever manages the client to assign the right to you. Join the group with: " + JoinUsersCommand(`"$USER"`) + " and sign in again."}
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
			return nil, &core.Error{Code: output.CodeUnreachable, Message: "the client service takes connections only from those who manage it",
				NextStep: "Let an administrator renew it with: sudo qrelay service install client --mode system"}
		}
		return nil, err
	}
}

// DialService connects to e and says in plain words who may manage the service and when it does not run.
func DialService(role state.Role, e localipc.ServiceEndpoint) Dialer {
	_, join := Access(role)
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := e.Dial(ctx)
		switch {
		case err == nil:
			return conn, nil
		// The folder of the socket is closed to everyone else, so the system refuses before the service can.
		case errors.Is(err, fs.ErrPermission):
			return nil, &core.Error{Code: output.CodePermission,
				Message:  "only root and the members of the group " + e.Group + " manage the " + string(role) + " service",
				NextStep: "Join the group with: " + join + " and sign in again."}
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
			return nil, &core.Error{Code: output.CodeUnreachable, Message: "the " + string(role) + " service does not run",
				NextStep: "See its state with: qrelay status"}
		}
		return nil, err
	}
}
