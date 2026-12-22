package server

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const day = 24 * time.Hour

// circle is a server with Ada, Bob and Eve, who see each other in a group, and Mia, whom none of them sees.
type circle struct {
	*Server
	t                  *testing.T
	seconds            atomic.Int64
	ada, bob, eve, mia protocol.PrivateKey
}

func newCircle(t *testing.T) *circle {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	settings, err := LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	c := &circle{Server: New(settings, store, "v0.1.0"), t: t}
	c.seconds.Store(1_800_000_000)
	c.Now = func() time.Time { return time.Unix(c.seconds.Load(), 0) }
	c.ada, c.bob, c.eve, c.mia = admitted(t, c.Server, "Ada"), admitted(t, c.Server, "Bob"), admitted(t, c.Server, "Eve"), admitted(t, c.Server, "Mia")
	if _, err := c.AddGroup(t.Context(), Group{Name: "Family", Visible: true, People: []string{"Ada", "Bob", "Eve"}}); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *circle) pass(d time.Duration) { c.seconds.Add(int64(d / time.Second)) }

// apart ends what lets the persons in the group see each other.
func (c *circle) apart() {
	c.t.Helper()
	off := false
	if _, err := c.ChangeGroup(c.t.Context(), GroupChange{Group: "Family", Visible: &off}); err != nil {
		c.t.Fatal(err)
	}
}

// another lets in one more machine of the person with key.
func (c *circle) another(key protocol.PrivateKey, confirmed bool) protocol.PrivateKey {
	c.t.Helper()
	second, err := protocol.GenerateKey()
	if err != nil {
		c.t.Fatal(err)
	}
	var links any
	if confirmed {
		links = "[]"
	}
	if err := c.store.Write(c.t.Context(), func(tx state.Tx) error {
		return addMachine(c.t.Context(), tx, second.Public(), key.Public().Member(), "phone", links)
	}); err != nil {
		c.t.Fatal(err)
	}
	return second
}

func (c *circle) remove(person string) {
	c.t.Helper()
	if _, err := c.Remove(c.t.Context(), Removal{Person: person}); err != nil {
		c.t.Fatal(err)
	}
}

// peerOf is the machine with key as if it were connected.
func (c *circle) peerOf(key protocol.PrivateKey) *peer {
	c.t.Helper()
	m, ok, err := Admitted(c.t.Context(), c.store, key.Public())
	if err != nil || !ok {
		c.t.Fatalf("admitted %v, err %v", ok, err)
	}
	return &peer{id: key.Public().Machine(), member: m.Member, version: accessVersion}
}

func newAsk(asked, receiver protocol.MemberID, service string) *protocol.AccessAsk {
	m := &protocol.AccessAsk{Request: 1, Asked: asked, For: receiver, Service: service, Reason: "Backups"}
	_, _ = rand.Read(m.Access[:])
	return m
}

// ask sends the access request of key and returns its ID and the answer, 0 for yes.
func (c *circle) ask(key protocol.PrivateKey, asked, receiver protocol.MemberID, service string) (protocol.AccessID, protocol.Code) {
	c.t.Helper()
	m := newAsk(asked, receiver, service)
	_, code := c.request(c.t.Context(), c.peerOf(key), m)
	return m.Access, code
}

func (c *circle) mustAsk(key protocol.PrivateKey, asked, receiver protocol.PrivateKey) protocol.AccessID {
	c.t.Helper()
	id, code := c.ask(key, asked.Public().Member(), receiver.Public().Member(), "ssh")
	if code != 0 {
		c.t.Fatalf("refused with %v", code)
	}
	return id
}

func (c *circle) end(p *peer, id protocol.AccessID, state protocol.AccessState) protocol.Code {
	c.t.Helper()
	_, code := c.request(c.t.Context(), p, &protocol.AccessEnd{Request: 1, Access: id, State: state})
	return code
}

