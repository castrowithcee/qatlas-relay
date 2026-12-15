package client

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Machine is a machine of the person this one belongs to.
type Machine struct {
	Name string `json:"name"`
	Code string `json:"code"` // security code
	This bool   `json:"this"`
	// Waiting is a machine that says it belongs to the person, which nobody confirmed yet.
	Waiting bool `json:"waiting"`
	Online  bool `json:"online"`
}

// person is what the server told about the person of this machine. Which machines belong to it follows from their
// proofs alone.
type person struct {
	own      protocol.PublicKey
	id       protocol.MemberID
	root     protocol.PublicKey
	machines map[protocol.MachineID]personMachine
}

type personMachine struct {
	key protocol.PublicKey
	Machine
}

func (p *person) take(m protocol.Message) {
	switch m := m.(type) {
	case *protocol.MemberSeen:
		if m.Root.Member() == p.id {
			p.root = m.Root
		}
	case *protocol.MachineSeen:
		proof := protocol.MemberProof{Root: p.root, Links: m.Links}
		if member, err := proof.Verify(m.Key); err == nil && member == p.id {
			p.put(m.Key, Machine{Name: m.Name, Online: m.Online})
		}
	case *protocol.EndorseRequest:
		p.put(m.Machine, Machine{Name: m.Name, Waiting: true})
	case *protocol.MachineGone:
		delete(p.machines, m.Machine)
	}
}

func (p *person) put(key protocol.PublicKey, m Machine) {
	id := key.Machine()
	m.Code, m.This = id.SecurityCode(), key == p.own
	p.machines[id] = personMachine{key, m}
}

// confirmed reports whether this machine itself is proven to belong to the person.
func (p *person) confirmed() bool {
	m, ok := p.machines[p.own.Machine()]
	return ok && !m.Waiting
}

// show brings the part of a status about the person up to date.
func (p *person) show(s *Status) {
	s.Unconfirmed, s.Machines = !p.confirmed(), nil
	for _, m := range p.machines {
		s.Machines = append(s.Machines, m.Machine)
	}
	slices.SortFunc(s.Machines, func(a, b Machine) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Code, b.Code))
	})
}

// greeting is what a server says first to an admitted machine.
type greeting struct {
	control *link.Control
	welcome *protocol.Welcome
	person  person
	view    view
}

// greet opens the control stream of a login and reads the state the server starts with.
func greet(session *mux.Session, own protocol.PublicKey) (greeting, error) {
	stream, err := session.Open(protocol.KindControl, nil)
	if err != nil {
		return greeting{}, err
	}
	g := greeting{control: link.NewControl(stream)}
	m, err := g.control.Read()
	if err != nil {
		return g, err
	}
	var ok bool
	if g.welcome, ok = m.(*protocol.Welcome); !ok {
		return g, fmt.Errorf("%w: expected welcome", protocol.ErrMalformed)
	}
	g.person = person{own: own, id: g.welcome.Member, machines: map[protocol.MachineID]personMachine{}}
	g.view = newView(own.Machine(), g.welcome.Member)
	g.view.take(g.welcome)
	for {
		m, err := g.control.Read()
		if err != nil {
			return g, err
		}
		if _, ok := m.(*protocol.Synced); ok {
			return g, nil
		}
		g.person.take(m)
		g.view.take(m)
	}
}

// connection is that of a client that is logged in. The client guards person, view and told.
type connection struct {
	session *mux.Session
	control *link.Control
	person  person
	view    view
	told    chan struct{} // closed and replaced with every news of the server
	changed chan struct{} // holds an entry while followRights has to look again

	mu   sync.Mutex
	last uint32
	open map[uint32]chan protocol.Message // the requests without an answer
}

// ask sends a request and waits for the answer.
func (n *connection) ask(ctx context.Context, request func(number uint32) protocol.Message) (protocol.Message, error) {
	answer := make(chan protocol.Message, 1)
	n.mu.Lock()
	n.last++
	number := n.last
	n.open[number] = answer
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.open, number)
	}()
	if err := n.control.Write(request(number)); err != nil {
		return nil, err
	}
	select {
	case m := <-answer:
		return m, nil
	case <-n.session.Done():
		return nil, n.session.Err()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (n *connection) answer(number uint32, m protocol.Message) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if answer := n.open[number]; answer != nil {
		answer <- m
		delete(n.open, number)
	}
}

// Confirm states that the waiting machine with the security code belongs to the person of this machine. The person has
// compared the code with the one that machine shows.
func (c *Client) Confirm(ctx context.Context, code string) error {
	n, member, machine, err := c.waiting(code)
	if err != nil {
		return err
	}
	signed, err := protocol.SignEndorsement(protocol.Endorsement{Member: member, Signer: c.key.Public().Machine(),
		Machine: machine, Created: uint64(time.Now().Unix())}, c.key)
	if err != nil {
		return err
	}
	return settled(n.ask(ctx, func(number uint32) protocol.Message {
		return &protocol.Endorse{Request: number, Endorsement: signed}
	}))
}

// Reject removes the waiting machine with the security code from the relay.
func (c *Client) Reject(ctx context.Context, code string) error {
	n, _, machine, err := c.waiting(code)
	if err != nil {
		return err
	}
	return settled(n.ask(ctx, func(number uint32) protocol.Message {
		return &protocol.Leave{Request: number, Machine: machine.Machine()}
	}))
}

// waiting finds the waiting machine with the security code, and the connection to decide about it.
func (c *Client) waiting(code string) (*connection, protocol.MemberID, protocol.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil, protocol.MemberID{}, protocol.PublicKey{}, errOffline
	}
	for _, m := range c.conn.person.machines {
		if m.Waiting && plainCode(m.Code) == plainCode(code) {
			return c.conn, c.conn.person.id, m.key, nil
		}
	}
	return nil, protocol.MemberID{}, protocol.PublicKey{}, &core.Error{Code: output.CodeNotFound,
		Message:  "no machine with this code waits for you",
		NextStep: "Compare the code with the one the new machine shows. If no waiting machine has it, confirm none."}
}

// settled turns the answer to a request into an error, unless the server carried it out.
func settled(answer protocol.Message, err error) error {
	if f, ok := answer.(*protocol.Failed); ok {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "the server refused: " + f.Code.String(),
			NextStep: "See the machines with: qrelay machine list"}
	}
	return err
}

// plainCode drops how people write a security code.
func plainCode(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
}
