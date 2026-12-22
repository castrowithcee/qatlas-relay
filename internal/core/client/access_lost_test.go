package client

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// lostLink drops the answer: every write ends the context of the request.
type lostLink struct {
	io.Reader
	sent func([]byte)
}

func (l lostLink) Write(b []byte) (int, error) {
	l.sent(b)
	return len(b), nil
}

func TestAskWithALostAnswer(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	newKey := func() protocol.PrivateKey {
		key, err := protocol.GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	own, other := newKey(), newKey()
	me, bob := own.Public().Member(), other.Public().Member()
	for name, arrived := range map[string]bool{"arrived": true, "not seen": false} {
		t.Run(name, func(t *testing.T) {
			c := New(Relay{Member: me}, own, "v0.1.0")
			c.Store = store
			n := &connection{session: &mux.Session{}, view: newView(own.Public().Machine(), me), told: make(chan struct{}),
				changed: make(chan struct{}, 1), open: map[uint32]chan protocol.Message{},
				person: person{machines: map[protocol.MachineID]personMachine{}}}
			ctx, cancel := context.WithCancel(t.Context())
			n.control = link.NewControl(lostLink{sent: func(b []byte) {
				if m, err := protocol.Decode(b[4:]); err == nil && arrived {
					ask := m.(*protocol.AccessAsk)
					c.take(n, &protocol.AccessSeen{Access: ask.Access, Asker: protocol.AccessPerson{Member: me, Name: "Ada"},
						Asked: protocol.AccessPerson{Member: bob, Name: "Bob"}, For: protocol.AccessPerson{Member: me, Name: "Ada"},
						Service: ask.Service, State: protocol.AccessOpen, Created: 1, Expires: 2})
				}
				cancel()
			}})
			n.control.Version = protocol.Supported.Max
			c.conn = n
			c.take(n, &protocol.MemberSeen{Root: own.Public(), Name: "Ada"})
			c.take(n, &protocol.MachineSeen{Member: me, Key: own.Public(), Name: "tower"})
			c.take(n, &protocol.MemberSeen{Root: other.Public(), Name: "Bob"})

			got, err := c.Ask(ctx, AskRequest{Person: "Bob", Service: "ssh"})
			if arrived {
				if err != nil || got.State != "open" || got.Asked.Name != "Bob" {
					t.Fatalf("got %+v, err %v", got, err)
				}
				return
			}
			if e, ok := errors.AsType[*core.Error](err); !ok || !strings.Contains(e.Message, "may or may not have arrived") {
				t.Fatalf("got %v", err)
			}
		})
	}
}