// shown is what the client of p is told: the names of other persons and the states of the access requests.
func (c *circle) shown(p *peer) string {
	c.t.Helper()
	all, err := c.newsFor(c.t.Context(), p)
	if err != nil {
		c.t.Fatal(err)
	}
	var out []string
	for _, n := range all {
		switch m := n.message.(type) {
		case *protocol.MemberSeen:
			if m.Root.Member() != p.member {
				out = append(out, m.Name)
			}
		case *protocol.MachineSeen:
			if m.Member != p.member {
				out = append(out, "machine "+m.Name)
			}
		case *protocol.AccessSeen:
			out = append(out, fmt.Sprintf("%s>%s:%s=%d", m.Asker.Name, m.Asked.Name, m.For.Name, m.State))
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (c *circle) wantShown(want map[string]string) {
	c.t.Helper()
	for name, key := range map[string]protocol.PrivateKey{"Ada": c.ada, "Bob": c.bob, "Eve": c.eve, "Mia": c.mia} {
		if got := c.shown(c.peerOf(key)); got != want[name] {
			c.t.Errorf("%s is shown %q, want %q", name, got, want[name])
		}
	}
}

func (c *circle) count(table string) (n int) {
	c.t.Helper()
	if err := c.store.SQL().QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		c.t.Fatal(err)
	}
	return n
}

// Nobody finds out with an access request who is in the relay.
func TestAccessRefusalDoesNotTellWhoExists(t *testing.T) {
	c := newCircle(t)
	gone := admitted(t, c.Server, "Gone")
	c.remove("Gone")
	ada, bob, eve := c.ada.Public().Member(), c.bob.Public().Member(), c.eve.Public().Member()
	for name, who := range map[string]protocol.MemberID{"not seen": c.mia.Public().Member(), "removed": gone.Public().Member(), "unknown": {1}} {
		if _, code := c.ask(c.ada, who, ada, "ssh"); code != protocol.CodeRefused {
			t.Errorf("asked %s: %v", name, code)
		}
		if _, code := c.ask(c.ada, bob, who, "ssh"); code != protocol.CodeRefused {
			t.Errorf("for %s: %v", name, code)
		}
	}
	for name, pair := range map[string][2]protocol.MemberID{"asks itself": {ada, ada}, "asks itself for another": {ada, bob}, "for the asked one": {bob, bob}} {
		if _, code := c.ask(c.ada, pair[0], pair[1], "ssh"); code != protocol.CodeRefused {
			t.Errorf("%s: %v", name, code)
		}
	}
	if _, code := c.ask(c.another(c.ada, false), bob, ada, "ssh"); code != protocol.CodeRefused {
		t.Errorf("a machine that waits: %v", code)
	}
	if n := c.count("access_requests"); n != 0 {
		t.Fatalf("%d requests are kept", n)
	}

	// Seeing somebody through an open request alone is not enough, and a repeated one does not say more.
	c.mustAsk(c.ada, c.bob, c.eve)
	c.apart()
	for _, service := range []string{"ssh", "web"} {
		if _, code := c.ask(c.ada, bob, ada, service); code != protocol.CodeRefused {
			t.Errorf("Ada asks for %s: %v", service, code)
		}
	}
	if _, code := c.ask(c.ada, bob, eve, "ssh"); code != protocol.CodeRefused {
		t.Errorf("the same request: %v", code)
	}
	if _, code := c.ask(c.bob, eve, bob, "ssh"); code != protocol.CodeRefused {
		t.Errorf("Bob asks Eve: %v", code)
	}
}

func TestAccessRequestIsOpenOnce(t *testing.T) {
	c := newCircle(t)
	ada, bob, eve := c.ada.Public().Member(), c.bob.Public().Member(), c.eve.Public().Member()
	id := c.mustAsk(c.ada, c.bob, c.ada)
	if _, code := c.ask(c.another(c.ada, true), bob, ada, "ssh"); code != protocol.CodeOpenAlready {
		t.Errorf("the same from another machine: %v", code)
	}
	for name, m := range map[string]struct {
		key             protocol.PrivateKey
		asked, receiver protocol.MemberID
		service         string
	}{"service": {c.ada, bob, ada, "web"}, "receiver": {c.ada, bob, eve, "ssh"}, "asked": {c.ada, eve, ada, "ssh"}, "asker": {c.eve, bob, ada, "ssh"}} {
		if _, code := c.ask(m.key, m.asked, m.receiver, m.service); code != 0 {
			t.Errorf("another %s: %v", name, code)
		}
	}
	// An ID that is taken, even by somebody else, changes nothing.
	m := newAsk(ada, bob, "db")
	m.Access = id
	if _, code := c.request(t.Context(), c.peerOf(c.bob), m); code != protocol.CodeRefused {
		t.Errorf("a taken ID: %v", code)
	}
	if code := c.end(c.peerOf(c.ada), id, protocol.AccessWithdrawn); code != 0 {
		t.Fatal(code)
	}
	c.mustAsk(c.ada, c.bob, c.ada)
}

// An open access request connects both sides, and only for as long as it is open. Nobody else learns of it.
func TestAccessRequestShowsPersonsWhileOpen(t *testing.T) {
	for name, end := range map[string]struct {
		by    func(*circle) protocol.PrivateKey
		state protocol.AccessState
	}{
		"fulfilled": {func(c *circle) protocol.PrivateKey { return c.bob }, protocol.AccessFulfilled},
		"declined":  {func(c *circle) protocol.PrivateKey { return c.bob }, protocol.AccessDeclined},
		"withdrawn": {func(c *circle) protocol.PrivateKey { return c.ada }, protocol.AccessWithdrawn},
		"expired":   {nil, protocol.AccessExpired},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCircle(t)
			id := c.mustAsk(c.ada, c.bob, c.eve)
			c.wantShown(map[string]string{"Ada": "Ada>Bob:Eve=1 Bob Eve", "Bob": "Ada Ada>Bob:Eve=1 Eve", "Eve": "Ada Bob"})
			c.apart()
			c.wantShown(map[string]string{"Ada": "Ada>Bob:Eve=1 Bob", "Bob": "Ada Ada>Bob:Eve=1 Eve"})
			if end.by == nil {
				c.pass(accessLifetime)
			} else if code := c.end(c.peerOf(end.by(c)), id, end.state); code != 0 {
				t.Fatal(code)
			}
			result := fmt.Sprintf("Ada>Bob:Eve=%d", end.state)
			c.wantShown(map[string]string{"Ada": result, "Bob": result})
			// The result stays for a while, and no answer ever makes a right.
			c.pass(accessKept - time.Second)
			c.wantShown(map[string]string{"Ada": result, "Bob": result})
			c.pass(time.Second)
			c.wantShown(nil)
			if err := c.refreshAccess(t.Context()); err != nil || c.count("access_requests") != 0 || c.count("grants") != 0 {
				t.Errorf("%d requests and %d rights are kept, err %v", c.count("access_requests"), c.count("grants"), err)
			}
		})
	}
}

