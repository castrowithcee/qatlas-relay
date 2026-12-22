package client

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// introduction bounds how long Give waits for the server to say who got the right.
const introduction = 3 * time.Second

// Right lets a person reach a service.
type Right struct {
	ID      string `json:"id"`
	Service string `json:"service"`
	// Person is the other side: who has a right that this machine gave, or who gave the right.
	Person Party `json:"person"`
	// Machine is the one that shares the service of a received right, or the only one of Person that a given right is
	// good for; nil for all of them.
	Machine *Party `json:"machine"`
	// Unknown says that the server does not know or accept a given right, so nobody can use it. Without a connection
	// nothing tells that.
	Unknown bool      `json:"unknown"`
	Since   time.Time `json:"since"`
	// LocalUsers may use a received right without managing the client.
	LocalUsers []LocalUser `json:"local_users,omitempty"`
}

// Rights are those that this machine gave and those that it has.
type Rights struct {
	// Contact is the text that others need to give this person a right, and Code the security code of the person.
	// Both are empty without a connection and while this machine is not confirmed.
	Contact  string  `json:"contact,omitempty"`
	Code     string  `json:"code,omitempty"`
	Given    []Right `json:"given"`
	Received []Right `json:"received"`
	// People are the others whom this machine sees, and Groups those to choose several of them from. Both are empty
	// without a connection.
	People []Person `json:"people"`
	Groups []Group  `json:"groups"`
}

// GiveRequest says who may reach a service of this machine.
type GiveRequest struct {
	Service string `json:"service"`
	// Person is a contact text, or the name or the security code of somebody this machine sees already.
	Person string `json:"person"`
	// Only limits the right to one machine: the one with the name or security code Machine, or without that the one
	// that showed the contact text.
	Only    bool   `json:"only"`
	Machine string `json:"machine,omitempty"`
}

var (
	errOffline = &core.Error{Code: output.CodeUnreachable, Message: "this machine is not connected to its relay",
		NextStep: "See why with: qrelay status"}
	errUnconfirmed = &core.Error{Code: output.CodeInvalidRequest, Message: "this machine waits until you confirm it on another one of yours",
		NextStep: "See how with: qrelay machine list"}
)

// storedGrant is a right that this machine gave.
type storedGrant struct {
	protocol.Grant
	signed protocol.Signed
}

