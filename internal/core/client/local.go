package client

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// LocalUser is a user of this machine who may use a right through a client that serves several users.
type LocalUser struct {
	// ID is what the system knows the user by; the assignment is for it, whatever the name is by now.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Join is the command that lets the user reach the client at all, and empty for one who can.
	Join string `json:"join,omitempty"`
}

// Assign lets the user with the ID user connect with the received right that id names, which may be the beginning of
// its ID. A right that its owner gives again is another one, for which nobody is assigned.
func (c *Client) Assign(ctx context.Context, id, user string) error {
	conn, b, err := c.look(ctx)
	switch {
	case err != nil:
		return err
	case conn == nil:
		return errOffline
	}
	var found []protocol.GrantID
	for _, g := range b.grants {
		if g.Owner != b.own && g.ID.Matches(id) {
			found = append(found, g.ID)
		}
	}
	if len(found) != 1 {
		return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("this machine has no single right with the ID %q from others", id),
			NextStep: "See the rights with: qrelay right list"}
	}
	return c.Store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO local_users (grant_id, user_id) VALUES (?, ?)", found[0][:], user)
		return err
	})
}

// Unassign ends what Assign allowed, also without a connection. Connections that are open go on.
func (c *Client) Unassign(ctx context.Context, id, user string) error {
	assigned, err := c.assigned(ctx)
	if err != nil {
		return err
	}
	var found []protocol.GrantID
	for grant, users := range assigned {
		if grant.Matches(id) && slices.Contains(users, user) {
			found = append(found, grant)
		}
	}
	if len(found) != 1 {
		return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("the user has no single right with the ID %q", id),
			NextStep: "See the rights with: qrelay right list"}
	}
	return c.Store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM local_users WHERE grant_id = ? AND user_id = ?", found[0][:], user)
		return err
	})
}

// assigned returns the IDs of the users who may connect with each right.
func (c *Client) assigned(ctx context.Context) (map[protocol.GrantID][]string, error) {
	rows, err := c.Store.SQL().QueryContext(ctx, "SELECT grant_id, user_id FROM local_users ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[protocol.GrantID][]string{}
	for rows.Next() {
		var b []byte
		var user string
		if err := rows.Scan(&b, &user); err != nil {
			return nil, err
		}
		var id protocol.GrantID
		copy(id[:], b)
		out[id] = append(out[id], user)
	}
	return out, rows.Err()
}

// ConnectAs is Connect for a user who does not manage this client, with the ID user. It knows only the rights that are
// assigned to the user, and tells nothing about others.
func (c *Client) ConnectAs(ctx context.Context, user string, d Destination) (Service, error) {
	usable, err := c.usable(ctx, user)
	if err != nil {
		return Service{}, err
	}
	s, err := c.connectWith(ctx, d, usable)
	return s, unassigned(user, d, err)
}

// usable returns which rights the user may use, or all of them where user is empty.
func (c *Client) usable(ctx context.Context, user string) (func(protocol.GrantID) bool, error) {
	if user == "" {
		return func(protocol.GrantID) bool { return true }, nil
	}
	assigned, err := c.assigned(ctx)
	return func(id protocol.GrantID) bool { return slices.Contains(assigned[id], user) }, err
}

// unassigned words the error of a user who has no usable right to d.
func unassigned(user string, d Destination, err error) error {
	if refused, ok := errors.AsType[*core.Error](err); user == "" || !ok || refused.Code != output.CodeNotFound {
		return err
	}
	return &core.Error{Code: output.CodePermission,
		Message:  fmt.Sprintf("your user may not use a service %q of %q on %q through this client", d.Service, d.Person, d.Machine),
		NextStep: "Ask whoever manages this client to assign the right to your user."}
}
