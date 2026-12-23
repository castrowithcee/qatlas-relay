package service

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// userHome gives the test a home of its own, with a path that is short enough for a socket.
func userHome(t *testing.T) {
	t.Helper()
	home, err := os.MkdirTemp("", "qrelay")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, home)
	}
}

// runRole runs a role for the signed-in user until the returned function is called.
func runRole(t *testing.T, role state.Role) (stop func()) {
	t.Helper()
	return runRoleIn(context.Background(), t, role)
}

func runRoleIn(ctx context.Context, t *testing.T, role state.Role) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, role, state.ModeUser) }()
	stop = func() {
		if cancel == nil {
			return
		}
		cancel()
		cancel = nil
		if err := <-done; err != nil {
			t.Errorf("%s: %v", role, err)
		}
	}
	t.Cleanup(stop)
	testwait.Until(t, 20*time.Second, "the "+string(role)+" to answer", func() bool {
		return control.Call(t.Context(), thisHost().dial(role, state.ModeUser), control.OpStatus, nil, new(control.Status)) == nil
	})
	return stop
}

// testRelay runs a server on loopback for the signed-in user and returns the way to it.
func testRelay(t *testing.T) control.Dialer {
	t.Helper()
	userHome(t)
	return testRelayHere(t)
}

// testRelayHere does the same in the home that the test has already.
func testRelayHere(t *testing.T) control.Dialer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	config := server.DefaultConfig()
	config.Listen = l.Addr().String()
	if err := server.SaveConfig(state.ModeUser, config); err != nil {
		t.Fatal(err)
	}
	runRoleIn(WithListener(context.Background(), l), t, state.RoleServer)
	return DialServer(state.ModeUser)
}

func invite(t *testing.T, relay control.Dialer, person string) control.JoinRequest {
	t.Helper()
	i, err := control.Invite(t.Context(), relay, server.Request{Person: person})
	if err != nil {
		t.Fatal(err)
	}
	return control.JoinRequest{Invitation: i.Shell, Name: person + "'s machine"}
}

func TestManageTheServer(t *testing.T) {
	relay := testRelay(t)
	ctx := t.Context()
	infos, err := Status(ctx)
	if err != nil || len(infos) != 1 || infos[0].Access != Manage || infos[0].Connection != nil {
		t.Fatalf("got %+v, err %v", infos, err)
	}
	withdrawn := invite(t, relay, "Eve")
	open, err := control.Invitations(ctx, relay)
	if err != nil || len(open) != 1 || open[0].Person != "Eve" {
		t.Fatalf("got %+v, err %v", open, err)
	}
	if err := control.Withdraw(ctx, relay, open[0].ID); err != nil {
		t.Fatal(err)
	}
	_, err = Join(ctx, state.ModeUser, withdrawn)
	var refused *core.Error
	if !errors.As(err, &refused) || refused.Code != output.CodeNotFound {
		t.Fatalf("got %v", err)
	}
}

// TestJoinOnThisMachine joins with a running client, then repeats it with and without one.
func TestJoinOnThisMachine(t *testing.T) {
	relay := testRelay(t)
	ctx := t.Context()
	connected := func() {
		t.Helper()
		testwait.Until(t, 20*time.Second, "the client to connect", func() bool {
			var s control.Status
			err := control.Call(ctx, DialClient(state.ModeUser), control.OpStatus, nil, &s)
			return err == nil && s.Connection.Phase == client.Connected && s.Connection.Person == "Ada"
		})
	}
	stop := runRole(t, state.RoleClient)
	request := invite(t, relay, "Ada")
	joined, err := Join(ctx, state.ModeUser, request)
	if err != nil || joined.Idle != nil || joined.Unconfirmed {
		t.Fatalf("got %+v, err %v", joined, err)
	}
	connected()
	again := func(wantRunning bool) {
		t.Helper()
		got, err := Join(ctx, state.ModeUser, request)
		if err != nil || (got.Idle == nil) != wantRunning || got.Joined != joined.Joined {
			t.Fatalf("got %+v, err %v", got, err)
		}
	}
	again(true)
	stop()
	again(false)
	runRole(t, state.RoleClient)
	connected()
	members, err := control.Members(ctx, relay)
	if err != nil || len(members) != 1 || members[0].Machines[0].Name != "Ada's machine" {
		t.Fatalf("got %+v, err %v", members, err)
	}
}

// The requests of an invitation are waiting once the new person has joined.
func TestJoinFindsWaitingRequests(t *testing.T) {
	relay := testRelay(t)
	ctx := t.Context()
	bobs, err := state.OpenIn(t.TempDir(), state.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer bobs.Close()
	bob, err := client.ParseInvitation(invite(t, relay, "Bob").Invitation)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Join(ctx, bobs, bob, "desk", "v0.1.0"); err != nil {
		t.Fatal(err)
	}
	r := server.Request{Person: "Ada", Requests: []server.InvitationRequest{{Service: "ssh", Reason: "Backups"}}}
	var refused *core.Error
	if _, err := control.Invite(ctx, relay, r); !errors.As(err, &refused) || refused.Code != output.CodeConfigMissing {
		t.Fatalf("without the person of the operator: %v", err)
	}
	if err := control.SetOperator(ctx, relay, "Bob"); err != nil {
		t.Fatal(err)
	}
	i, err := control.Invite(ctx, relay, r)
	if err != nil {
		t.Fatal(err)
	}
	runRole(t, state.RoleClient)
	joined, err := Join(ctx, state.ModeUser, control.JoinRequest{Invitation: i.Shell, Name: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := WaitingRequests(ctx, state.ModeUser, joined)
	if err != nil || len(got) != 1 || got[0].Service != "ssh" || got[0].Asker.Name != "Bob" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestNoRequestsWhereNoneCanArrive(t *testing.T) {
	for _, joined := range []Joined{{Idle: errors.New("stopped")}, {Joined: client.Joined{Unconfirmed: true}}} {
		if got, err := WaitingRequests(t.Context(), state.ModeUser, joined); got != nil || err != nil {
			t.Fatalf("got %+v, err %v", got, err)
		}
	}
}

func TestServerWithoutADomainInvitesNobody(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err := server.LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	_, err = server.New(settings, store, "v0.1.0").Invite(t.Context(), server.Request{Person: "Ada"})
	var e *core.Error
	if !errors.As(err, &e) || e.Code != output.CodeConfigMissing {
		t.Fatalf("got %v", err)
	}
	settings.Domain = "relay.example"
	i, err := server.New(settings, store, "v0.1.0").Invite(t.Context(), server.Request{Person: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if invite, err := client.ParseInvitation(i.Shell); err != nil || invite.Address != "https://relay.example" {
		t.Fatalf("got %s, err %v", invite.Address, err)
	}
}
