package control

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os/user"
	"runtime"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// Group is the group whose members manage the client that runs as a system service under Linux, as root does. It is
	// the group of the service itself.
	Group = "qrelay"
	// JoinCommand makes the person who runs it a member.
	JoinCommand = `sudo usermod -aG ` + Group + ` "$USER"`

	// AdminsGroup is the same under macOS and Windows. Under macOS the group of a service has no members, and under
	// Windows a group cannot have the name of the machine, which could be the shorter one.
	AdminsGroup = "qrelay-admins"

	// UsersGroup is the group whose members reach the channel for connections of that client, without managing it. The
	// group alone opens nothing: a manager assigns each right to each user.
	UsersGroup = "qrelay-users"

	// ServerGroup and ServerJoinCommand are the same as Group and JoinCommand for the server.
	ServerGroup       = "qrelay-server"
	ServerJoinCommand = `sudo usermod -aG ` + ServerGroup + ` "$USER"`
)

const (
	darwin  = "darwin"
	windows = "windows"
)

// Access returns the group whose members manage the service of a role, and the command that adds the person who asks.
func Access(role state.Role) (group, command string) { return access(runtime.GOOS, role) }

func access(goos string, role state.Role) (group, command string) {
	switch {
	case role == state.RoleServer:
		return ServerGroup, ServerJoinCommand
	case goos == darwin || goos == windows:
		group = AdminsGroup
	default:
		group = Group
	}
	return group, joinCommand(goos, group, self(goos))
}

// self is how a command names the person who runs it.
func self(goos string) string {
	if goos != windows {
		return `"$USER"`
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return "%USERNAME%"
}

func joinCommand(goos, group, name string) string {
	switch goos {
	case darwin:
		return "sudo dseditgroup -o edit -a " + name + " -t user " + group
	case windows:
		return "net localgroup " + group + ` "` + name + `" /add`
	}
	return "sudo usermod -aG " + group + " " + name
}

// JoinUsersCommand lets the user with the name reach the channel of UsersEndpoint on a machine with the system goos.
func JoinUsersCommand(goos, name string) string { return joinCommand(goos, UsersGroup, name) }

// ServiceEndpoint is the channel of a role that runs as a system service. Where it has a folder, the unit or the setup
// of the service creates it.
func ServiceEndpoint(role state.Role) localipc.ServiceEndpoint {
	group, _ := Access(role)
	return endpoint(runtime.GOOS, role, group, "control")
}

// UsersEndpoint is the second channel of the client that runs as a system service. It answers only
// OpConnect and the requests about the ports of the caller.
func UsersEndpoint() localipc.ServiceEndpoint {
	return endpoint(runtime.GOOS, state.RoleClient, UsersGroup, "connect")
}

func endpoint(goos string, role state.Role, group, name string) localipc.ServiceEndpoint {
	service := state.ServiceName(role)
	e := localipc.ServiceEndpoint{Dir: "/run/" + group, SocketBase: name, ServiceUser: service, Group: group, ErrorName: string(role) + " service"}
	switch goos {
	case darwin:
		// /var/run is empty after every start of the machine, and the service could not create a folder there.
		e.Dir, e.ServiceUser = "/var/db/"+group, "_"+service
	case windows:
		e.Dir, e.SocketBase, e.ServiceUser = "", service+"-"+name, `NT SERVICE\`+service
	}
	return e
}

// Listen opens the channel e of a service. Under macOS someone who joined the group since they signed in gets as far as
// the service, which refuses them; they learn why.
func Listen(e localipc.ServiceEndpoint) (net.Listener, error) {
	return e.ListenWith(localipc.ListenOptions{Refused: func(conn net.Conn, _ error) {
		_ = write(conn, answer{Error: &core.Error{Code: output.CodePermission,
			Message:  "your user was not in the group " + e.Group + " yet when you signed in",
			NextStep: "Sign in again."}})
	}})
}

// joinStep says how the person who asks joins a group with command.
func joinStep(goos, command string) string {
	if goos == windows {
		return `Join the group in a terminal opened with "Run as administrator": ` + command + " and sign in again."
	}
	return "Join the group with: " + command + " and sign in again."
}

// admins are the people who manage every service of the system.
func admins(goos string) string {
	if goos == windows {
		return "administrators"
	}
	return "root"
}

// DialUsers connects to e, and says in plain words what a user needs for that.
func DialUsers(e localipc.ServiceEndpoint) Dialer {
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := e.Dial(ctx)
		switch {
		case err == nil:
			return conn, nil
		case errors.Is(err, fs.ErrPermission):
			return nil, &core.Error{Code: output.CodePermission,
				Message: "your user may not connect through the client service: that needs the group " + e.Group + " and an assigned right",
				NextStep: "Ask whoever manages the client to assign the right to you. " +
					joinStep(runtime.GOOS, JoinUsersCommand(runtime.GOOS, self(runtime.GOOS)))}
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
			return nil, &core.Error{Code: output.CodeUnreachable, Message: "the client service takes connections only from those who manage it",
				NextStep: "Let an administrator renew it with: qrelay service install client --mode system"}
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
				Message:  "only " + admins(runtime.GOOS) + " and the members of the group " + e.Group + " manage the " + string(role) + " service",
				NextStep: joinStep(runtime.GOOS, join)}
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
			return nil, &core.Error{Code: output.CodeUnreachable, Message: "the " + string(role) + " service does not run",
				NextStep: "See its state with: qrelay status"}
		}
		return nil, err
	}
}
