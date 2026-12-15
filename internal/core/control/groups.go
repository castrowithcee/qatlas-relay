package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// Requests to the server about the groups of its members and the person who runs it.
const (
	OpGroups      Operation = "groups"
	OpAddGroup    Operation = "group.add"    // takes and returns a server.Group
	OpChangeGroup Operation = "group.change" // takes a server.GroupChange and returns a server.Group
	OpRemoveGroup Operation = "group.remove" // takes the name of a group
	OpOperator    Operation = "operator"     // takes the name of a member, or an empty one for none
)

// Groups lists the groups of the relay.
func Groups(ctx context.Context, dial Dialer) ([]server.Group, error) {
	var list []server.Group
	err := Call(ctx, dial, OpGroups, nil, &list)
	return list, err
}

// AddGroup makes a group.
func AddGroup(ctx context.Context, dial Dialer, g server.Group) (server.Group, error) {
	var out server.Group
	err := Call(ctx, dial, OpAddGroup, g, &out)
	return out, err
}

// ChangeGroup changes a group.
func ChangeGroup(ctx context.Context, dial Dialer, c server.GroupChange) (server.Group, error) {
	var out server.Group
	err := Call(ctx, dial, OpChangeGroup, c, &out)
	return out, err
}

// RemoveGroup removes a group.
func RemoveGroup(ctx context.Context, dial Dialer, name string) error {
	return Call(ctx, dial, OpRemoveGroup, name, new(any))
}

// SetOperator says which member runs the relay; an empty name means none.
func SetOperator(ctx context.Context, dial Dialer, person string) error {
	return Call(ctx, dial, OpOperator, person, new(any))
}

// GiveRights lets each of the people reach a service of the machine of the client, with a right of their own. They are
// the ones somebody saw and agreed to, so a group that changed since gives nobody else a right. It tries all of them
// and returns the rights given with the first error.
func GiveRights(ctx context.Context, dial Dialer, service string, people []client.Party) ([]client.Right, error) {
	var out []client.Right
	var failed error
	for _, p := range people {
		right, err := GiveRight(ctx, dial, client.GiveRequest{Service: service, Person: p.Code})
		if err == nil {
			out = append(out, right)
		} else if failed == nil {
			failed = err
		}
	}
	return out, failed
}
