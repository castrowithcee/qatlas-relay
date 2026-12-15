package service

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/transitions"
)

// Run is the process of a service: it brings the state of the role to this release, opens it, tells systemd that the service is ready and
// works until ctx ends.
func Run(ctx context.Context, role state.Role) (err error) {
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
	if err := notify("READY=1"); err != nil {
		return err
	}
	<-ctx.Done()
	return notify("STOPPING=1")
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
