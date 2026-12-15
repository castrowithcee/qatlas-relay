package service

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// connected waits until the client of the signed-in user has the connection to its relay.
func connected(t *testing.T) client.Status {
	t.Helper()
	var s control.Status
	testwait.Until(t, 20*time.Second, "the client to connect", func() bool {
		err := control.Call(t.Context(), DialClient(state.ModeUser), control.OpStatus, nil, &s)
		return err == nil && s.Connection.Phase == client.Connected
	})
	return s.Connection
}

func noMembers(t *testing.T, relay control.Dialer) {
	t.Helper()
	if list, err := control.Members(t.Context(), relay); err != nil || len(list) != 0 {
		t.Fatalf("got %+v, err %v", list, err)
	}
}

func TestLeaveRemovesTheClient(t *testing.T) {
	h, f := userClientHost(t)
	relay := testRelayHere(t)
	if _, err := h.join(t.Context(), state.ModeUser, invite(t, relay, "Ada")); err != nil {
		t.Fatal(err)
	}
	connected(t)
	dir, err := state.Dir(state.RoleClient, state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	left, err := h.leave(t.Context(), state.ModeUser, false)
	if err != nil || left != (Left{Mode: state.ModeUser}) {
		t.Fatalf("got %+v, err %v", left, err)
	}
	if f.installed || f.stop != nil {
		t.Fatal("the client still runs")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the state stays, err %v", err)
	}
	noMembers(t, relay)
}

func TestLeaveTellsWhatStays(t *testing.T) {
	h, f := userClientHost(t)
	relay := testRelayHere(t)
	if _, err := h.join(t.Context(), state.ModeUser, invite(t, relay, "Ada")); err != nil {
		t.Fatal(err)
	}
	connected(t)
	f.stuck = errors.New("no service manager")
	left, err := h.leave(t.Context(), state.ModeUser, true)
	if err != nil || !errors.Is(left.Problem, f.stuck) {
		t.Fatalf("got %+v, err %v", left, err)
	}
	noMembers(t, relay)
}

// A client that somebody started by hand goes on without a relay and with another key.
func TestLeaveWithAClientStartedByHand(t *testing.T) {
	h, _ := userClientHost(t)
	relay := testRelayHere(t)
	runRole(t, state.RoleClient)
	if _, err := h.leave(t.Context(), state.ModeUser, false); codeOf(err) != output.CodeInvalidRequest {
		t.Fatalf("without a relay: %v", err)
	}
	request := invite(t, relay, "Ada")
	if _, err := h.join(t.Context(), state.ModeUser, request); err != nil {
		t.Fatal(err)
	}
	old := connected(t)
	left, err := h.leave(t.Context(), state.ModeUser, false)
	if err != nil || !left.Stays || left.Problem != nil {
		t.Fatalf("got %+v, err %v", left, err)
	}
	noMembers(t, relay)
	var s control.Status
	if err := control.Call(t.Context(), DialClient(state.ModeUser), control.OpStatus, nil, &s); err != nil || s.Connection.Phase != client.Unset {
		t.Fatalf("got %+v, err %v", s, err)
	}
	if _, err := h.join(t.Context(), state.ModeUser, invite(t, relay, "Ada")); err != nil {
		t.Fatal(err)
	}
	if again := connected(t); again.Code == old.Code {
		t.Fatal("the old key is still in use")
	}

	// The operator removes the machine, then leaving clears what is left.
	if _, err := control.Remove(t.Context(), relay, server.Removal{Person: "Ada"}); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, 20*time.Second, "the client to notice", func() bool {
		err := control.Call(t.Context(), DialClient(state.ModeUser), control.OpStatus, nil, &s)
		return err == nil && s.Connection.Phase == client.Removed
	})
	if left, err := h.leave(t.Context(), state.ModeUser, false); err != nil || !left.Stays {
		t.Fatalf("got %+v, err %v", left, err)
	}
}
