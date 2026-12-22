package client_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// wantOutside checks that the server turns the key of a machine away.
func wantOutside(t *testing.T, r *relay, key protocol.PrivateKey) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(wait))
	defer cancel()
	conn, _, err := link.Dial(ctx, "http://"+r.addr, http.DefaultTransport, handshake.Config{Key: key, Intent: protocol.IntentLogin})
	if err != nil {
		t.Fatal(err)
	}
	// The refusal may arrive before anything can be sent.
	session := mux.New(conn, mux.Config{Client: true})
	testwait.Until(t, wait, "the refusal", func() bool { return session.Err() != nil })
	var ended *mux.Error
	if err := session.Err(); !errors.As(err, &ended) || !ended.Remote || ended.Code != protocol.CodeNotAdmitted {
		t.Fatalf("got %v", err)
	}
}

// waitToConfirm waits until the client knows the machine with this code as one that waits to be confirmed.
func waitToConfirm(t *testing.T, c *client.Client, code string) {
	t.Helper()
	testwait.Until(t, wait, "the request", func() bool {
		return slices.ContainsFunc(c.Status().Machines, func(m client.Machine) bool { return m.Waiting && m.Code == code })
	})
}

func TestOperatorRemovesAPerson(t *testing.T) {
	r, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	ada.give(client.GiveRequest{Person: "Bob"})
	phone := partner(t, s, "Bob", "phone", true)
	bob.give(client.GiveRequest{Person: ada.rights().Contact})
	ada.waitRights("the right of Ada", received(1))
	conn := bob.mustReach(ada, "echo")
	wantEcho(t, conn, "hello")
	// Whoever holds this would come in as a new person.
	open := invite(t, s, "Bob", true)

	got, err := s.Remove(t.Context(), server.Removal{Person: bob.rights().Code})
	if err != nil || got.Person != "Bob" || !got.Whole || len(got.Machines) != 2 {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("an open stream goes on")
	}
	waitPhase(t, bob.Client, client.Removed)
	waitPhase(t, phone.Client, client.Removed)
	wantOutside(t, r, bob.key)
	wantOutside(t, r, phone.key)
	ada.waitRights("the rights to go", func(r client.Rights) bool { return len(r.Given)+len(r.Received) == 0 })
	if ada.lets(bob.key, bob.key) {
		t.Fatal("the right still holds")
	}
	if list := members(t, s); len(list) != 1 || list[0].Person != "Ada" {
		t.Fatalf("got %+v", list)
	}
	if list, err := s.Rights(t.Context()); err != nil || len(list) != 0 {
		t.Fatalf("got %+v, err %v", list, err)
	}
	_, err = join(t, machine(t), open.Shell, "desk")
	wantCode(t, err, output.CodeNotFound)
	// The name is free for somebody else.
	mustJoin(t, machine(t), invite(t, s, "Bob", false).Shell, "desk")
}

func TestOperatorRemovesOneMachine(t *testing.T) {
	r, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	phone := partner(t, s, "Bob", "phone", true)
	waitToConfirm(t, bob.Client, phone.Status().Code)
	if err := bob.Confirm(t.Context(), phone.Status().Code); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, wait, "the phone to be confirmed", func() bool { return !phone.Status().Unconfirmed })
	ada.give(client.GiveRequest{Person: "Bob"})
	gone, stays := phone.mustReach(ada, "echo"), bob.mustReach(ada, "echo")
	wantEcho(t, gone, "hello")

	for _, wrong := range []server.Removal{{Person: "Eve"}, {Person: "Bob", Machine: "desk"}, {Person: "Ada", Machine: "phone"}} {
		_, err := s.Remove(t.Context(), wrong)
		wantCode(t, err, output.CodeNotFound)
	}
	if got, err := s.Remove(t.Context(), server.Removal{Person: "Bob", Machine: "phone"}); err != nil || got.Whole || len(got.Machines) != 1 {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if _, err := gone.Read(make([]byte, 1)); err == nil {
		t.Fatal("an open stream goes on")
	}
	waitPhase(t, phone.Client, client.Removed)
	wantOutside(t, r, phone.key)
	wantEcho(t, stays, "still here")
	testwait.Until(t, wait, "the laptop to forget the phone", func() bool { return len(bob.Status().Machines) == 1 })
	testwait.Until(t, wait, "Ada to let the phone in no more", func() bool { return !ada.lets(phone.key, bob.key) })
	if !ada.lets(bob.key, bob.key) {
		t.Fatal("the right of the other machine went as well")
	}
}

