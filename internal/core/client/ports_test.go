package client_test

import (
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

var (
	manager = ports.Caller{User: "manager", Manages: true}
	other   = ports.Caller{User: "other"}
	echo    = client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}
)

// portHost opens ports at the client of a party. Whoever connects to them is user; nobody can tell who that is while it
// is empty. Only the user of manager manages the client.
type portHost struct {
	*ports.Host
	t    *testing.T
	user atomic.Value // string
}

func portsOf(p *party) *portHost {
	p.t.Helper()
	// The server lets the machine in before its client has heard of the right.
	p.waitRights("the right to echo", func(r client.Rights) bool {
		return len(r.Received) == 1 && r.Received[0].Person.Name == echo.Person && r.Received[0].Machine.Name == echo.Machine
	})
	h := &portHost{t: p.t}
	h.user.Store(manager.User)
	h.Host = &ports.Host{Store: p.store, Client: func() *client.Client { return p.Client },
		Owner: func(*net.TCPConn) (string, error) {
			user := h.user.Load().(string)
			if user == "" {
				return "", errors.New("nobody knows")
			}
			return user, nil
		},
		Enter: func(opener, user string) (string, error) {
			if opener == user && user == manager.User {
				return "", nil
			}
			return user, nil
		}}
	p.t.Cleanup(h.Stop)
	return h
}

// opened opens a port to echo.
func (h *portHost) opened(who ports.Caller) ports.Port {
	h.t.Helper()
	p, err := h.Open(h.t.Context(), who, 0, echo)
	if err != nil {
		h.t.Fatal(err)
	}
	return p
}

// seen returns the ports that who sees and checks their number.
func (h *portHost) seen(who ports.Caller, n int) []ports.Port {
	h.t.Helper()
	list, err := h.List(h.t.Context(), who)
	if err != nil || len(list) != n {
		h.t.Fatalf("%s sees %+v, err %v, want %d", who.User, list, err, n)
	}
	return list
}

func (h *portHost) sync() {
	h.t.Helper()
	if err := h.Sync(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
}

func (h *portHost) admits(who string, p ports.Port) {
	h.t.Helper()
	h.user.Store(who)
	if got, err := over(p); err != nil || got != "hello" {
		h.t.Fatalf("%q: got %q, err %v", who, got, err)
	}
}

// refuses checks that the port turns who away and shows that as its nth refusal.
func (h *portHost) refuses(who string, p ports.Port, reason ports.Reason, nth int) {
	h.t.Helper()
	h.user.Store(who)
	if got, err := over(p); err == nil || got != "" {
		h.t.Fatalf("%q gets %q through, err %v", who, got, err)
	}
	got := h.seen(manager, 1)[0]
	if got.Refused != nth || got.Last == nil || got.Last.Reason != reason || got.Last.User != who || got.Last.Message == "" {
		h.t.Fatalf("the refusal of %q does not show: %+v with %+v", who, got, got.Last)
	}
}

// over sends hello through a port and returns the answer.
func over(p ports.Port) (string, error) {
	conn, err := net.Dial("tcp", p.Address())
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(testwait.Scaled(wait)))
	if _, err := io.WriteString(conn, "hello"); err != nil {
		return "", err
	}
	if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
		return "", err
	}
	got, err := io.ReadAll(conn)
	return string(got), err
}

func wantClosed(t *testing.T, p ports.Port) {
	t.Helper()
	if conn, err := net.Dial("tcp", p.Address()); err == nil {
		_ = conn.Close()
		t.Fatalf("%s is open", p.Address())
	}
}

func (p *party) assign(right client.Right, user string) {
	p.t.Helper()
	if err := p.Assign(p.t.Context(), right.ID, user); err != nil {
		p.t.Fatal(err)
	}
}

func (p *party) unassign(right client.Right, user string) {
	p.t.Helper()
	if err := p.Unassign(p.t.Context(), right.ID, user); err != nil {
		p.t.Fatal(err)
	}
}

func TestPortLetsOnlyItsUsersIn(t *testing.T) {
	_, s := inviting(t)
	ada, bob, right := sharing(t, s)
	h := portsOf(bob)
	p := h.opened(manager)
	if p.Number == 0 || p.Destination != echo || p.MachineCode != ada.key.Public().Machine().SecurityCode() {
		t.Fatalf("got %+v", p)
	}

	h.admits("manager", p)
	h.refuses("other", p, ports.OtherUser, 1)
	h.refuses("", p, ports.UnknownUser, 2)
	bob.assign(right, "other")
	h.admits("other", p)
	bob.unassign(right, "other")
	h.refuses("other", p, ports.OtherUser, 3)

	// The right ends at the other machine.
	if err := ada.Revoke(t.Context(), right.ID); err != nil {
		t.Fatal(err)
	}
	bob.waitRights("the right to end", received(0))
	h.refuses("manager", p, ports.Unreachable, 4)
}

