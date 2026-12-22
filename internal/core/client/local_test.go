//go:build !windows

package client_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// checkAs checks as the user of this process.
func (p *party) checkAs(d client.Destination) (core.Check, error) {
	return p.CheckAs(p.t.Context(), strconv.Itoa(os.Getuid()), d)
}

// asLocalUser connects over a local socket as the user of this process, who does not manage the client of p.
func (p *party) asLocalUser(d client.Destination) (string, error) {
	p.t.Helper()
	dir, err := os.MkdirTemp("", "qrelay") // short, for the path of the socket
	if err != nil {
		p.t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		p.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(p.t.Context(), testwait.Scaled(wait))
	served := make(chan error, 1)
	go func() {
		served <- control.Serve(ctx, l, control.Handlers{control.OpConnect: func(ctx context.Context, arguments json.RawMessage) (any, error) {
			var d client.Destination
			user, err := control.Caller(ctx)
			if err == nil {
				err = json.Unmarshal(arguments, &d)
			}
			if err != nil {
				return nil, err
			}
			return p.ConnectAs(ctx, user, d)
		}})
	}()
	defer func() {
		cancel()
		if err := <-served; err != nil {
			p.t.Error(err)
		}
	}()
	dial := func(ctx context.Context) (net.Conn, error) { return new(net.Dialer).DialContext(ctx, "unix", path) }
	var out bytes.Buffer
	err = control.Connect(ctx, dial, d, strings.NewReader("hello"), &out, func() error { return nil })
	return out.String(), err
}

func TestLocalUserNeedsAnAssignedRight(t *testing.T) {
	_, s := inviting(t)
	ada, bob, right := sharing(t, s)
	other := ada.give(client.GiveRequest{Person: bob.rights().Contact}) // to ssh
	bob.waitRights("both rights", received(2))
	own, echo := strconv.Itoa(os.Getuid()), client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}
	refused := func() {
		t.Helper()
		_, err := bob.asLocalUser(echo)
		wantCode(t, err, output.CodePermission)
	}

	refused()
	// Neither another user nor another right opens this one.
	for _, a := range [][2]string{{right.ID, own + "0"}, {other.ID, own}} {
		if err := bob.Assign(t.Context(), a[0], a[1]); err != nil {
			t.Fatal(err)
		}
	}
	refused()
	if err := bob.Assign(t.Context(), right.ID[:8], own); err != nil {
		t.Fatal(err)
	}
	if got, err := bob.asLocalUser(echo); err != nil || got != "hello" {
		t.Fatalf("got %q, err %v", got, err)
	}
	list := bob.rights().Received
	if i := slices.IndexFunc(list, func(r client.Right) bool { return r.ID == right.ID }); i < 0 || len(list[i].LocalUsers) != 2 {
		t.Fatalf("got %+v", list)
	}

	// The end of the assignment holds for the next connection, and the manager needs none.
	if err := bob.Unassign(t.Context(), right.ID[:8], own); err != nil {
		t.Fatal(err)
	}
	refused()
	wantCode(t, bob.Unassign(t.Context(), right.ID, own), output.CodeNotFound)
	if got, err := bob.through(echo, "hello"); err != nil || got != "hello" {
		t.Fatalf("got %q, err %v", got, err)
	}

	// Only a right from others can be assigned, and a new one starts with nobody.
	wantCode(t, ada.Assign(t.Context(), right.ID, own), output.CodeNotFound)
	if err := bob.Assign(t.Context(), right.ID, own); err != nil {
		t.Fatal(err)
	}
	if err := ada.Revoke(t.Context(), right.ID); err != nil {
		t.Fatal(err)
	}
	bob.waitRights("the right to go", received(1))
	if _, err := ada.Give(t.Context(), client.GiveRequest{Service: "echo", Person: "Bob"}); err != nil {
		t.Fatal(err)
	}
	bob.waitRights("the new right", received(2))
	refused()
}

func TestLocalUserChecksWithAnAssignedRight(t *testing.T) {
	_, s := inviting(t)
	_, bob, right := sharing(t, s)
	bob.waitRights("the right to echo", received(1))
	_, err := bob.checkAs(echo)
	wantCode(t, err, output.CodePermission)
	bob.assign(right, strconv.Itoa(os.Getuid()))
	if got, err := bob.checkAs(echo); err != nil || got != reachable {
		t.Fatalf("got %+v, err %v", got, err)
	}
}
