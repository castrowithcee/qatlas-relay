package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/transitions"
)

// Run is the process of a service: it brings the state of the role to this release and opens it, the client
// also its local channel, tells systemd that the service is ready and works until ctx ends.
func Run(ctx context.Context, role state.Role) error { return thisHost().serve(ctx, role) }

func (h host) serve(ctx context.Context, role state.Role) (err error) {
	dir, err := state.Dir(role, state.ModeSystem)
	if err != nil {
		return err
	}
	if err := transitions.Run(ctx, dir, os.Stderr); err != nil {
		return err
	}
	store, err := state.Open(role, state.ModeSystem)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	if role != state.RoleClient {
		if err := notify("READY=1"); err != nil {
			return err
		}
		<-ctx.Done()
		return notify("STOPPING=1")
	}
	l, err := h.endpoint.Listen()
	if err != nil {
		return err
	}
	if err := notify("READY=1"); err != nil {
		return errors.Join(err, l.Close())
	}
	err = control.Serve(ctx, l, handlers(store))
	return errors.Join(err, notify("STOPPING=1"))
}

// handlers answer the requests to manage the client whose state is in store.
func handlers(store *state.Store) control.Handlers {
	return control.Handlers{
		control.OpStatus: func(ctx context.Context, _ json.RawMessage) (any, error) {
			format, err := store.Format(ctx)
			return control.Status{Format: format}, err
		},
		control.OpShares: func(ctx context.Context, _ json.RawMessage) (any, error) { return shares.List(ctx, store) },
		control.OpAddShare: func(ctx context.Context, arguments json.RawMessage) (any, error) {
			return changeShare(ctx, store, arguments, shares.Add)
		},
		control.OpChangeShare: func(ctx context.Context, arguments json.RawMessage) (any, error) {
			return changeShare(ctx, store, arguments, shares.Change)
		},
		control.OpRemoveShare: func(ctx context.Context, arguments json.RawMessage) (any, error) {
			return changeShare(ctx, store, arguments, shares.Remove)
		},
	}
}

func changeShare(ctx context.Context, store *state.Store, arguments json.RawMessage,
	change func(context.Context, *state.Store, shares.Share) (shares.Share, error)) (any, error) {
	var s shares.Share
	if err := json.Unmarshal(arguments, &s); err != nil {
		return nil, err
	}
	return change(ctx, store, s)
}

// notify sends a message to the service manager that started this process, if one did.
func notify(message string) error {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return nil
	}
	conn, err := net.Dial("unixgram", path)
	if err != nil {
		return err
	}
	_, err = conn.Write([]byte(message))
	return errors.Join(err, conn.Close())
}
