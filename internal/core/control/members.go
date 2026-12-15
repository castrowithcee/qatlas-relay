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
)

// Requests to the client about the relay it belongs to.
const (
	OpJoin    Operation = "join"    // takes a JoinRequest and returns a client.Joined
	OpConfirm Operation = "confirm" // takes the security code of a waiting machine, like OpReject
	OpReject  Operation = "reject"
)

// JoinRequest is an invitation to redeem. Invitation may be the whole command that was copied.
type JoinRequest struct {
	Invitation string `json:"invitation"`
	Name       string `json:"name"`
}

// Members lists the members of the relay.
func Members(ctx context.Context, dial Dialer) ([]server.Member, error) {
	var list []server.Member
	err := Call(ctx, dial, OpMembers, nil, &list)
	return list, err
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
