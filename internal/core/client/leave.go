package client

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Leave takes this machine out of its relay, or with person the person with all machines. A machine that the relay does
// not admit any more has left already. Forget then clears what this machine keeps.
func (c *Client) Leave(ctx context.Context, person bool) error {
	c.mu.Lock()
	conn, status := c.conn, c.status
	c.mu.Unlock()
	switch {
	case conn == nil && status.Problem != nil && (status.Problem.Reason == Gone || status.Problem.Reason == NotAdmitted):
		return nil
	case conn == nil:
		return &core.Error{Code: output.CodeUnreachable, Message: "this machine is not connected to its relay, which has to know that it leaves",
			NextStep: "Try again when it is. See why with: qrelay status"}
	case person && status.Unconfirmed:
		return errUnconfirmed
	}
	answer, err := conn.ask(ctx, func(number uint32) protocol.Message {
		if person {
			return &protocol.Leave{Request: number, Person: true}
		}
		return &protocol.Leave{Request: number, Machine: c.key.Public().Machine()}
	})
	// The server ends the connection of a machine that left, often before its answer arrives.
	var ended *mux.Error
	if errors.As(err, &ended) && ended.Remote && ended.Code == protocol.CodeRemoved {
		return nil
	}
	return settled(answer, err)
}

// Forget deletes all that the client keeps in store: its relay, its key, what it shares and whom it knows. No client may
// run on the store meanwhile. The next one makes a new key.
func Forget(ctx context.Context, store *state.Store) error {
	return store.Write(ctx, func(tx state.Tx) error {
		for _, table := range []string{"relay", "grants", "local_users", "shares", "ports", "contacts", "machine"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
				return err
			}
		}
		return nil
	})
}