// given returns the rights this machine gave that meet condition, the oldest first.
func (c *Client) given(ctx context.Context, condition string, args ...any) ([]storedGrant, error) {
	rows, err := c.Store.SQL().QueryContext(ctx, "SELECT body, signature FROM grants WHERE "+condition+" ORDER BY rowid", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedGrant
	for rows.Next() {
		var g storedGrant
		if err := rows.Scan(&g.signed.Body, &g.signed.Signature); err != nil {
			return nil, err
		}
		if g.Grant, err = protocol.OpenGrant(g.signed, c.key.Public()); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (c *Client) forgetGrant(ctx context.Context, id protocol.GrantID) error {
	return c.Store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM grants WHERE id = ?", id[:])
		return err
	})
}

// look returns what this machine knows, and its connection or nil.
func (c *Client) look(ctx context.Context) (*connection, *book, error) {
	known, err := loadContacts(ctx, c.Store)
	if err != nil {
		return nil, nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b := &book{view: newView(c.key.Public().Machine(), protocol.MemberID{}), contacts: known}
	if c.conn != nil {
		b.view = c.conn.view.clone()
	}
	return c.conn, b, nil
}

// confirmed reports whether the machine that has the view is proven to belong to its person.
func (v *view) confirmed() bool {
	return v.machines[v.own].member == v.member && v.member != protocol.MemberID{}
}

// Proof shows whose machine this one is; it is empty as long as nobody confirmed that.
func (c *Client) Proof() protocol.MemberProof {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.conn.view.confirmed() {
		return protocol.MemberProof{}
	}
	return c.conn.view.machines[c.conn.view.own].proof
}

// Rights lists the rights this machine gave and has. It has some only as long as it is connected.
func (c *Client) Rights(ctx context.Context) (Rights, error) {
	given, err := c.given(ctx, "true")
	if err != nil {
		return Rights{}, err
	}
	_, b, err := c.look(ctx)
	if err != nil {
		return Rights{}, err
	}
	assigned, err := c.assigned(ctx)
	if err != nil {
		return Rights{}, err
	}
	out := Rights{Given: []Right{}, Received: []Right{}, People: b.people(), Groups: b.choices()}
	if b.confirmed() {
		out.Contact, out.Code = protocol.Contact{Member: b.member, Machine: b.own}.Encode(), b.member.SecurityCode()
	}
	for _, g := range given {
		out.Given = append(out.Given, b.givenRight(g.Grant))
	}
	for _, g := range b.grants {
		if g.Owner == b.own {
			continue
		}
		member := b.machines[g.Owner].member
		if member == (protocol.MemberID{}) {
			continue // nothing proves whose machine it is
		}
		machine := b.machine(g.Owner, member)
		right := Right{ID: g.ID.String(), Service: g.Service, Person: b.person(member), Machine: &machine, Since: since(g)}
		for _, id := range assigned[g.ID] {
			right.LocalUsers = append(right.LocalUsers, LocalUser{ID: id, Name: id})
		}
		out.Received = append(out.Received, right)
	}
	for _, list := range [][]Right{out.Given, out.Received} {
		slices.SortStableFunc(list, func(a, b Right) int {
			return cmp.Or(strings.Compare(a.Service, b.Service), strings.Compare(a.Person.Name, b.Person.Name), strings.Compare(a.ID, b.ID))
		})
	}
	return out, nil
}

func since(g protocol.Grant) time.Time { return time.Unix(int64(g.Created), 0) }

func (b *book) givenRight(g protocol.Grant) Right {
	_, known := b.grants[g.ID]
	r := Right{ID: g.ID.String(), Service: g.Service, Person: b.person(g.Member), Unknown: b.confirmed() && !known, Since: since(g)}
	if g.Machine != (protocol.MachineID{}) {
		machine := b.machine(g.Machine, g.Member)
		r.Machine = &machine
	}
	return r
}

// Give lets a person reach a service that this machine shares. Giving the same right again changes nothing.
func (c *Client) Give(ctx context.Context, r GiveRequest) (Right, error) {
	if err := c.checkShared(ctx, r.Service); err != nil {
		return Right{}, err
	}
	conn, b, err := c.look(ctx)
	switch {
	case err != nil:
		return Right{}, err
	case conn == nil:
		return Right{}, errOffline
	case !b.confirmed():
		return Right{}, errUnconfirmed
	}
	g := protocol.Grant{Owner: b.own, Service: r.Service, Created: uint64(time.Now().Unix())}
	if g.Member, g.Machine, err = b.recipient(r); err != nil {
		return Right{}, err
	}
	old, err := c.sameAs(ctx, b, g)
	if err != nil {
		return Right{}, err
	}
	if old != nil {
		return b.givenRight(*old), nil
	}
	_, _ = rand.Read(g.ID[:]) // never fails
	if err := c.put(ctx, conn, b, g); err != nil {
		return Right{}, err
	}
	conn.await(ctx, c, g)
	if _, b, err = c.look(ctx); err != nil {
		return Right{}, err
	}
	return b.givenRight(g), nil
}

func (c *Client) checkShared(ctx context.Context, service string) error {
	names, err := shares.Names(ctx, c.Store)
	if err == nil && !slices.Contains(names, service) {
		err = &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no service is shared as %q", service),
			NextStep: "See the shared services with: qrelay share list"}
	}
	return err
}

// sameAs returns the right like g that this machine gave already and the server knows, or nil if there is room for g.
func (c *Client) sameAs(ctx context.Context, b *book, g protocol.Grant) (*protocol.Grant, error) {
	given, err := c.given(ctx, "true")
	if err != nil {
		return nil, err
	}
	for _, old := range given {
		if _, known := b.grants[old.ID]; known && old.Service == g.Service && old.Member == g.Member && old.Machine == g.Machine {
			return &old.Grant, nil
		}
	}
	if len(given) >= protocol.MaxGrants {
		return nil, &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("this machine gives %d rights already, the most it can", len(given)),
			NextStep: "Take one back first."}
	}
	return nil, nil
}

