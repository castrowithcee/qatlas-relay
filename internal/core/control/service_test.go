package control

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestManagersOfEachSystem(t *testing.T) {
	for _, c := range []struct {
		goos                                string
		dir, socket, account, group, joined string
		users                               localipc.ServiceEndpoint
		joinUsers                           string
	}{
		{"linux", "/run/qrelay", "control", "qrelay", "qrelay", `sudo usermod -aG qrelay "$USER"`,
			localipc.ServiceEndpoint{Dir: "/run/qrelay-users", SocketBase: "connect"}, "sudo usermod -aG qrelay-users ada"},
		{"darwin", "/var/db/qrelay-admins", "control", "_qrelay", "qrelay-admins", `sudo dseditgroup -o edit -a "$USER" -t user qrelay-admins`,
			localipc.ServiceEndpoint{Dir: "/var/db/qrelay-users", SocketBase: "connect"}, "sudo dseditgroup -o edit -a ada -t user qrelay-users"},
		{"windows", "", "qrelay-control", `NT SERVICE\qrelay`, "qrelay-admins", "net localgroup qrelay-admins ",
			localipc.ServiceEndpoint{SocketBase: "qrelay-connect"}, `net localgroup qrelay-users "ada" /add`},
	} {
		group, join := access(c.goos, state.RoleClient)
		if group != c.group || !strings.HasPrefix(join, c.joined) {
			t.Errorf("%s: group %q, joined with %q", c.goos, group, join)
		}
		want := localipc.ServiceEndpoint{Dir: c.dir, SocketBase: c.socket, ServiceUser: c.account, Group: c.group, ErrorName: "client service"}
		if got := endpoint(c.goos, state.RoleClient, group, "control"); got != want {
			t.Errorf("%s: got %+v, want %+v", c.goos, got, want)
		}
		c.users.ServiceUser, c.users.Group, c.users.ErrorName = c.account, UsersGroup, "client service"
		if got := endpoint(c.goos, state.RoleClient, UsersGroup, "connect"); got != c.users {
			t.Errorf("%s: got %+v, want %+v", c.goos, got, c.users)
		}
		if got := JoinUsersCommand(c.goos, "ada"); got != c.joinUsers {
			t.Errorf("%s: %q", c.goos, got)
		}
	}
}

// A service refuses a caller without reading the request, and may close the connection before it arrives.
func TestRefusedCallerLearnsWhy(t *testing.T) {
	ours, theirs := net.Pipe()
	go func() {
		_ = write(theirs, answer{Error: &core.Error{Code: output.CodePermission, Message: "no"}})
		_ = theirs.Close()
	}()
	dial := func(context.Context) (net.Conn, error) { return deafConn{ours}, nil }
	err := Call(t.Context(), dial, OpStatus, nil, new(Status))
	var e *core.Error
	if !errors.As(err, &e) || e.Code != output.CodePermission {
		t.Fatalf("got %v", err)
	}
}

// deafConn is a connection whose other end takes nothing.
type deafConn struct{ net.Conn }

func (deafConn) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
