package client

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// shortAccessID is how much of the ID of an access request is enough to name it.
const shortAccessID = 8

// AccessRequest is a request for a right to a service, as the server tells it. It proves nothing and opens nothing:
// only the codes of the persons say who they are.
type AccessRequest struct {
	ID      string `json:"id"`
	Service string `json:"service"` // text of the asking person, not necessarily the name of a share
	Reason  string `json:"reason"`
	// State is open, fulfilled, declined, withdrawn or expired.
	State string `json:"state"`
	// Incoming says that this person is the one asked.
	Incoming bool  `json:"incoming"`
	Asker    Party `json:"asker"`
	Asked    Party `json:"asked"`
	// For is who gets the right.
	For     Party     `json:"for"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
	// Ended is absent while the request is open.
	Ended *time.Time `json:"ended,omitempty"`
}

// AskRequest asks a person for a right to one of their services.
type AskRequest struct {
	// Person is whom to ask, and For who gets the right: the name, the security code or the contact text of somebody
	// this machine sees. An empty For means the own person.
	Person  string `json:"person"`
	For     string `json:"for,omitempty"`
	Service string `json:"service"`
	Reason  string `json:"reason,omitempty"`
}

// ConfirmRequest answers an access request with a right.
type ConfirmRequest struct {
	ID string `json:"id"` // or its beginning
	// Service is the share of this machine to give. The text of the request never chooses it.
	Service string `json:"service"`
	// For is the security code of who gets the right, as the person here saw it.
	For string `json:"for"`
}

var (
	// ErrServerNeedsUpdate reports a server whose protocol version has no access requests.
	ErrServerNeedsUpdate = &core.Error{Code: output.CodeInvalidRequest, Message: "the server of this relay needs an update for requests for access",
		NextStep: "Ask the operator to update the server."}
	// ErrOpenAlready reports a second open request for the same service, person and receiver.
	ErrOpenAlready = &core.Error{Code: output.CodeInvalidRequest, Message: "you asked this already, and the request is still open",
		NextStep: "Wait for the answer, or withdraw the request first."}
	// ErrTooManyRequests reports that the server takes no more requests from this person for now.
	ErrTooManyRequests = &core.Error{Code: output.CodeRateLimited, Message: "you made too many requests", NextStep: "Try again later."}

	errAccessRefused = &core.Error{Code: output.CodeInvalidRequest, Message: "the server refused the request",
		NextStep: "See the people with: qrelay right people"}
	errNotOpen = &core.Error{Code: output.CodeNotFound, Message: "there is no single open request with this ID that you can end this way",
		NextStep: "Look at the list of requests again."}
)

var accessStates = map[protocol.AccessState]string{protocol.AccessOpen: "open", protocol.AccessFulfilled: "fulfilled",
	protocol.AccessDeclined: "declined", protocol.AccessWithdrawn: "withdrawn", protocol.AccessExpired: "expired"}

// AccessRequests lists the requests that this person made or got, the oldest first. There are some only as long as
// this machine is connected.
func (c *Client) AccessRequests(ctx context.Context) ([]AccessRequest, error) {
	conn, b, err := c.look(ctx)
	if err != nil {
		return nil, err
	}
	if conn != nil && !conn.control.Has(&protocol.AccessAsk{}) {
		return nil, ErrServerNeedsUpdate
	}
	out := []AccessRequest{}
	for _, m := range b.access {
		out = append(out, b.accessRequest(m))
	}
	slices.SortFunc(out, func(x, y AccessRequest) int { return cmp.Or(x.Created.Compare(y.Created), strings.Compare(x.ID, y.ID)) })
	return out, nil
}

func (b *book) accessRequest(m protocol.AccessSeen) AccessRequest {
	who := func(p protocol.AccessPerson) Party {
		out := b.party(p.Member, p.Member, cmp.Or(b.members[p.Member].name, p.Name), p.Member.SecurityCode())
		out.Suspicious = out.Suspicious && p.Member != b.member
		return out
	}
	r := AccessRequest{ID: hex.EncodeToString(m.Access[:]), Service: m.Service, Reason: m.Reason, State: accessStates[m.State],
		Incoming: m.Asked.Member == b.member, Asker: who(m.Asker), Asked: who(m.Asked), For: who(m.For),
		Created: time.Unix(int64(m.Created), 0), Expires: time.Unix(int64(m.Expires), 0)}
	if m.Ended != 0 {
		ended := time.Unix(int64(m.Ended), 0)
		r.Ended = &ended
	}
	return r
}

// accessConnection is look for what needs a server that knows access requests.
func (c *Client) accessConnection(ctx context.Context) (*connection, *book, error) {
	conn, b, err := c.look(ctx)
	switch {
	case err != nil:
	case conn == nil:
		err = errOffline
	case !conn.control.Has(&protocol.AccessAsk{}):
		err = ErrServerNeedsUpdate
	case !b.confirmed():
		err = errUnconfirmed
	}
	return conn, b, err
}

// Ask asks a person for a right. If the answer of the server gets lost, only AccessRequests tells whether the request
// arrived.
func (c *Client) Ask(ctx context.Context, r AskRequest) (AccessRequest, error) {
	conn, b, err := c.accessConnection(ctx)
	if err != nil {
		return AccessRequest{}, err
	}
	m := protocol.AccessAsk{Request: 1, For: b.member, Service: r.Service, Reason: r.Reason} // Request only for the check
	if m.Asked, _, err = b.recipient(GiveRequest{Person: r.Person}); err != nil {
		return AccessRequest{}, err
	}
	if r.For != "" {
		if m.For, _, err = b.recipient(GiveRequest{Person: r.For}); err != nil {
			return AccessRequest{}, err
		}
	}
	_, _ = rand.Read(m.Access[:]) // never fails
	if _, err := protocol.Encode(&m); err != nil {
		return AccessRequest{}, &core.Error{Code: output.CodeUsage, Message: "the service or the reason is too long, empty or not printable",
			NextStep: "Use a short name for the service and a short reason."}
	}
	answer, lost := conn.ask(ctx, func(number uint32) protocol.Message { m.Request = number; return &m })
	if failed, ok := answer.(*protocol.Failed); ok {
		return AccessRequest{}, accessFailure(failed.Code)
	}
	if lost == nil {
		conn.until(ctx, c, func() bool { _, ok := conn.view.access[m.Access]; return ok })
	}
	_, b, err = c.look(context.WithoutCancel(ctx))
	if err != nil {
		return AccessRequest{}, err
	}
	if seen, ok := b.access[m.Access]; ok {
		return b.accessRequest(seen), nil
	}
	id := hex.EncodeToString(m.Access[:])
	if lost != nil {
		return AccessRequest{}, &core.Error{Code: output.CodeUnreachable,
			Message:  "the server did not answer, so the request " + id[:shortAccessID] + " may or may not have arrived",
			NextStep: "Once connected again, the list of requests shows whether it did."}
	}
	return AccessRequest{ID: id, Service: r.Service, Reason: r.Reason, State: accessStates[protocol.AccessOpen]}, nil
}

func accessFailure(code protocol.Code) error {
	switch code {
	case protocol.CodeOpenAlready:
		return ErrOpenAlready
	case protocol.CodeSlowDown:
		return ErrTooManyRequests
	case protocol.CodeRefused:
		return errAccessRefused
	}
	return &core.Error{Code: output.CodeRuntime, Message: "the server could not do it: " + code.String(), NextStep: "Try again later."}
}

// findAccess returns the one request that id names.
func (c *Client) findAccess(ctx context.Context, id string) (*connection, *book, protocol.AccessSeen, error) {
	conn, b, err := c.accessConnection(ctx)
	if err != nil {
		return nil, nil, protocol.AccessSeen{}, err
	}
	var found []protocol.AccessSeen
	for _, m := range b.access {
		if len(id) >= shortAccessID && strings.HasPrefix(hex.EncodeToString(m.Access[:]), strings.ToLower(id)) {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		return nil, nil, protocol.AccessSeen{}, errNotOpen
	}
	return conn, b, found[0], nil
}

// Decline ends an open request that asks this person, without a right.
func (c *Client) Decline(ctx context.Context, id string) error {
	return c.endOwn(ctx, id, protocol.AccessDeclined)
}

// Withdraw ends an open request that this person made.
func (c *Client) Withdraw(ctx context.Context, id string) error {
	return c.endOwn(ctx, id, protocol.AccessWithdrawn)
}

func (c *Client) endOwn(ctx context.Context, id string, state protocol.AccessState) error {
	c.answering.Lock()
	defer c.answering.Unlock()
	conn, b, m, err := c.findAccess(ctx, id)
	if err != nil {
		return err
	}
	own := m.Asked.Member
	if state == protocol.AccessWithdrawn {
		own = m.Asker.Member
	}
	if own != b.member || m.State != protocol.AccessOpen {
		return errNotOpen
	}
	return c.end(ctx, conn, m.Access, state)
}

func (c *Client) end(ctx context.Context, conn *connection, id protocol.AccessID, state protocol.AccessState) error {
	answer, err := conn.ask(ctx, func(number uint32) protocol.Message {
		return &protocol.AccessEnd{Request: number, Access: id, State: state}
	})
	if failed, ok := answer.(*protocol.Failed); ok {
		return accessFailure(failed.Code)
	}
	if err != nil {
		return &core.Error{Code: output.CodeUnreachable, Message: "the server did not answer",
			NextStep: "Once connected again, the list of requests shows where it stands."}
	}
	conn.until(ctx, c, func() bool { return conn.view.access[id].State != protocol.AccessOpen })
	return nil
}

// ConfirmAccess gives who an open request names a right to a share of this machine, and reports the request as
// fulfilled. Repeating it after a lost report makes no second right.
func (c *Client) ConfirmAccess(ctx context.Context, r ConfirmRequest) (Right, error) {
	// One at a time, so two confirmations do not both find no right and give one each.
	c.answering.Lock()
	defer c.answering.Unlock()
	conn, b, m, err := c.findAccess(ctx, r.ID)
	if err != nil {
		return Right{}, err
	}
	if m.Asked.Member != b.member || m.State != protocol.AccessOpen && m.State != protocol.AccessFulfilled {
		return Right{}, errNotOpen
	}
	if !protocol.SameCode(m.For.Member.SecurityCode(), r.For) {
		return Right{}, &core.Error{Code: output.CodeInvalidRequest, Message: "the request is for somebody with another security code",
			NextStep: "Look at the request again and compare the code."}
	}
	if err := c.checkShared(ctx, r.Service); err != nil {
		return Right{}, err
	}
	right, given, err := c.givenAlready(ctx, b, r.Service, m.For.Member)
	switch {
	case err != nil:
		return Right{}, err
	case m.State == protocol.AccessFulfilled && given:
		return right, nil
	case m.State == protocol.AccessFulfilled:
		return Right{}, errNotOpen
	case !given:
		if right, err = c.Give(ctx, GiveRequest{Service: r.Service, Person: m.For.Member.SecurityCode()}); err != nil {
			return Right{}, err
		}
	}
	if err := c.end(ctx, conn, m.Access, protocol.AccessFulfilled); err != nil {
		return right, &core.Error{Code: worded(err).Code,
			Message:  "the right was given, but the request could not be reported as fulfilled: " + worded(err).Message,
			NextStep: "Confirm it again to report it. If the request ended meanwhile, take the right back with: qrelay right revoke " + right.ID[:shortAccessID]}
	}
	return right, nil
}

func worded(err error) *core.Error {
	if e, ok := errors.AsType[*core.Error](err); ok {
		return e
	}
	return &core.Error{Code: output.CodeRuntime, Message: err.Error()}
}

// givenAlready returns the right for all machines of the person that this machine keeps for the service.
func (c *Client) givenAlready(ctx context.Context, b *book, service string, member protocol.MemberID) (Right, bool, error) {
	given, err := c.given(ctx, "service = ? AND member = ?", service, member[:])
	if err != nil {
		return Right{}, false, err
	}
	for _, g := range given {
		if g.Machine == (protocol.MachineID{}) && !b.ended[g.ID] {
			return b.givenRight(g.Grant), true, nil
		}
	}
	return Right{}, false, nil
}
