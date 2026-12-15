package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

// Requests about the services this machine shares. Each but OpShares takes a shares.Share and returns it as it is
// stored; OpRemoveShare reads only its name.
const (
	OpShares      Operation = "shares"
	OpAddShare    Operation = "share.add"
	OpChangeShare Operation = "share.change"
	OpRemoveShare Operation = "share.remove"
)

// Shares lists the services the machine shares.
func Shares(ctx context.Context, dial Dialer) ([]shares.Share, error) {
	var list []shares.Share
	err := Call(ctx, dial, OpShares, nil, &list)
	return list, err
}

// ChangeShare sends op, one of the requests that change the shares.
func ChangeShare(ctx context.Context, dial Dialer, op Operation, s shares.Share) (shares.Share, error) {
	var done shares.Share
	err := Call(ctx, dial, op, s, &done)
	return done, err
}