// A machine can hold an older connection that only finishes its streams. A removal ends that one, too.
func TestRemovalEndsEveryConnection(t *testing.T) {
	r, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	bob.stop()
	body, err := protocol.Encode(&protocol.OpenService{Target: ada.key.Public().Machine(), Service: "echo"})
	if err != nil {
		t.Fatal(err)
	}
	old, control := open(t, r, bob.key, protocol.IntentLogin)
	stream, err := old.Open(protocol.KindTCP, body)
	if err != nil {
		t.Fatal(err)
	}
	old.GoAway(protocol.CodeShutdown)
	// The answer comes after the server has read the farewell, so the next login leaves this connection alone.
	if err := control.Write(&protocol.Services{Request: 1}); err != nil {
		t.Fatal(err)
	}
	for {
		m, err := control.Read()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := m.(*protocol.OK); ok {
			break
		}
	}
	bob.start()
	if err := old.Err(); err != nil {
		t.Fatalf("the old connection ended with the login: %v", err)
	}
	if _, err := s.Remove(t.Context(), server.Removal{Person: "Bob"}); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, wait, "the old connection to end", func() bool { return old.Err() != nil })
	if _, err := stream.Read(make([]byte, 1)); err == nil {
		t.Fatal("the stream goes on")
	}
}

func TestLeave(t *testing.T) {
	r, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	phone := partner(t, s, "Bob", "phone", true)
	wantCode(t, phone.Leave(t.Context(), true), output.CodeInvalidRequest)
	// One that waits may leave alone.
	if err := phone.Leave(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	wantOutside(t, r, phone.key)
	waitPhase(t, phone.Client, client.Removed)
	if err := phone.Leave(t.Context(), false); err != nil {
		t.Fatalf("leaving again: %v", err)
	}

	desk := partner(t, s, "Bob", "desk", true)
	waitToConfirm(t, bob.Client, desk.Status().Code)
	if err := bob.Confirm(t.Context(), desk.Status().Code); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, wait, "the desk to be confirmed", func() bool { return !desk.Status().Unconfirmed })
	if err := bob.Leave(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, bob.Client, client.Removed)
	waitPhase(t, desk.Client, client.Removed)
	wantOutside(t, r, bob.key)
	ada.waitRights("the right to go", func(r client.Rights) bool { return len(r.Given) == 0 })
	if list := members(t, s); len(list) != 1 {
		t.Fatalf("got %+v", list)
	}

	ada.stop()
	wantCode(t, ada.Leave(t.Context(), false), output.CodeUnreachable)
}

// Without its last confirmed machine nobody could confirm the waiting one, so the person goes.
func TestLastConfirmedMachineEndsThePerson(t *testing.T) {
	_, s := inviting(t)
	bob := partner(t, s, "Bob", "laptop", false)
	phone := partner(t, s, "Bob", "phone", true)
	if err := bob.Leave(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, phone.Client, client.Removed)
	if list := members(t, s); len(list) != 0 {
		t.Fatalf("got %+v", list)
	}
}

func TestForget(t *testing.T) {
	_, s := inviting(t)
	ada, _, _ := sharing(t, s)
	ada.stop()
	if err := client.Forget(t.Context(), ada.store); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := client.LoadRelay(t.Context(), ada.store); ok || err != nil {
		t.Fatalf("the relay stays, err %v", err)
	}
	for _, table := range []string{"machine", "shares", "grants", "local_users", "contacts", "contact_names"} {
		var n int
		if err := ada.store.SQL().QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s keeps %d rows, err %v", table, n, err)
		}
	}
	if key, err := client.MachineKey(t.Context(), ada.store); err != nil || key.Public() == ada.key.Public() {
		t.Fatalf("the key stays, err %v", err)
	}
}

// A removed person is in no group and runs no relay any more, also for somebody who joins under the name later.
func TestRemovedPersonLeavesTheGroups(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	group(t, s, "Family", true, "Ada", "Bob")
	operator(t, s, "Bob")
	ada.sees("Bob*", "Family: Bob")
	if err := bob.Leave(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	ada.sees("", "Family: ")
	partner(t, s, "Bob", "desk", false)
	if list, err := s.Groups(t.Context()); err != nil || len(list) != 1 || !slices.Equal(list[0].People, []string{"Ada"}) {
		t.Fatalf("got %+v, err %v", list, err)
	}
	ada.sees("", "Family: ")
}
