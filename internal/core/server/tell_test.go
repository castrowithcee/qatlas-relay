package server

import (
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// A right given while the server collects the news comes with the machines it is good for, or with the next news.
func TestNewRightComesWithItsMachines(t *testing.T) {
	c := newCircle(t)
	owner, right := c.peerOf(c.ada), protocol.GrantID{1}
	signed, err := protocol.SignGrant(protocol.Grant{ID: right, Owner: owner.id, Service: "ssh", Member: c.mia.Public().Member(), Created: 1}, c.ada)
	if err != nil {
		t.Fatal(err)
	}
	clock, given := c.Now, false
	// The clock is read after the persons and before the rights.
	c.Now = func() time.Time {
		if !given {
			given = true
			if _, err := putGrant(t.Context(), c.store, owner.id, signed); err != nil {
				t.Error(err)
			}
		}
		return clock()
	}
	told := func() (machine, grant bool) {
		t.Helper()
		all, err := c.newsFor(t.Context(), owner)
		if err != nil {
			t.Fatal(err)
		}
		has := func(s subject) bool { return slices.ContainsFunc(all, func(n news) bool { return n.subject == s }) }
		return has(subject{aMachine, c.mia.Public().Machine()}), has(shortSubject(aGrant, right))
	}
	if machine, grant := told(); !given || machine != grant {
		t.Fatalf("given %v, told of the machine %v and of the right %v", given, machine, grant)
	}
	if machine, grant := told(); !machine || !grant {
		t.Fatalf("told of the machine %v and of the right %v", machine, grant)
	}
}
