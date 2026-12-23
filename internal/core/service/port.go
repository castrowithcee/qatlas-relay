package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// firstPassed is the number of the first socket that systemd passes on.
const firstPassed = 3

type listenerKey struct{}

// WithListener makes a server that runs with the returned context work on l instead of opening its address. A test
// keeps its free port that way: closing and opening it again would let another process take it.
func WithListener(ctx context.Context, l net.Listener) context.Context {
	return context.WithValue(ctx, listenerKey{}, l)
}

// listenRelay opens the address of the server, or takes the port that systemd opened for it.
func listenRelay(ctx context.Context, c server.Config) (net.Listener, error) {
	if l, ok := ctx.Value(listenerKey{}).(net.Listener); ok {
		return l, nil
	}
	if pid, err := strconv.Atoi(os.Getenv("LISTEN_PID")); !c.Direct || err != nil || pid != os.Getpid() {
		return net.Listen("tcp", c.Listen)
	}
	if n := os.Getenv("LISTEN_FDS"); n != "1" {
		return nil, fmt.Errorf("systemd passed %s sockets instead of one", n)
	}
	f := os.NewFile(firstPassed, "port 443")
	l, err := net.FileListener(f)
	return l, errors.Join(err, f.Close())
}
