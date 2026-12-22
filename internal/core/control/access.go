package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
)

// Requests to the client about requests for access to a service.
const (
	OpAccess         Operation = "access"          // returns []client.AccessRequest
	OpAccessAsk      Operation = "access.ask"      // takes a client.AskRequest and returns a client.AccessRequest
	OpAccessConfirm  Operation = "access.confirm"  // takes a client.ConfirmRequest and returns a client.Right
	OpAccessDecline  Operation = "access.decline"  // takes the ID of one or its beginning, like OpAccessWithdraw
	OpAccessWithdraw Operation = "access.withdraw" //
)

// AccessRequests lists the requests that the person of the client made or got.
func AccessRequests(ctx context.Context, dial Dialer) ([]client.AccessRequest, error) {
	var list []client.AccessRequest
	err := Call(ctx, dial, OpAccess, nil, &list)
	return list, err
}

// Ask asks a person for a right to one of their services.
func Ask(ctx context.Context, dial Dialer, r client.AskRequest) (client.AccessRequest, error) {
	var out client.AccessRequest
	err := Call(ctx, dial, OpAccessAsk, r, &out)
	return out, err
}

// ConfirmAccess answers a request with a right.
func ConfirmAccess(ctx context.Context, dial Dialer, r client.ConfirmRequest) (client.Right, error) {
	var out client.Right
	err := Call(ctx, dial, OpAccessConfirm, r, &out)
	return out, err
}

// DeclineAccess answers a request without a right.
func DeclineAccess(ctx context.Context, dial Dialer, id string) error {
	return Call(ctx, dial, OpAccessDecline, id, new(any))
}

// WithdrawAccess takes back a request that the person of the client made.
func WithdrawAccess(ctx context.Context, dial Dialer, id string) error {
	return Call(ctx, dial, OpAccessWithdraw, id, new(any))
}