// Only the asked person answers, only who asked withdraws, and nothing says why somebody else may not.
func TestAccessEndNeedsTheRightPerson(t *testing.T) {
	c := newCircle(t)
	id := c.mustAsk(c.ada, c.bob, c.eve)
	fulfilled, declined, withdrawn := protocol.AccessFulfilled, protocol.AccessDeclined, protocol.AccessWithdrawn
	refused := func(name string, p *peer, id protocol.AccessID, states ...protocol.AccessState) {
		t.Helper()
		for _, s := range states {
			if code := c.end(p, id, s); code != protocol.CodeRefused {
				t.Errorf("%s with state %d: %v", name, s, code)
			}
		}
	}
	refused("the asker", c.peerOf(c.ada), id, fulfilled, declined)
	refused("the asked one", c.peerOf(c.bob), id, withdrawn)
	refused("who gets the right", c.peerOf(c.eve), id, fulfilled, declined, withdrawn)
	refused("a stranger", c.peerOf(c.mia), id, fulfilled, declined, withdrawn)
	refused("an unknown request", c.peerOf(c.bob), protocol.AccessID{1}, fulfilled, declined, withdrawn)
	refused("a machine that waits", c.peerOf(c.another(c.bob, false)), id, fulfilled, declined)
	c.wantShown(map[string]string{"Ada": "Ada>Bob:Eve=1 Bob Eve", "Bob": "Ada Ada>Bob:Eve=1 Eve", "Eve": "Ada Bob"})

	if code := c.end(c.peerOf(c.another(c.bob, true)), id, declined); code != 0 {
		t.Fatal(code)
	}
	refused("the asked one again", c.peerOf(c.bob), id, fulfilled, declined)
	refused("the asker afterwards", c.peerOf(c.ada), id, withdrawn)
}

func TestAccessRequestExpires(t *testing.T) {
	c := newCircle(t)
	old := c.mustAsk(c.ada, c.bob, c.ada)
	c.pass(30*day - time.Second)
	if _, code := c.ask(c.ada, c.bob.Public().Member(), c.ada.Public().Member(), "ssh"); code != protocol.CodeOpenAlready {
		t.Fatalf("got %v", code)
	}
	c.pass(time.Second)
	if code := c.end(c.peerOf(c.bob), old, protocol.AccessFulfilled); code != protocol.CodeRefused {
		t.Errorf("an expired request was answered: %v", code)
	}
	c.mustAsk(c.ada, c.bob, c.ada)
	if got := c.shown(c.peerOf(c.ada)); got != "Ada>Bob:Ada=1 Ada>Bob:Ada=5 Bob Eve" {
		t.Errorf("got %q", got)
	}
}

