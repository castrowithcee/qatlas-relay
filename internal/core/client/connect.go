package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Destination names a service of another machine. Person and Machine are each a name or a security code.
type Destination struct {
	Service string `json:"service"`
	Person  string `json:"person"`
	Machine string `json:"machine"`
}

// Service is a connection to a service of another machine. Its errors tell a person why it ended.
type Service struct{ *e2e.Conn }

func (s Service) Read(p []byte) (int, error) {
	n, err := s.Conn.Read(p)
	return n, broken(err)
}

func (s Service) Write(p []byte) (int, error) {
	n, err := s.Conn.Write(p)
	return n, broken(err)
}

// CloseWrite ends the direction to the service. The other one goes on.
func (s Service) CloseWrite() error { return broken(s.Conn.CloseWrite()) }

// Connect reaches the service that a right of this machine names. ctx bounds the connecting alone.
func (c *Client) Connect(ctx context.Context, d Destination) (Service, error) {
	return c.connectWith(ctx, d, func(protocol.GrantID) bool { return true })
}

// connectWith is Connect with those rights alone that usable says may be used.
func (c *Client) connectWith(ctx context.Context, d Destination, usable func(protocol.GrantID) bool) (Service, error) {
	b, target, err := c.find(ctx, d, usable)
	if err != nil {
		return Service{}, err
	}
	out, err := c.Reach(ctx, target, d.Service)
	if err != nil {
		return Service{}, err
	}
	// From now on another machine or person under the same name stands out.
	member := b.machines[target].member
	if err := c.Store.Write(ctx, func(tx state.Tx) error {
		if err := remember(ctx, tx, member, member, b.members[member].name); err != nil {
			return err
		}
		return remember(ctx, tx, target, member, b.machines[target].name)
	}); err != nil {
		_ = out.Close()
		return Service{}, err
	}
	return Service{out}, nil
}

// find returns the machine that d means, with the book that says so.
func (c *Client) find(ctx context.Context, d Destination, usable func(protocol.GrantID) bool) (*book, protocol.MachineID, error) {
	conn, b, err := c.look(ctx)
	switch {
	case err != nil:
		return nil, protocol.MachineID{}, err
	case conn == nil:
		return nil, protocol.MachineID{}, errOffline
	case !b.confirmed():
		return nil, protocol.MachineID{}, errUnconfirmed
	}
	target, err := b.destination(d, usable)
	return b, target, err
}

// Found is where a Destination leads: the person and the machine with their names and security codes.
type Found struct{ Person, Machine Party }

// Find looks d up without connecting, with the rights that are assigned to the user, or with all of them where user is
// empty.
func (c *Client) Find(ctx context.Context, user string, d Destination) (Found, error) {
	usable, err := c.usable(ctx, user)
	if err != nil {
		return Found{}, err
	}
	b, target, err := c.find(ctx, d, usable)
	if err != nil {
		return Found{}, unassigned(user, d, err)
	}
	member := b.machines[target].member
	return Found{Person: b.person(member), Machine: b.machine(target, member)}, nil
}

// destination finds the machine that d means among those that gave this one a usable right to the service.
func (b *book) destination(d Destination, usable func(protocol.GrantID) bool) (protocol.MachineID, error) {
	var found []protocol.MachineID
	var doubtful string
	for _, g := range b.grants {
		member := b.machines[g.Owner].member
		if !usable(g.ID) || g.Owner == b.own || g.Service != d.Service || member == (protocol.MemberID{}) || slices.Contains(found, g.Owner) {
			continue
		}
		person, sure := b.person(member).is(d.Person)
		machine, certain := b.machine(g.Owner, member).is(d.Machine)
		if !person || !machine {
			continue
		}
		found = append(found, g.Owner)
		if !sure {
			doubtful = d.Person
		} else if !certain {
			doubtful = d.Machine
		}
	}
	switch {
	case len(found) == 0:
		return protocol.MachineID{}, &core.Error{Code: output.CodeNotFound,
			Message:  fmt.Sprintf("this machine has no right to a service %q of %q on %q", d.Service, d.Person, d.Machine),
			NextStep: "See the rights with: qrelay right list"}
	case len(found) > 1:
		return protocol.MachineID{}, &core.Error{Code: output.CodeInvalidRequest, Message: "more than one machine with this service goes by these names",
			NextStep: "Use the security codes instead. They are in: qrelay --output json right list"}
	case doubtful != "":
		return protocol.MachineID{}, &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("somebody or something else was known as %q before, so the name does not tell who this is", doubtful),
			NextStep: "Compare the security code over another channel and keep that with: qrelay right compared CODE"}
	}
	return found[0], nil
}

// is reports whether text names p, and whether that leaves no doubt: a name that another one had before does.
func (p Party) is(text string) (named, sure bool) {
	if protocol.SameCode(p.Code, text) {
		return true, true
	}
	return p.Name != "" && p.Name == strings.TrimSpace(text), !p.Suspicious
}

// broken words why a connection to a service ended before its time.
func broken(err error) error {
	var rejected *handshake.RejectedError
	var cut *mux.Error
	switch {
	case err == nil || err == io.EOF || err == io.ErrClosedPipe:
		return err
	case errors.As(err, &rejected):
		return rejection(rejected.Reject.Code)
	case errors.As(err, &cut) && cut.Link:
		return &core.Error{Code: output.CodeUnreachable, Message: "this machine lost the connection to its relay", NextStep: "See why with: qrelay status"}
	case errors.As(err, &cut) && cut.Code == protocol.CodeOffline:
		return &core.Error{Code: output.CodeUnreachable, Message: "the machine with the service lost the connection to the relay", NextStep: "Try again when it is back."}
	}
	return &core.Error{Code: output.CodeUnreachable, Message: "the connection to the service broke off: " + err.Error(), NextStep: "Try again."}
}

// rejection words the answer of the machine with the service, which decides after the server.
func rejection(code protocol.Code) error {
	switch code {
	case protocol.CodeRefused:
		return &core.Error{Code: output.CodeNotFound, Message: "the machine does not share this service with you any more", NextStep: "Ask its owner."}
	case protocol.CodeUnreachable:
		return &core.Error{Code: output.CodeUnreachable, Message: "the machine answers, but its service does not", NextStep: "Ask its owner to start the service."}
	}
	return &core.Error{Code: output.CodeUnreachable, Message: "the machine turned the connection away: " + code.String(), NextStep: "Try again later."}
}
