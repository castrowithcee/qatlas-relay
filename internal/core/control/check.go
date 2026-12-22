package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

// Requests to check whether shared services take connections. Only those who manage the client check its own shares.
const (
	OpCheck       Operation = "check"       // takes a client.Destination and returns a core.Check
	OpCheckPort   Operation = "check.port"  // takes the number of a port and returns a core.Check
	OpCheckShares Operation = "check.share" // takes a name, empty for all, and returns []shares.Health
)

// CheckService checks a service of another machine.
func CheckService(ctx context.Context, dial Dialer, d client.Destination) (core.Check, error) {
	var out core.Check
	err := Call(ctx, dial, OpCheck, d, &out)
	return out, err
}

// CheckPort checks the service behind a port of this machine.
func CheckPort(ctx context.Context, dial Dialer, number int) (core.Check, error) {
	var out core.Check
	err := Call(ctx, dial, OpCheckPort, number, &out)
	return out, err
}

// CheckShares checks the share called name, or all of them where name is empty.
func CheckShares(ctx context.Context, dial Dialer, name string) ([]shares.Health, error) {
	var list []shares.Health
	err := Call(ctx, dial, OpCheckShares, name, &list)
	return list, err
}