// put keeps a right and hands it to the server. One that the server does not take is forgotten again; should it have
// arrived nevertheless, reconcile takes it back.
func (c *Client) put(ctx context.Context, conn *connection, b *book, g protocol.Grant) error {
	signed, err := protocol.SignGrant(g, c.key)
	if err != nil {
		return err
	}
	if err := c.Store.Write(ctx, func(tx state.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO grants (id, service, member, body, signature) VALUES (?, ?, ?, ?, ?)",
			g.ID[:], g.Service, g.Member[:], signed.Body, signed.Signature); err != nil {
			return err
		}
		if g.Machine != (protocol.MachineID{}) {
			if err := remember(ctx, tx, g.Machine, g.Member, b.machines[g.Machine].name); err != nil {
				return err
			}
		}
		return remember(ctx, tx, g.Member, g.Member, b.members[g.Member].name)
	}); err != nil {
		return err
	}
	answer, err := conn.ask(ctx, func(number uint32) protocol.Message { return &protocol.GrantPut{Request: number, Grant: signed} })
	failed, refused := answer.(*protocol.Failed)
	if err == nil && !refused {
		return nil
	}
	if err := c.forgetGrant(context.WithoutCancel(ctx), g.ID); err != nil {
		return err
	}
	switch {
	case err != nil:
		return &core.Error{Code: output.CodeUnreachable, Message: "the server did not answer, so nobody got the right",
			NextStep: "Check the connection with: qrelay status"}
	case failed.Code == protocol.CodeRefused:
		return &core.Error{Code: output.CodeNotFound, Message: "the server does not accept this right: the person or the machine is not in this relay",
			NextStep: "Ask the person for a new contact text. It comes from: qrelay contact"}
	}
	return &core.Error{Code: output.CodeRuntime, Message: "the server could not keep the right: " + failed.Code.String(), NextStep: "Try again later."}
}

// await waits a little until the server has shown the right and who has it, which comes in several messages.
func (n *connection) await(ctx context.Context, c *Client, g protocol.Grant) {
	n.until(ctx, c, func() bool {
		_, grant := n.view.grants[g.ID]
		_, person := n.view.members[g.Member]
		_, machine := n.view.machines[g.Machine]
		return grant && person && (machine || g.Machine == (protocol.MachineID{}))
	})
}

// until waits a little until the news of the server make done true, which is called with c.mu held.
func (n *connection) until(ctx context.Context, c *Client, done func() bool) {
	limit := time.NewTimer(introduction)
	defer limit.Stop()
	for {
		c.mu.Lock()
		ok, told := done(), n.told
		c.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-told:
		case <-limit.C:
			return
		case <-n.session.Done():
			return
		case <-ctx.Done():
			return
		}
	}
}

// recipient finds whom r means. A name that somebody else had before is not enough, because names are the word of the
// server.
func (b *book) recipient(r GiveRequest) (protocol.MemberID, protocol.MachineID, error) {
	if protocol.IsContact(r.Person) {
		contact, err := protocol.ParseContact(r.Person)
		if err != nil {
			return contact.Member, contact.Machine, &core.Error{Code: output.CodeUsage, Message: "this contact text is incomplete or changed",
				NextStep: "Copy the whole text again."}
		}
		if !r.Only {
			return contact.Member, protocol.MachineID{}, nil
		}
		if r.Machine == "" {
			return contact.Member, contact.Machine, nil
		}
		machine, err := b.findMachine(contact.Member, r.Machine)
		return contact.Member, machine, err
	}
	member, err := b.findMember(r.Person)
	if err != nil || !r.Only {
		return member, protocol.MachineID{}, err
	}
	machine, err := b.findMachine(member, r.Machine)
	return member, machine, err
}

