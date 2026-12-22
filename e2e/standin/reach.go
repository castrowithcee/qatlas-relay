package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// echo is a service that sends back what it gets, on a TCP address or, if addr is a path, on a Unix socket.
func echo(addr string) error {
	network := "tcp"
	if strings.Contains(addr, "/") {
		network = "unix"
	}
	l, err := net.Listen(network, addr)
	if err != nil {
		return err
	}
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}()
	}
}

// reach connects as the client of this home, which must not run, to a service of the machine with key, sends text and
// prints the answer.
func reach(key, service, text string, out io.Writer) error {
	return with(state.RoleClient, func(ctx context.Context, store *state.Store) error {
		ctx, cancel := context.WithTimeout(ctx, testwait.Scaled(30*time.Second))
		defer cancel()
		target, err := parseKey(key)
		if err != nil {
			return err
		}
		relay, ok, err := client.LoadRelay(ctx, store)
		if err != nil || !ok {
			return errors.Join(errors.New("no relay"), err)
		}
		own, err := client.MachineKey(ctx, store)
		if err != nil {
			return err
		}
		c := client.New(relay, own, "v0.0.0")
		c.Store = store
		ended := make(chan struct{})
		defer func() { cancel(); <-ended }()
		go func() { defer close(ended); c.Run(ctx) }()
		for c.Status().Phase != client.Connected {
			if ctx.Err() != nil {
				return fmt.Errorf("not connected: %+v", c.Status())
			}
			time.Sleep(50 * time.Millisecond)
		}
		conn, err := c.Reach(ctx, target.Machine(), service)
		if err != nil {
			return err
		}
		defer conn.Close()
		if _, err := io.WriteString(conn, text); err != nil {
			return err
		}
		if err := conn.CloseWrite(); err != nil {
			return err
		}
		answer, err := io.ReadAll(conn)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s\n", answer)
		return err
	})
}
