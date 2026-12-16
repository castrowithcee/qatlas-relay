package client

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// TestGivenRightWaitsForItsMachine lets the server show the machine of a right last.
func TestGivenRightWaitsForItsMachine(t *testing.T) {
	newKey := func() protocol.PrivateKey {
		key, err := protocol.GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	own, other := newKey(), newKey()
	g := protocol.Grant{Owner: own.Public().Machine(), Member: other.Public().Member(), Machine: other.Public().Machine(), Service: "ssh", Created: 1}
	g.ID[0] = 1
	signed, err := protocol.SignGrant(g, own)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		c := &Client{}
		n := &connection{session: &mux.Session{}, view: newView(g.Owner, protocol.MemberID{}), told: make(chan struct{}), changed: make(chan struct{}, 1)}
		start, done := time.Now(), make(chan struct{})
		go func() {
			defer close(done)
			n.await(t.Context(), c, g)
		}()
		c.take(n, &protocol.MemberSeen{Root: other.Public(), Name: "Bob"})
		c.take(n, &protocol.GrantSeen{Owner: own.Public(), Grant: signed})
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("it did not wait for the machine")
		default:
		}
		c.take(n, &protocol.MachineSeen{Member: g.Member, Key: other.Public(), Name: "phone"})
		<-done
		if waited := time.Since(start); waited != 0 {
			t.Fatalf("it went on waiting for %s", waited)
		}
		b := &book{view: n.view}
		if r := b.givenRight(g); r.Machine == nil || r.Machine.Name != "phone" || r.Person.Name != "Bob" {
			t.Fatalf("got %+v", r)
		}
	})
}
