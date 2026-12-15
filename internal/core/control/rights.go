package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// Requests about rights. OpRights lists those a client gave and has, or all that a server knows. OpRevokeRight takes the
// ID of one or its beginning. Only a client gives rights and keeps which security codes were compared.
const (
	OpRights      Operation = "rights"
	OpRevokeRight Operation = "right.revoke"
	OpGiveRight   Operation = "right.give"    // takes a client.GiveRequest and returns a client.Right
	OpCompared    Operation = "code.compared" // takes a security code and returns a client.Party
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

// Compared keeps that the code of somebody else was compared.
func Compared(ctx context.Context, dial Dialer, code string) (client.Party, error) {
	var out client.Party
	err := Call(ctx, dial, OpCompared, code, &out)
	return out, err
}
