package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// UserEndpoint is the channel of a role that runs for the signed-in user. Only processes of this user running
// the same program reach it. Its name follows the state folder, so every state has its own channel.
func UserEndpoint(role state.Role) (localipc.Endpoint, error) {
	dir, err := state.Dir(role, state.ModeUser)
	if err != nil {
		return localipc.Endpoint{}, err
	}
	sum := sha256.Sum256([]byte(dir))
	return localipc.Endpoint{RuntimeDirName: "qrelay", SocketBase: string(role) + "-" + hex.EncodeToString(sum[:4]),
		FallbackDir: dir, PipePrefix: "qrelay-", ErrorName: string(role)}, nil
}

// DialUser connects to e.
func DialUser(role state.Role, e localipc.Endpoint) Dialer {
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := e.Dial(ctx)
		if err != nil {
			return nil, &core.Error{Code: output.CodeUnreachable, Message: fmt.Sprintf("the %s does not answer: %v", role, err),
				NextStep: "Start the " + string(role) + ", or restart it after an update."}
		}
		return conn, nil
	}
}