// The brake answers the same whomever the person asks, and failures count as well.
func TestTooManyAccessRequests(t *testing.T) {
	c := newCircle(t)
	ada, bob := c.ada.Public().Member(), c.bob.Public().Member()
	for i := range accessPenalty.free + 1 {
		if _, code := c.ask(c.ada, protocol.MemberID{byte(i + 1)}, ada, "ssh"); code != protocol.CodeRefused {
			t.Fatalf("attempt %d: %v", i, code)
		}
	}
	for name, asked := range map[string]protocol.MemberID{"seen": bob, "not seen": c.mia.Public().Member(), "unknown": {1}} {
		if _, code := c.ask(c.another(c.ada, true), asked, ada, "ssh"); code != protocol.CodeSlowDown {
			t.Errorf("asked %s: %v", name, code)
		}
	}
	c.mustAsk(c.eve, c.bob, c.eve)
	c.pass(accessPenalty.base)
	c.mustAsk(c.ada, c.bob, c.ada)

	// However slowly they come, the server keeps only so many of one person.
	for c.count("access_requests WHERE asker <> x'"+fmt.Sprintf("%x", c.eve.Public().Member())+"'") < maxAccess {
		c.pass(time.Hour)
		if _, code := c.ask(c.ada, bob, ada, fmt.Sprint("service ", c.seconds.Load())); code != 0 {
			t.Fatal(code)
		}
	}
	c.pass(time.Hour)
	if _, code := c.ask(c.ada, bob, ada, "one more"); code != protocol.CodeSlowDown {
		t.Errorf("one more than the limit: %v", code)
	}
	if _, code := c.ask(c.ada, c.mia.Public().Member(), ada, "one more"); code != protocol.CodeRefused {
		t.Errorf("the limit tells about somebody not seen: %v", code)
	}
}

// With a person goes every access request that names them, for whomever it was.
func TestAccessRequestGoesWithThePerson(t *testing.T) {
	for _, person := range []string{"Ada", "Bob", "Eve"} {
		c := newCircle(t)
		c.mustAsk(c.ada, c.bob, c.eve)
		if person == "Bob" {
			if err := c.leave(t.Context(), c.bob.Public().Machine(), &protocol.Leave{Person: true}); err != nil {
				t.Fatal(err)
			}
		} else {
			c.remove(person)
		}
		if n := c.count("access_requests"); n != 0 {
			t.Errorf("without %s %d requests are kept", person, n)
		}
	}
	// One of several machines is not the person.
	c := newCircle(t)
	c.another(c.bob, true)
	c.mustAsk(c.ada, c.bob, c.ada)
	if err := c.leave(t.Context(), c.bob.Public().Machine(), &protocol.Leave{Machine: c.bob.Public().Machine()}); err != nil {
		t.Fatal(err)
	}
	if n := c.count("access_requests"); n != 1 {
		t.Errorf("%d requests are kept", n)
	}
}

// A client with version 1 is told the same bytes, whatever happens to access requests.
func TestAccessRequestChangesNothingForVersion1(t *testing.T) {
	c := newCircle(t)
	told := func() []byte {
		t.Helper()
		var out []byte
		for _, key := range []protocol.PrivateKey{c.ada, c.bob, c.eve} {
			p := c.peerOf(key)
			p.version = 1
			all, err := c.newsFor(t.Context(), p)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range all {
				if n.kind == theRelay {
					continue // only a connection fills it in
				}
				b, err := protocol.Encode(n.message)
				if err != nil || protocol.Since(n.message.Type()) != 1 {
					t.Fatalf("message type %d, err %v", n.message.Type(), err)
				}
				out = append(out, b...)
			}
		}
		return out
	}
	id := c.mustAsk(c.ada, c.bob, c.eve)
	c.apart()
	open := told()
	if code := c.end(c.peerOf(c.bob), id, protocol.AccessDeclined); code != 0 {
		t.Fatal(code)
	}
	ended := told()
	if _, err := c.store.SQL().Exec("DELETE FROM access_requests"); err != nil {
		t.Fatal(err)
	}
	if never := told(); !bytes.Equal(open, never) || !bytes.Equal(ended, never) {
		t.Error("a request changes what a client with version 1 is told")
	}

	old := c.peerOf(c.ada)
	old.version = 1
	if err := c.askAccess(t.Context(), old, newAsk(c.bob.Public().Member(), old.member, "ssh")); !errors.Is(err, errUnsupported) {
		t.Errorf("asked with version 1: %v", err)
	}
	if code := c.end(old, id, protocol.AccessWithdrawn); code != protocol.CodeUnsupported {
		t.Errorf("withdrawn with version 1: %v", code)
	}
}
