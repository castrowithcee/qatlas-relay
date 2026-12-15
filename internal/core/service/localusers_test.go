//go:build !windows

package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

// The second channel lets nobody manage the client, whatever groups they are in.
func TestUsersOnlyConnect(t *testing.T) {
	f := newFakeHost(t)
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	group, err := user.LookupGroupId(me.Gid)
	if err != nil {
		t.Skip("the group of this process has no name")
	}
	dir, err := os.MkdirTemp("", "qrelay") // short, for the path of the socket
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	e := localipc.ServiceEndpoint{Dir: filepath.Join(dir, "run"), SocketBase: "connect", ServiceUser: me.Username, Group: group.Name}
	f.users, f.groups = func() localipc.ServiceEndpoint { return e }, user.LookupGroup
	if _, err := f.listenUsers(); err == nil {
		t.Fatal("a channel without its folder")
	}
	_, err = control.DialUsers(e)(t.Context())
	wantCode(t, err, output.CodeUnreachable)

	if err := os.Mkdir(e.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	l, err := f.listenUsers()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- control.Serve(ctx, l, usersHandlers(&membership{})) }()
	dial := control.DialUsers(e)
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

func TestLocalUsersNeedTheGroup(t *testing.T) {
	f := newFakeHost(t)
	bob := &user.User{Uid: "1001", Username: "bob"}
	f.lookup = func(name string) (*user.User, error) {
		if name == "bob" {
			return bob, nil
		}
		return nil, user.UnknownUserError(name)
	}
	f.lookupID = func(id string) (*user.User, error) {
		if id == "1001" {
			return bob, nil
		}
		return nil, errors.New("unknown")
	}
	group, member := false, []string{"1001"}
	f.groups = func(name string) (*user.Group, error) {
		if !group {
			return nil, user.UnknownGroupError(name)
		}
		return &user.Group{Gid: "990", Name: name}, nil
	}
	f.memberOf = func(*user.User) ([]string, error) { return member, nil }

	const join = "sudo usermod -aG qrelay-users bob"
	if got := f.describe(client.LocalUser{ID: "1001"}); got.Name != "bob" || !strings.Contains(got.Join, "service install client --mode system && "+join) {
		t.Fatalf("got %+v", got)
	}
	group = true
	if got := f.describe(client.LocalUser{ID: "1001"}); got.Join != join {
		t.Fatalf("got %+v", got)
	}
	member = append(member, "990")
	if got := f.describe(client.LocalUser{ID: "1001"}); got.Join != "" {
		t.Fatalf("got %+v", got)
	}
	if got := f.describe(client.LocalUser{ID: "1002", Name: "1002"}); got.Name != "1002" || got.Join != "" {
		t.Fatalf("got %+v", got)
	}
	for text, want := range map[string]bool{"bob": true, "1001": true, "eve": false} {
		if u, err := f.findUser(text); (err == nil) != want || want && u != bob {
			t.Errorf("%s: got %v, err %v", text, u, err)
		}
	}

	handlers := control.Handlers{}
	refuseLocalUsers(handlers)
	_, err := handlers[control.OpAssign](t.Context(), json.RawMessage("{}"))
	wantCode(t, err, output.CodeInvalidRequest)
}
