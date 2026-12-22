package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// Requests to the server about its members and invitations.
const (
	OpMembers     Operation = "members"
	OpInvitations Operation = "invitations"
	OpInvite      Operation = "invite"   // takes a server.Request and returns a server.Invited
	OpWithdraw    Operation = "withdraw" // takes the number of an invitation
	OpRemove      Operation = "remove"   // takes a server.Removal and returns a server.Removed
	OpLimits      Operation = "limits"   // returns the server.Limits that apply to everybody
	OpSetLimits   Operation = "limit"    // takes a server.LimitChange and returns a server.Limited
)

// Requests to the client about the relay it belongs to.
const (
	OpJoin    Operation = "join"    // takes a JoinRequest and returns a client.Joined
	OpConfirm Operation = "confirm" // takes the security code of a waiting machine, like OpReject
	OpReject  Operation = "reject"
	OpLeave   Operation = "leave" // takes a LeaveRequest
)

// JoinRequest is an invitation to redeem. Invitation may be the whole command that was copied.
type JoinRequest struct {
	Invitation string `json:"invitation"`
	Name       string `json:"name"`
}

// LeaveRequest says who leaves the relay: this machine, or the person with all machines.
type LeaveRequest struct {
	Person bool `json:"person"`
}

// Members lists the members of the relay.
func Members(ctx context.Context, dial Dialer) ([]server.Member, error) {
	var list []server.Member
	err := Call(ctx, dial, OpMembers, nil, &list)
	return list, err
}

// DefaultLimits returns the limits that apply to every member without their own.
func DefaultLimits(ctx context.Context, dial Dialer) (server.Limits, error) {
	var out server.Limits
	err := Call(ctx, dial, OpLimits, nil, &out)
	return out, err
}

// SetLimits changes the limits of one member or of everybody.
func SetLimits(ctx context.Context, dial Dialer, c server.LimitChange) (server.Limited, error) {
	var out server.Limited
	err := Call(ctx, dial, OpSetLimits, c, &out)
	return out, err
}

// Invitations lists the open invitations.
func Invitations(ctx context.Context, dial Dialer) ([]server.Invitation, error) {
	var list []server.Invitation
	err := Call(ctx, dial, OpInvitations, nil, &list)
	return list, err
}

// Invite makes an invitation.
func Invite(ctx context.Context, dial Dialer, r server.Request) (server.Invited, error) {
	var out server.Invited
	err := Call(ctx, dial, OpInvite, r, &out)
	return out, err
}

// Withdraw makes an open invitation worthless.
func Withdraw(ctx context.Context, dial Dialer, id int64) error {
	return Call(ctx, dial, OpWithdraw, id, new(any))
}

// Remove takes a machine or a person out of the relay.
func Remove(ctx context.Context, dial Dialer, r server.Removal) (server.Removed, error) {
	var out server.Removed
	err := Call(ctx, dial, OpRemove, r, &out)
	return out, err
}

// Leave makes the running client leave its relay and forget it.
func Leave(ctx context.Context, dial Dialer, person bool) error {
	return Call(ctx, dial, OpLeave, LeaveRequest{Person: person}, new(any))
}

// Join makes the running client redeem an invitation.
func Join(ctx context.Context, dial Dialer, r JoinRequest) (client.Joined, error) {
	var out client.Joined
	err := Call(ctx, dial, OpJoin, r, &out)
	return out, err
}

// Decide sends op, OpConfirm or OpReject, about the waiting machine with the security code.
func Decide(ctx context.Context, dial Dialer, op Operation, code string) error {
	return Call(ctx, dial, op, code, new(any))
}
