package client

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// wake makes followRights look again.
func (n *connection) wake() {
	select {
	case n.changed <- struct{}{}:
	default:
	}
}

// followRights brings the rights of this machine and those at the server together, at once and after every change.
func (c *Client) followRights(ctx context.Context, n *connection) {
	if c.Store == nil {
		return
	}
	// What the server refused once on this connection it is not asked again.
	asked := map[protocol.GrantID]bool{}
	for {
		if err := c.reconcile(ctx, n, asked); err != nil {
			n.session.Close(protocol.CodeInternal)
			return
		}
		select {
		case <-n.changed:
		case <-n.session.Done():
			return
		}
	}
}

func (c *Client) reconcile(ctx context.Context, n *connection, asked map[protocol.GrantID]bool) error {
	_, b, err := c.look(ctx)
	if err != nil || !b.confirmed() {
		return err
	}
	if err := c.keepNames(ctx, b); err != nil {
		return err
	}
	given, err := c.given(ctx, "true")
	if err != nil {
		return err
	}
	here := map[protocol.GrantID]bool{}
	for _, g := range given {
		here[g.ID] = true
		_, known := b.grants[g.ID]
		switch {
		case b.ended[g.ID]:
			if err := c.forgetGrant(ctx, g.ID); err != nil {
				return err
			}
		case !known && !asked[g.ID]:
			asked[g.ID] = true
			if _, err := n.ask(ctx, func(number uint32) protocol.Message {
				return &protocol.GrantPut{Request: number, Grant: g.signed}
			}); err != nil {
				return err
			}
		}
	}
	// The list of this machine decides: a right that is not on it was taken back while the server did not listen.
	for id, g := range b.grants {
		if g.Owner != b.own || here[id] {
			continue
		}
		if _, err := n.ask(ctx, func(number uint32) protocol.Message {
			return &protocol.GrantRevoke{Request: number, Grant: id}
		}); err != nil {
			return err
		}
	}
	return nil
}

// keepNames remembers the latest names of the contacts, and once the person of this machine.
func (c *Client) keepNames(ctx context.Context, b *book) error {
	type renamed struct {
		id     [32]byte
		member protocol.MemberID
		name   string
	}
	var news []renamed
	for id, known := range b.contacts {
		name := b.members[id].name
		if name == "" {
			name = b.machines[id].name
		}
		if name != "" && name != known.latest() {
			news = append(news, renamed{id, known.member, name})
		}
	}
	pin := c.relay.Member == protocol.MemberID{}
	if len(news) == 0 && !pin {
		return nil
	}
	if err := c.Store.Write(ctx, func(tx state.Tx) error {
		for _, r := range news {
			if err := remember(ctx, tx, r.id, r.member, r.name); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE relay SET member = ? WHERE member IS NULL", b.member[:])
		return err
	}); err != nil {
		return err
	}
	c.relay.Member = b.member // nobody else uses the relay while the connection lasts
	return nil
}
