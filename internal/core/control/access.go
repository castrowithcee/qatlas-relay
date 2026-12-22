package control

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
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

// ConfirmAccessSharing shares s under the name r.Service and confirms the request with it. Where that fails, the new
// share is taken back again, unless a right to it was given: that one holds and needs its share.
func ConfirmAccessSharing(ctx context.Context, dial Dialer, r client.ConfirmRequest, s shares.Share) (client.Right, error) {
	s.Name = r.Service
	before, err := Rights(ctx, dial)
	if err != nil {
		return client.Right{}, err
	}
	if _, err := ChangeShare(ctx, dial, OpAddShare, s); err != nil {
		return client.Right{}, err
	}
	right, err := ConfirmAccess(ctx, dial, r)
	if err == nil {
		return right, nil
	}
	ctx = context.WithoutCancel(ctx)
	after, undo := Rights(ctx, dial)
	if undo == nil {
		if slices.ContainsFunc(after.Given, func(g client.Right) bool {
			return g.Service == s.Name && !slices.ContainsFunc(before.Given, func(old client.Right) bool { return old.ID == g.ID })
		}) {
			return right, err
		}
		_, undo = ChangeShare(ctx, dial, OpRemoveShare, s)
	}
	if undo == nil {
		return right, err
	}
	stays := *worded(err)
	stays.Message += "; the new share " + s.Name + " could not be taken back"
	stays.NextStep = "Stop sharing it with: qrelay share remove " + s.Name
	return right, &stays
}

// DeclineAccess answers a request without a right.
func DeclineAccess(ctx context.Context, dial Dialer, id string) error {
	return Call(ctx, dial, OpAccessDecline, id, new(any))
}

// WithdrawAccess takes back a request that the person of the client made.
func WithdrawAccess(ctx context.Context, dial Dialer, id string) error {
	return Call(ctx, dial, OpAccessWithdraw, id, new(any))
}
