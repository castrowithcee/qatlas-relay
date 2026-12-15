package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// sees waits until p sees exactly the people and may choose exactly the groups, each as "name: person, person". The
// operator has a star.
func (p *party) sees(people string, groups ...string) {
	p.t.Helper()
	var got []string
	testwait.Until(p.t, wait, "another view", func() bool {
		r := p.rights()
		var names []string
		for _, o := range r.People {
			if o.Operator {
				o.Name += "*"
			}
			names = append(names, o.Name)
		}
		got = []string{strings.Join(names, ", ")}
		for _, g := range r.Groups {
			names = nil
			for _, o := range g.People {
				names = append(names, o.Name)
			}
			got = append(got, g.Name+": "+strings.Join(names, ", "))
		}
		return slices.Equal(got, append([]string{people}, groups...))
	})
}

func group(t *testing.T, s *server.Server, name string, visible bool, people ...string) {
	t.Helper()
	got, err := s.AddGroup(t.Context(), server.Group{Name: name, Visible: visible, People: people})
	if err != nil || got.Name != name || got.Visible != visible || !slices.Equal(got.People, people) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func change(t *testing.T, s *server.Server, c server.GroupChange) {
	t.Helper()
	if _, err := s.ChangeGroup(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

func operator(t *testing.T, s *server.Server, person string) {
	t.Helper()
	if err := s.SetOperator(t.Context(), person); err != nil {
		t.Fatal(err)
	}
}

// An agency sees all customers, and the customers see the agency alone.
func TestCustomersDoNotSeeEachOther(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	ada.sees("")
	group(t, s, "Customers", false, "Bob")
	operator(t, s, "Ada")
	ada.sees("Bob", "Customers: Bob")
	bob.sees("Ada*")

	// Somebody who joins later is seen by the operator alone, at once.
	eve := partner(t, s, "Eve", "laptop", false)
	ada.sees("Bob, Eve", "Customers: Bob")
	change(t, s, server.GroupChange{Group: "Customers", Add: []string{"Eve"}})
	ada.sees("Bob, Eve", "Customers: Bob, Eve")
	eve.sees("Ada*")
	bob.sees("Ada*")
	// The machines of a person stay theirs, and no refusal tells Bob that there is an Eve.
	for _, name := range []string{"Eve", "Nobody"} {
		_, err := bob.Give(t.Context(), client.GiveRequest{Service: "ssh", Person: name})
		wantCode(t, err, output.CodeNotFound)
		if strings.Contains(err.Error(), name) {
			t.Errorf("got %v", err)
		}
	}
	_, err := bob.Give(t.Context(), client.GiveRequest{Service: "ssh", Person: "Ada", Only: true, Machine: "tower"})
	wantCode(t, err, output.CodeNotFound)

	// The word of the operator changes while everybody is connected, and for the next connection.
	operator(t, s, "Bob")
	ada.sees("Bob*")
	bob.sees("Ada, Eve", "Customers: Eve")
	operator(t, s, "")
	ada.sees("")
	eve.stop()
	eve.start()
	eve.sees("")
	wantCode(t, s.SetOperator(t.Context(), "Nobody"), output.CodeNotFound)
}

// A family that the operator lets see each other does, and nobody outside sees it.
func TestFamilySeesEachOther(t *testing.T) {
	_, s := inviting(t)
	ada, bob, eve := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false), partner(t, s, "Eve", "laptop", false)
	group(t, s, "Family", false, "Ada", "Bob")
	group(t, s, "Work", false, "Bob", "Eve")
	ada.sees("")
	on, off := true, false
	change(t, s, server.GroupChange{Group: "Family", Name: "The family", Visible: &on})
	ada.sees("Bob", "The family: Bob")
	bob.sees("Ada", "The family: Ada")
	eve.sees("")

	// A right makes both sides see each other, in a group or not.
	right := ada.give(client.GiveRequest{Person: eve.rights().Contact})
	ada.sees("Bob, Eve", "The family: Bob")
	eve.sees("Ada")
	given := ada.give(client.GiveRequest{Person: "Bob"})
	if given.Person.Name != "Bob" || !ada.lets(bob.key, bob.key) {
		t.Fatalf("got %+v", given)
	}
	if err := ada.Revoke(t.Context(), right.ID); err != nil {
		t.Fatal(err)
	}
	ada.sees("Bob", "The family: Bob")
	eve.sees("")

	// Neither leaving the group nor its end takes a right.
	change(t, s, server.GroupChange{Group: "The family", Visible: &off})
	ada.sees("Bob")
	change(t, s, server.GroupChange{Group: "The family", Visible: &on, Remove: []string{"Bob"}})
	ada.sees("Bob", "The family: ")
	if err := s.RemoveGroup(t.Context(), "The family"); err != nil {
		t.Fatal(err)
	}
	ada.sees("Bob")
	if !ada.lets(bob.key, bob.key) || len(bob.rights().Received) != 1 {
		t.Fatal("the right went with the group")
	}
	if err := ada.Revoke(t.Context(), given.ID); err != nil {
		t.Fatal(err)
	}
	ada.sees("")
	bob.sees("")
}

// Whoever waits for the confirmation of their person sees neither the operator nor a group.
func TestWaitingMachineSeesNobody(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	group(t, s, "Family", true, "Ada", "Bob")
	operator(t, s, "Bob")
	ada.sees("Bob*", "Family: Bob")
	phone := partner(t, s, "Ada", "phone", true)
	phone.sees("")
	thief := partner(t, s, "Bob", "thief", true)
	thief.sees("")
	testwait.Until(t, wait, "the request", func() bool { return len(ada.Status().Machines) == 2 })
	if err := ada.Confirm(t.Context(), phone.key.Public().Machine().SecurityCode()); err != nil {
		t.Fatal(err)
	}
	phone.sees("Bob*", "Family: Bob")
	bob.sees("Ada", "Family: Ada")
	thief.sees("")
}

func TestGroupsOfTheRelay(t *testing.T) {
	r, s := inviting(t)
	for _, person := range []string{"Ada", "Bob"} {
		if err := server.Admit(t.Context(), r.store, newKey(t).Public(), person, "laptop"); err != nil {
			t.Fatal(err)
		}
	}
	group(t, s, "Family", true, "Ada", "Bob")
	refused := func(code output.Code, g server.Group) {
		t.Helper()
		_, err := s.AddGroup(t.Context(), g)
		wantCode(t, err, code)
	}
	refused(output.CodeInvalidRequest, server.Group{Name: " "})
	refused(output.CodeInvalidRequest, server.Group{Name: "Family"})
	refused(output.CodeNotFound, server.Group{Name: "Work", People: []string{"Ada", "Eve"}})
	_, err := s.ChangeGroup(t.Context(), server.GroupChange{Group: "Work", Name: "Family"})
	wantCode(t, err, output.CodeNotFound)
	wantCode(t, s.RemoveGroup(t.Context(), "Work"), output.CodeNotFound)
	group(t, s, "Work", false)
	_, err = s.ChangeGroup(t.Context(), server.GroupChange{Group: "Work", Name: "Family"})
	wantCode(t, err, output.CodeInvalidRequest)
	// A change that fails changes nothing.
	_, err = s.ChangeGroup(t.Context(), server.GroupChange{Group: "Family", Name: "Others", Remove: []string{"Ada"}, Add: []string{"Eve"}})
	wantCode(t, err, output.CodeNotFound)
	change(t, s, server.GroupChange{Group: "Family", Add: []string{"Ada"}})
	list, err := s.Groups(t.Context())
	if err != nil || fmt.Sprint(list) != "[{Family true [Ada Bob]} {Work false []}]" {
		t.Fatalf("got %v, err %v", list, err)
	}

	var many []string
	for i := range protocol.MaxGroupMembers + 1 {
		many = append(many, fmt.Sprintf("Person %d", i))
		if err := server.Admit(t.Context(), r.store, newKey(t).Public(), many[i], "laptop"); err != nil {
			t.Fatal(err)
		}
	}
	refused(output.CodeInvalidRequest, server.Group{Name: "Many", People: many})
	// The largest group still fits into a message.
	if _, err := s.AddGroup(t.Context(), server.Group{Name: "Many", People: many[1:], Visible: true}); err != nil {
		t.Fatal(err)
	}
	ada := partner(t, s, "Zoe", "laptop", false)
	operator(t, s, "Zoe")
	testwait.Until(t, wait, "the large group", func() bool {
		groups := ada.rights().Groups
		return len(groups) == 3 && len(groups[1].People) == protocol.MaxGroupMembers
	})
}

// dialer answers requests to give a right as the running client of p does.
func (p *party) dialer() control.Dialer {
	p.t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		p.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- control.Serve(ctx, l, control.Handlers{control.OpGiveRight: func(ctx context.Context, arguments json.RawMessage) (any, error) {
			var r client.GiveRequest
			if err := json.Unmarshal(arguments, &r); err != nil {
				return nil, err
			}
			return p.Give(ctx, r)
		}})
	}()
	p.t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			p.t.Error(err)
		}
	})
	return func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", l.Addr().String())
	}
}

