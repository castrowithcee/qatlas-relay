package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func wantCode(t *testing.T, err error, code output.Code) {
	t.Helper()
	var e *core.Error
	if !errors.As(err, &e) || e.Code != code || e.NextStep == "" {
		t.Fatalf("want the code %s with a next step, got %v", code, err)
	}
}

// ownChannelHost is this machine with the user of the test in the place of the account of the service. The channels belong
// to a group that the user is in.
func ownChannelHost(t *testing.T) (host, *user.User) {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	id := me.Gid
	if runtime.GOOS == "windows" {
		id = "S-1-5-32-545" // the users of the machine
	}
	group, err := user.LookupGroupId(id)
	if err != nil {
		t.Skip("the group of this process has no name")
	}
	dir, err := os.MkdirTemp("", "qrelay") // short, for the path of the socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	channel := func(name string) localipc.ServiceEndpoint {
		e := localipc.ServiceEndpoint{Dir: filepath.Join(dir, name), SocketBase: name, ServiceUser: me.Username, Group: group.Name}
		if runtime.GOOS == "windows" {
			e.SocketBase = filepath.Base(dir) + "-" + name // the names of all pipes of the machine are in one place
		}
		return e
	}
	return host{goos: runtime.GOOS, groups: user.LookupGroup,
		endpoint: func(state.Role) localipc.ServiceEndpoint { return channel("control") },
		users:    func() localipc.ServiceEndpoint { return channel("connect") }}, me
}

// openFolder does what the setup of a service does for its channel.
func openFolder(t *testing.T, e localipc.ServiceEndpoint) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	group, err := user.LookupGroup(e.Group)
	if err != nil {
		t.Fatal(err)
	}
	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		t.Fatal(err)
	}
	// Under macOS a new folder gets the group of the one above.
	if err := os.Mkdir(e.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(e.Dir, -1, gid); err != nil {
		t.Fatal(err)
	}
}

func TestServiceChannel(t *testing.T) {
	h, me := ownChannelHost(t)
	dial := h.dial(state.RoleClient, state.ModeSystem)
	wantCode(t, control.Call(t.Context(), dial, control.OpStatus, nil, new(control.Status)), output.CodeUnreachable)

	openFolder(t, h.endpoint(state.RoleClient))
	l, err := h.listen(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := make(chan error, 1)
	go func() {
		served <- control.Serve(ctx, l, control.Handlers{control.OpStatus: func(ctx context.Context, _ json.RawMessage) (any, error) {
			id, err := control.Caller(ctx)
			return id, err
		}})
	}()
	for range 2 {
		var id string
		if err := control.Call(ctx, dial, control.OpStatus, nil, &id); err != nil || id != me.Uid {
			t.Fatalf("the service sees the user %q instead of %q, err %v", id, me.Uid, err)
		}
	}
	cancel()
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	wantCode(t, control.Call(t.Context(), dial, control.OpStatus, nil, new(string)), output.CodeUnreachable)
}

// A folder that is closed to the caller stands for a group that the caller is not in.
func TestServiceChannelRefusesOthers(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the system lets this user open every channel")
	}
	h, _ := ownChannelHost(t)
	for _, c := range []struct {
		e    localipc.ServiceEndpoint
		dial control.Dialer
	}{{h.endpoint(state.RoleClient), h.dial(state.RoleClient, state.ModeSystem)}, {h.users(), control.DialUsers(h.users())}} {
		openFolder(t, c.e)
		if err := os.Chmod(c.e.Dir, 0); err != nil {
			t.Fatal(err)
		}
		_, err := c.dial(t.Context())
		if wantCode(t, err, output.CodePermission); !strings.Contains(err.Error(), c.e.Group) {
			t.Fatalf("the refusal does not name the group: %v", err)
		}
	}
}

// The second channel lets nobody manage the client, whatever groups they are in.
func TestUsersOnlyConnect(t *testing.T) {
	h, _ := ownChannelHost(t)
	dial := control.DialUsers(h.users())
	_, err := dial(t.Context())
	wantCode(t, err, output.CodeUnreachable)
	openFolder(t, h.users())
	l, err := h.listenUsers()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- control.Serve(ctx, l, usersHandlers(&membership{})) }()
	for _, op := range []control.Operation{control.OpStatus, control.OpRights, control.OpAddShare, control.OpAssign} {
		wantCode(t, control.Call(ctx, dial, op, nil, new(any)), output.CodeInvalidRequest)
	}
	err = control.Connect(ctx, dial, client.Destination{Service: "ssh"}, strings.NewReader(""), io.Discard, func() error { return nil })
	if wantCode(t, err, output.CodeInvalidRequest); err.Error() != errNoRelay.Message {
		t.Fatal(err)
	}
	cancel()
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}
