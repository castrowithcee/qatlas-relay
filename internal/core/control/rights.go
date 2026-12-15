package control

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// Requests about rights. OpRights lists those a client gave and has, or all that a server knows. OpRevokeRight takes the
// ID of one or its beginning. Only a client gives rights and keeps which security codes were compared.
const (
	OpRights      Operation = "rights"
	OpRevokeRight Operation = "right.revoke"
	OpGiveRight   Operation = "right.give"     // takes a client.GiveRequest and returns a client.Right
	OpAssign      Operation = "right.assign"   // takes an Assignment and returns a client.LocalUser
	OpUnassign    Operation = "right.unassign" // takes an Assignment
	OpCompared    Operation = "code.compared"  // takes a security code and returns a client.Party
)

// Rights lists the rights a client gave and has.
func Rights(ctx context.Context, dial Dialer) (client.Rights, error) {
	var out client.Rights
	err := Call(ctx, dial, OpRights, nil, &out)
	return out, err
}

// RelayRights lists the rights that a server knows.
func RelayRights(ctx context.Context, dial Dialer) ([]server.Right, error) {
	var list []server.Right
	err := Call(ctx, dial, OpRights, nil, &list)
	return list, err
}

// RevokeRight takes back a right that the client gave, or any right at a server.
func RevokeRight(ctx context.Context, dial Dialer, id string) error {
	return Call(ctx, dial, OpRevokeRight, id, new(any))
}

// GiveRight lets a person reach a service of the machine of the client.
func GiveRight(ctx context.Context, dial Dialer, r client.GiveRequest) (client.Right, error) {
	var out client.Right
	err := Call(ctx, dial, OpGiveRight, r, &out)
	return out, err
}

// Assignment is a right that a client has, by its ID or the beginning of that, and the name or ID of a user of the
// machine.
type Assignment struct {
	Right string `json:"right"`
	User  string `json:"user"`
}

// Assign lets a user of the machine connect with a right of a client that runs as a service of the system.
func Assign(ctx context.Context, dial Dialer, a Assignment) (client.LocalUser, error) {
	var out client.LocalUser
	err := Call(ctx, dial, OpAssign, a, &out)
	return out, err
}

// Unassign ends what Assign allowed.
func Unassign(ctx context.Context, dial Dialer, a Assignment) error {
	return Call(ctx, dial, OpUnassign, a, new(any))
}

// SetLocalUsers makes users, by name or ID, those who may connect with r, and returns them.
func SetLocalUsers(ctx context.Context, dial Dialer, r client.Right, users []string) ([]client.LocalUser, error) {
	var out []client.LocalUser
	for _, name := range users {
		u, err := Assign(ctx, dial, Assignment{Right: r.ID, User: name})
		if err != nil {
			return out, err
		}
		out = append(out, u)
	}
	for _, old := range r.LocalUsers {
		if slices.ContainsFunc(out, func(u client.LocalUser) bool { return u.ID == old.ID }) {
			continue
		}
		if err := Unassign(ctx, dial, Assignment{Right: r.ID, User: old.ID}); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Compared keeps that the code of somebody else was compared.
func Compared(ctx context.Context, dial Dialer, code string) (client.Party, error) {
	var out client.Party
	err := Call(ctx, dial, OpCompared, code, &out)
	return out, err
}
