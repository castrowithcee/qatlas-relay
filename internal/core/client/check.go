package client

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

var errNoResult = &core.Error{Code: output.CodeUnreachable, Message: "the machine did not answer the check in time",
	NextStep: "Try again later."}

// Check asks whether the service that a right of this machine names takes connections. An error says what Connect would
// say, such as that there is no right. The check ends after protocol.CheckTimeout at the latest.
func (c *Client) Check(ctx context.Context, d Destination) (core.Check, error) {
	return c.CheckAs(ctx, "", d)
}

// CheckAs is Check with the rights that are assigned to the user with the ID user, or with all of them where user is
// empty. It tells nothing about others.
func (c *Client) CheckAs(ctx context.Context, user string, d Destination) (core.Check, error) {
	bounded, cancel := context.WithTimeout(ctx, c.checkTimeout)
	defer cancel()
	usable, err := c.usable(bounded, user)
	if err != nil {
		return core.Check{}, err
	}
	_, target, err := c.find(bounded, d, usable)
	switch {
	case errors.Is(err, errOffline):
		return core.Check{State: core.ClientOffline}, nil
	case err != nil:
		return core.Check{}, unassigned(user, d, err)
	}
	out, err := c.probe(bounded, user, d, target)
	switch {
	case ctx.Err() != nil:
		return core.Check{}, ctx.Err()
	case bounded.Err() != nil:
		return core.Check{}, errNoResult
	}
	return out, err
}

// probe asks the machine target through the relay. Only a refusal on the way counts as a right that user misses, as for
// Connect; what the machine itself says comes after that.
func (c *Client) probe(ctx context.Context, user string, d Destination, target protocol.MachineID) (core.Check, error) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	switch {
	case conn == nil:
		return core.Check{State: core.ClientOffline}, nil
	case conn.version < protocol.CheckVersion:
		return core.Check{State: core.NotCheckable, Update: core.UpdateServer}, nil
	}
	out, err := c.reach(ctx, protocol.KindCheck, target, d.Service)
	if err != nil {
		result, err := stopped(err)
		return result, unassigned(user, d, err)
	}
	defer out.Close()
	defer context.AfterFunc(ctx, func() { _ = out.Close() })()
	code, err := out.Result()
	if err != nil {
		return stopped(err)
	}
	_ = out.CloseWrite() // the answer is here, whether the end arrives or not
	switch code {
	case 0:
		return core.Check{State: core.Reachable}, nil
	case protocol.CodeUnreachable:
		return core.Check{State: core.NoAnswer}, nil
	}
	return core.Check{}, rejection(code)
}

// stopped tells a result apart from a failure where a check did not get through to its answer.
func stopped(err error) (core.Check, error) {
	var cut *mux.Error
	switch {
	case !errors.As(err, &cut):
	case cut.Link:
		return core.Check{State: core.ClientOffline}, nil
	case cut.Code == protocol.CodeOffline:
		return core.Check{State: core.MachineOffline}, nil
	case cut.Code == protocol.CodeUnsupported:
		return core.Check{State: core.NotCheckable, Update: core.UpdatePeer}, nil
	}
	return core.Check{}, unreached(err)
}
