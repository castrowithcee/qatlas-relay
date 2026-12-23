package client_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// team starts a relay whose server can be configured, with Ada, Bob and Eve who see each other through a group.
func team(t *testing.T, setup func(*server.Server)) (s *server.Server, ada, bob, eve *party) {
	t.Helper()
	r, _ := inviting(t)
	before := r.setup
	r.setup = func(srv *server.Server) {
		before(srv)
		s = srv
		if setup != nil {
			setup(srv)
		}
	}
	r.stop()
	r.start()
	ada, bob, eve = partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false), partner(t, s, "Eve", "desk", false)
	group(t, s, "Team", true, "Ada", "Bob", "Eve")
	for _, p := range []*party{ada, bob, eve} {
		others := p.othersOf("Ada", "Bob", "Eve")
		p.sees(others, "Team: "+others)
	}
	return s, ada, bob, eve
}

// othersOf lists the names except the own one, the way sees expects them.
func (p *party) othersOf(names ...string) string {
	own := p.Status().Person
	return strings.Join(slices.DeleteFunc(names, func(n string) bool { return n == own }), ", ")
}

func (p *party) requests() []client.AccessRequest {
	p.t.Helper()
	list, err := p.AccessRequests(p.t.Context())
	if err != nil {
		p.t.Fatal(err)
	}
	return list
}

// waitRequest waits until p lists the request with id in the state.
func (p *party) waitRequest(id, state string) client.AccessRequest {
	p.t.Helper()
	var found client.AccessRequest
	testwait.Until(p.t, wait, "the request to be "+state, func() bool {
		for _, r := range p.requests() {
			if r.ID == id && r.State == state {
				found = r
				return true
			}
		}
		return false
	})
	return found
}

func (p *party) ask(r client.AskRequest) client.AccessRequest {
	p.t.Helper()
	out, err := p.Ask(p.t.Context(), r)
	if err != nil {
		p.t.Fatal(err)
	}
	return out
}

