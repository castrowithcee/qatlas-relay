package service

import (
	"errors"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func TestAccessRequestsOverTheChannel(t *testing.T) {
	relay := testRelay(t)
	ctx, dial := t.Context(), DialClient(state.ModeUser)
	runRole(t, state.RoleClient)
	want := func(err error, code output.Code) {
		t.Helper()
		if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != code {
			t.Errorf("want %s, got %v", code, err)
		}
	}
	empty := func() {
		t.Helper()
		if list, err := control.AccessRequests(ctx, dial); err != nil || list == nil || len(list) != 0 {
			t.Errorf("got %v, err %v", list, err)
		}
	}
	empty()
	want(control.DeclineAccess(ctx, dial, "00000000"), output.CodeInvalidRequest)

	if _, err := Join(ctx, state.ModeUser, invite(t, relay, "Ada")); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, 20*time.Second, "the client to connect", func() bool {
		var s control.Status
		return control.Call(ctx, dial, control.OpStatus, nil, &s) == nil && s.Connection.Person == "Ada"
	})
	empty()
	_, err := control.Ask(ctx, dial, client.AskRequest{Person: "Nobody", Service: "ssh"})
	want(err, output.CodeNotFound)
	_, err = control.ConfirmAccess(ctx, dial, client.ConfirmRequest{ID: "00000000", Service: "ssh"})
	want(err, output.CodeNotFound)
	want(control.WithdrawAccess(ctx, dial, "00000000"), output.CodeNotFound)
}
