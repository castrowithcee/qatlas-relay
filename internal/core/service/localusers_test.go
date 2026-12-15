//go:build !windows

package service

import (
	"encoding/json"
	"errors"
	"os/user"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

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
