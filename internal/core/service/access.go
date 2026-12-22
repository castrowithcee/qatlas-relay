package service

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

// addAccessHandlers adds the requests about requests for access.
func addAccessHandlers(handlers control.Handlers, m *membership) {
	handlers[control.OpAccess] = func(ctx context.Context, _ json.RawMessage) (any, error) {
		if c := m.current(); c != nil {
			return c.AccessRequests(ctx)
		}
		return []client.AccessRequest{}, nil
	}
	ending := func(end func(*client.Client, context.Context, string) error) func(context.Context, json.RawMessage) (any, error) {
		return asking(m, func(c *client.Client, ctx context.Context, id string) (any, error) { return nil, end(c, ctx, id) })
	}
	handlers[control.OpAccessAsk] = asking(m, (*client.Client).Ask)
	handlers[control.OpAccessConfirm] = asking(m, (*client.Client).ConfirmAccess)
	handlers[control.OpAccessDecline] = ending((*client.Client).Decline)
	handlers[control.OpAccessWithdraw] = ending((*client.Client).Withdraw)
}