// A user who does not manage the client opens ports with assigned rights, and sees and closes only their own.
func TestUsersHaveTheirOwnPorts(t *testing.T) {
	_, s := inviting(t)
	_, bob, right := sharing(t, s)
	h := portsOf(bob)
	_, err := h.Open(t.Context(), other, 0, echo)
	wantCode(t, err, output.CodePermission)
	bob.assign(right, "other")
	theirs, mine := h.opened(other), h.opened(manager)
	h.admits("other", theirs)

	for _, number := range []int{-1, 65536, theirs.Number} {
		_, err = h.Open(t.Context(), manager, number, echo)
		wantCode(t, err, output.CodeInvalidRequest)
	}
	if got := h.seen(other, 1); got[0].Number != theirs.Number {
		t.Fatalf("got %+v", got)
	}
	h.seen(manager, 2)
	wantCode(t, h.Close(t.Context(), other, mine.Number), output.CodeNotFound)

	// Their own port does not outlive the assignment.
	bob.unassign(right, "other")
	h.user.Store("other")
	if got, err := over(theirs); err == nil {
		t.Fatalf("got %q through without an assigned right", got)
	}
	if err := errors.Join(h.Close(t.Context(), other, theirs.Number), h.Close(t.Context(), manager, mine.Number)); err != nil {
		t.Fatal(err)
	}
	wantClosed(t, theirs)
	wantClosed(t, mine)
	h.seen(manager, 0)
}

func TestPortsOpenAgain(t *testing.T) {
	_, s := inviting(t)
	_, bob, _ := sharing(t, s)
	h := portsOf(bob)
	p := h.opened(manager)
	h.Stop()
	wantClosed(t, p)

	// Another program takes the port in between.
	squatter, err := net.Listen("tcp", p.Address())
	if err != nil {
		t.Fatal(err)
	}
	h.sync()
	testwait.Until(t, wait, "the port to tell its problem", func() bool { return h.seen(manager, 1)[0].Problem != "" })
	h.Stop()
	if err := squatter.Close(); err != nil {
		t.Fatal(err)
	}
	h.sync()
	testwait.Until(t, wait, "the port to open again", func() bool { return h.seen(manager, 1)[0].Open })
	h.admits("manager", p)

	if err := client.Forget(t.Context(), bob.store); err != nil {
		t.Fatal(err)
	}
	h.sync()
	h.seen(manager, 0)
}

func TestClientWithoutPorts(t *testing.T) {
	_, s := inviting(t)
	_, bob, _ := sharing(t, s)
	before := portsOf(bob)
	p := before.opened(manager)
	before.Stop()

	h := portsOf(bob)
	h.Unavailable = &core.Error{Code: output.CodeInvalidRequest, Message: "no ports here", NextStep: "Use another client."}
	h.sync()
	if got := h.seen(manager, 1)[0]; got.Open || got.Problem != "no ports here" {
		t.Fatalf("got %+v", got)
	}
	_, err := h.Open(t.Context(), manager, 0, echo)
	wantCode(t, err, output.CodeInvalidRequest)
	h.seen(manager, 1)
	wantClosed(t, p)
}

// Checking a port follows the rules of connecting to it, also for a port of another user.
func TestCheckThroughAPort(t *testing.T) {
	_, s := inviting(t)
	_, bob, right := sharing(t, s)
	h := portsOf(bob)
	p := h.opened(manager)
	check := func(who ports.Caller, number int) (core.Check, error) { return h.Check(t.Context(), who, number) }
	denied := func(number int) string {
		t.Helper()
		_, err := check(other, number)
		wantCode(t, err, output.CodePermission)
		return err.Error()
	}
	if got, err := check(manager, p.Number); err != nil || got != reachable {
		t.Fatalf("got %+v, err %v", got, err)
	}
	// The refusal names neither the service nor the machine, and a port that does not exist gets the same one.
	number := strconv.Itoa(p.Number)
	if got := denied(p.Number); strings.Contains(got, "echo") || strings.Contains(got, "tower") || !strings.Contains(got, number) {
		t.Errorf("got %q", got)
	}
	denied(p.Number + 1)
	bob.assign(right, "other")
	if got, err := check(other, p.Number); err != nil || got != reachable {
		t.Fatalf("got %+v, err %v", got, err)
	}
	_, err := check(manager, p.Number+1)
	wantCode(t, err, output.CodeNotFound)
}