func wantError(t *testing.T, err error, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

// askedForEve is a request of Ada to Bob for a right for Eve, as Bob got it.
func askedForEve(t *testing.T) (ada, bob, eve *party, got client.AccessRequest) {
	t.Helper()
	_, ada, bob, eve = team(t, nil)
	asked := ada.ask(client.AskRequest{Person: "Bob", For: "Eve", Service: "shell", Reason: "review"})
	got = bob.waitRequest(asked.ID, "open")
	if asked.Incoming {
		t.Fatalf("got %+v", asked)
	}
	return ada, bob, eve, got
}

func TestConfirmRefusals(t *testing.T) {
	ada, bob, eve, got := askedForEve(t)
	if !got.Incoming || got.Service != "shell" || got.Reason != "review" || got.Ended != nil {
		t.Fatalf("got %+v", got)
	}
	want := client.Party{Name: "Eve", Code: eve.rights().Code}
	if got.Asker.Name != "Ada" || got.Asker.Compared || got.For != want {
		t.Fatalf("got %+v", got)
	}
	_, err := ada.Ask(t.Context(), client.AskRequest{Person: "Bob", For: "Eve", Service: "shell"})
	wantError(t, err, client.ErrOpenAlready)

	// Neither the asking person nor a wrong code nor a service that is not shared gives a right.
	good := client.ConfirmRequest{ID: got.ID[:8], Service: "ssh", For: got.For.Code}
	refused := func(p *party, change func(*client.ConfirmRequest), code output.Code) {
		t.Helper()
		r := good
		change(&r)
		_, err := p.ConfirmAccess(t.Context(), r)
		wantCode(t, err, code)
	}
	refused(ada, func(*client.ConfirmRequest) {}, output.CodeNotFound)
	refused(bob, func(r *client.ConfirmRequest) { r.For = got.Asker.Code }, output.CodeInvalidRequest)
	refused(bob, func(r *client.ConfirmRequest) { r.Service = got.Service }, output.CodeNotFound)
	if len(bob.rights().Given) != 0 || bob.requests()[0].State != "open" {
		t.Fatal("a refused confirmation changed something")
	}
}

func TestConfirmGivesOneRightToWhomItWasAskedFor(t *testing.T) {
	ada, bob, eve, got := askedForEve(t)
	confirm := client.ConfirmRequest{ID: got.ID, Service: "ssh", For: got.For.Code}
	// Two at once make one right.
	var done sync.WaitGroup
	rights := make([]client.Right, 2)
	for i := range rights {
		done.Go(func() {
			var err error
			if rights[i], err = bob.ConfirmAccess(t.Context(), confirm); err != nil {
				t.Error(err)
			}
		})
	}
	done.Wait()
	given := bob.rights().Given
	if len(given) != 1 || rights[0].ID != given[0].ID || rights[1].ID != given[0].ID {
		t.Fatalf("got %+v", given)
	}
	if r := given[0]; r.Person.Code != got.For.Code || r.Service != "ssh" || r.Machine != nil {
		t.Fatalf("got %+v", r)
	}
	ada.waitRequest(got.ID, "fulfilled")
	eve.waitRights("the right", received(1))
	if len(ada.rights().Received) != 0 || !bob.lets(eve.key, eve.key) || bob.lets(ada.key, ada.key) {
		t.Fatal("the wrong person got the right")
	}
	again, err := bob.ConfirmAccess(t.Context(), confirm)
	if err != nil || again.ID != given[0].ID || len(bob.rights().Given) != 1 {
		t.Fatalf("got %+v, err %v", again, err)
	}
}

func TestDeclineAndWithdraw(t *testing.T) {
	_, ada, bob, _ := team(t, nil)
	first := ada.ask(client.AskRequest{Person: "Bob", Service: "ssh"})
	bob.waitRequest(first.ID, "open")
	wantCode(t, bob.Withdraw(t.Context(), first.ID), output.CodeNotFound)
	wantCode(t, ada.Decline(t.Context(), first.ID), output.CodeNotFound)
	if err := bob.Decline(t.Context(), first.ID); err != nil {
		t.Fatal(err)
	}
	ada.waitRequest(first.ID, "declined")
	_, err := bob.ConfirmAccess(t.Context(), client.ConfirmRequest{ID: first.ID, Service: "ssh", For: ada.rights().Code})
	wantCode(t, err, output.CodeNotFound)

	second := ada.ask(client.AskRequest{Person: "Bob", Service: "ssh"})
	bob.waitRequest(second.ID, "open")
	if err := ada.Withdraw(t.Context(), second.ID); err != nil {
		t.Fatal(err)
	}
	bob.waitRequest(second.ID, "withdrawn")
	if len(bob.rights().Given) != 0 || len(ada.rights().Received) != 0 {
		t.Fatal("there is a right")
	}
}

func TestAccessRequestExpires(t *testing.T) {
	var later atomic.Int64
	_, ada, bob, _ := team(t, func(s *server.Server) {
		s.Now = func() time.Time { return time.Now().Add(time.Duration(later.Load())) }
	})
	asked := ada.ask(client.AskRequest{Person: "Bob", Service: "ssh"})
	bob.waitRequest(asked.ID, "open")
	ada.stop()
	later.Store(int64(31 * 24 * time.Hour))

	// Bob still sees it open, so the right is given, but the server takes no report.
	confirm := client.ConfirmRequest{ID: asked.ID, Service: "ssh", For: bob.requests()[0].For.Code}
	right, err := bob.ConfirmAccess(t.Context(), confirm)
	wantCode(t, err, output.CodeInvalidRequest)
	if right.ID == "" || !strings.Contains(err.Error(), "the right was given") {
		t.Fatalf("got %+v, err %v", right, err)
	}
	bob.waitRequest(asked.ID, "expired")
	_, err = bob.ConfirmAccess(t.Context(), confirm)
	wantCode(t, err, output.CodeNotFound)
	if given := bob.rights().Given; len(given) != 1 || given[0].ID != right.ID {
		t.Fatalf("got %+v", given)
	}
	ada.start()
	ada.waitRequest(asked.ID, "expired")
}

func TestAskingRules(t *testing.T) {
	s, ada, bob, _ := team(t, nil)
	_, err := ada.Ask(t.Context(), client.AskRequest{Person: "Nobody", Service: "ssh"})
	wantCode(t, err, output.CodeNotFound)
	// Somebody unseen and nobody at all get the same refusal.
	unseen := protocol.Contact{Member: newKey(t).Public().Member(), Machine: newKey(t).Public().Machine()}
	_, err = ada.Ask(t.Context(), client.AskRequest{Person: unseen.Encode(), Service: "ssh"})
	wantCode(t, err, output.CodeInvalidRequest)
	_, err = ada.Ask(t.Context(), client.AskRequest{Person: "Bob", Service: "two\nlines"})
	wantCode(t, err, output.CodeUsage)
	if len(ada.requests()) != 0 {
		t.Fatalf("got %+v", ada.requests())
	}
	bob.stop()
	_, err = bob.Ask(t.Context(), client.AskRequest{Person: "Ada", Service: "ssh"})
	wantCode(t, err, output.CodeUnreachable)
	if len(bob.requests()) != 0 {
		t.Fatal("requests without a connection")
	}
	phone := partner(t, s, "Bob", "phone", true)
	_, err = phone.Ask(t.Context(), client.AskRequest{Person: "Ada", Service: "ssh"})
	wantCode(t, err, output.CodeInvalidRequest)
}

// The end of a request takes the persons out of sight, which says nothing about whether they left the relay.
func TestRightAfterAnEndedRequest(t *testing.T) {
	s, ada, bob, _ := team(t, nil)
	contact := bob.rights().Contact
	asked := ada.ask(client.AskRequest{Person: "Bob", Service: "ssh"})
	bob.waitRequest(asked.ID, "open")
	change(t, s, server.GroupChange{Group: "Team", Remove: []string{"Bob"}})
	ada.sees("Bob, Eve", "Team: Eve")
	if err := bob.Decline(t.Context(), asked.ID); err != nil {
		t.Fatal(err)
	}
	ada.sees("Eve", "Team: Eve")
	ada.give(client.GiveRequest{Person: contact})
	if !ada.lets(bob.key, bob.key) {
		t.Fatal("the person stays shut out")
	}
}

func TestServerWithoutAccessRequests(t *testing.T) {
	_, ada, bob, _ := team(t, func(s *server.Server) { s.Versions = protocol.Range{Min: 1, Max: 1} })
	_, err := ada.Ask(t.Context(), client.AskRequest{Person: "Bob", Service: "ssh"})
	wantError(t, err, client.ErrServerNeedsUpdate)
	_, err = ada.AccessRequests(t.Context())
	wantError(t, err, client.ErrServerNeedsUpdate)
	wantError(t, ada.Decline(t.Context(), "00000000"), client.ErrServerNeedsUpdate)
	wantError(t, ada.Withdraw(t.Context(), "00000000"), client.ErrServerNeedsUpdate)
	_, err = ada.ConfirmAccess(t.Context(), client.ConfirmRequest{ID: "00000000", Service: "ssh"})
	wantError(t, err, client.ErrServerNeedsUpdate)
	ada.give(client.GiveRequest{Person: "Bob"})
	bob.waitRights("the right", received(1))
}

func TestClientWithoutAccessRequests(t *testing.T) {
	_, ada, bob, _ := team(t, nil)
	bob.stop()
	bob.versions = protocol.Range{Min: 1, Max: 1}
	bob.start()
	asked := ada.ask(client.AskRequest{Person: "Bob", Service: "ssh"})
	bob.give(client.GiveRequest{Person: "Ada"})
	ada.waitRights("the right", received(1))
	if n := bob.Status().WaitingRequests; n != 0 {
		t.Fatalf("got %d requests", n)
	}
	bob.stop()
	bob.versions = protocol.Range{}
	bob.start()
	bob.waitRequest(asked.ID, "open")
}

// A request of somebody who took a known name stands out until the codes were compared.
func TestRequestUnderAKnownName(t *testing.T) {
	r, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	ada.give(client.GiveRequest{Person: bob.rights().Contact})
	ada.waitName(bob, "Bob")
	if _, err := r.store.SQL().Exec("UPDATE members SET name = 'Robert' WHERE name = 'Bob'"); err != nil {
		t.Fatal(err)
	}
	other := partner(t, s, "Bob", "laptop", false)
	group(t, s, "Team", true, "Ada", "Bob")
	other.sees("Ada", "Team: Ada")
	asked := other.ask(client.AskRequest{Person: "Ada", Service: "ssh"})
	got := ada.waitRequest(asked.ID, "open")
	if !got.Asker.Suspicious || !got.For.Suspicious || got.Asked.Suspicious || got.Asker.Code != other.rights().Code {
		t.Fatalf("got %+v", got)
	}
	if _, err := ada.Compared(t.Context(), got.Asker.Code); err != nil {
		t.Fatal(err)
	}
	if got = ada.waitRequest(asked.ID, "open"); got.Asker.Suspicious || !got.Asker.Compared || !got.For.Compared {
		t.Fatalf("got %+v", got)
	}
}
