package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// OpLive asks the server for what runs through it now.
const OpLive Operation = "live"

// Live returns the connected machines and the running connections of the server.
func Live(ctx context.Context, dial Dialer) (server.Live, error) {
	var out server.Live
	err := Call(ctx, dial, OpLive, nil, &out)
	return out, err
}