// A group only helps to choose: each person in it at that moment gets a right of their own, and nobody later.
func TestRightsForAGroup(t *testing.T) {
	_, s := inviting(t)
	ada, bob, eve := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false), partner(t, s, "Eve", "laptop", false)
	zoe := partner(t, s, "Zoe", "laptop", false)
	group(t, s, "Family", true, "Ada", "Bob", "Eve")
	ada.sees("Bob, Eve", "Family: Bob, Eve")
	shown := ada.rights().Groups[0].People

	// Zoe joins between the look at the group and the answer.
	change(t, s, server.GroupChange{Group: "Family", Add: []string{"Zoe"}})
	ada.sees("Bob, Eve, Zoe", "Family: Bob, Eve, Zoe")
	given, err := control.GiveRights(t.Context(), ada.dialer(), "ssh", shown)
	if err != nil || len(given) != 2 || given[0].ID == given[1].ID || given[0].Person.Name != "Bob" || given[1].Person.Name != "Eve" {
		t.Fatalf("got %+v, err %v", given, err)
	}
	if !ada.lets(bob.key, bob.key) || !ada.lets(eve.key, eve.key) || ada.lets(zoe.key, zoe.key) {
		t.Fatal("the rights are not those of the persons shown")
	}
	if err := ada.Revoke(t.Context(), given[0].ID); err != nil {
		t.Fatal(err)
	}
	if ada.lets(bob.key, bob.key) || !ada.lets(eve.key, eve.key) {
		t.Fatal("the rights hang together")
	}

	// Whoever is out of sight in the meantime gets none, the others do.
	ada.sees("Bob, Eve, Zoe", "Family: Bob, Eve, Zoe")
	shown = ada.rights().Groups[0].People
	change(t, s, server.GroupChange{Group: "Family", Remove: []string{"Bob"}})
	ada.sees("Eve, Zoe", "Family: Eve, Zoe")
	given, err = control.GiveRights(t.Context(), ada.dialer(), "ssh", shown)
	wantCode(t, err, output.CodeNotFound)
	if len(given) != 2 || ada.lets(bob.key, bob.key) || !ada.lets(zoe.key, zoe.key) {
		t.Fatalf("got %+v", given)
	}
}