func (b *book) findMember(text string) (protocol.MemberID, error) {
	var named []protocol.MemberID
	for id, m := range b.members {
		if protocol.SameCode(id.SecurityCode(), text) {
			return id, nil
		}
		if m.name == strings.TrimSpace(text) {
			named = append(named, id)
		}
	}
	switch {
	case len(named) == 0:
		return protocol.MemberID{}, &core.Error{Code: output.CodeNotFound, Message: "this machine knows nobody by this name or code",
			NextStep: "Ask the person for a contact text, which comes from: qrelay contact"}
	case len(named) > 1 || b.person(named[0]).Suspicious:
		return protocol.MemberID{}, &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("more than one person was known as %q, so the name does not tell who this is", strings.TrimSpace(text)),
			NextStep: "Ask the person for the security code or a contact text and use that instead of the name."}
	}
	return named[0], nil
}

func (b *book) findMachine(member protocol.MemberID, text string) (protocol.MachineID, error) {
	var found []protocol.MachineID
	for id, m := range b.machines {
		if m.member == member && (m.name == strings.TrimSpace(text) || protocol.SameCode(id.SecurityCode(), text)) {
			found = append(found, id)
		}
	}
	if len(found) == 1 && (!b.machine(found[0], member).Suspicious || protocol.SameCode(found[0].SecurityCode(), text)) {
		return found[0], nil
	}
	return protocol.MachineID{}, &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no single known machine of the person has the name or code %q", text),
		NextStep: "Use the security code of the machine, or the contact text it shows itself."}
}

// Revoke takes back the right that id names, which may be the beginning of its ID. It ends here at once; the server
// learns of it now or with the next connection.
func (c *Client) Revoke(ctx context.Context, id string) error {
	given, err := c.given(ctx, "true")
	if err != nil {
		return err
	}
	given = slices.DeleteFunc(given, func(g storedGrant) bool { return !g.ID.Matches(id) })
	if len(given) != 1 {
		return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("this machine gave no single right with the ID %q", id),
			NextStep: "See the rights with: qrelay right list"}
	}
	if err := c.forgetGrant(ctx, given[0].ID); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		c.conn.wake()
	}
	return nil
}

// Compared keeps that the person here compared a security code with the one that the other person, or a machine of
// theirs, shows.
func (c *Client) Compared(ctx context.Context, code string) (Party, error) {
	_, b, err := c.look(ctx)
	if err != nil {
		return Party{}, err
	}
	found := func(id [32]byte, member protocol.MemberID, p Party) (Party, error) {
		p.Compared, p.Suspicious = true, false
		return p, c.Store.Write(ctx, func(tx state.Tx) error {
			if err := remember(ctx, tx, id, member, p.Name); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, "UPDATE contacts SET compared = 1 WHERE id = ?", id[:])
			return err
		})
	}
	same := func(p Party) bool { return protocol.SameCode(p.Code, code) }
	for id := range b.members {
		if p := b.person(id); same(p) {
			return found(id, id, p)
		}
	}
	for id, m := range b.machines {
		if p := b.machine(id, m.member); same(p) {
			return found(id, m.member, p)
		}
	}
	for id, known := range b.contacts {
		if p := b.party(id, known.member, "", protocol.MemberID(id).SecurityCode()); same(p) {
			return found(id, known.member, p)
		}
	}
	return Party{}, &core.Error{Code: output.CodeNotFound, Message: "nobody this machine knows has this code",
		NextStep: "If the other side shows another code than this machine does, somebody is in between: take the right back and tell the operator."}
}

// Allow reports whether a machine may reach a service of this one. Only the rights that this machine gave and what the
// other client proved decide; the server can take a right away but not add one.
func (c *Client) Allow(ctx context.Context, peer e2e.Peer, service string) (bool, error) {
	given, err := c.given(ctx, "service = ? AND member = ?", service, peer.Member[:])
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last.removed[peer.Member] || c.last.removed[peer.Machine] {
		return false, nil
	}
	return slices.ContainsFunc(given, func(g storedGrant) bool {
		return !c.last.ended[g.ID] && g.Allows(peer.Member, peer.Machine, service)
	}), nil
}
