package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// Requests to the server about its history of connections.
const (
	OpHistory       Operation = "history"        // takes a server.HistoryFilter and returns a server.HistoryPage
	OpSetHistory    Operation = "history.set"    // takes a server.HistoryChange and returns a server.HistoryState
	OpDeleteHistory Operation = "history.delete" // returns how many entries it deleted
)

// History returns the past connections that match the filter.
func History(ctx context.Context, dial Dialer, f server.HistoryFilter) (server.HistoryPage, error) {
	var out server.HistoryPage
	err := Call(ctx, dial, OpHistory, f, &out)
	return out, err
}

// SetHistory changes whether and how long the server keeps a history.
func SetHistory(ctx context.Context, dial Dialer, c server.HistoryChange) (server.HistoryState, error) {
	var out server.HistoryState
	err := Call(ctx, dial, OpSetHistory, c, &out)
	return out, err
}

// DeleteHistory deletes every entry of the history.
func DeleteHistory(ctx context.Context, dial Dialer) (int64, error) {
	var n int64
	err := Call(ctx, dial, OpDeleteHistory, nil, &n)
	return n, err
}
