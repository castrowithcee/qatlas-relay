package client_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// through connects over a local channel to the client of p, sends text and returns the answer.
func (p *party) through(d client.Destination, text string) (string, error) {
	p.t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		p.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(p.t.Context(), testwait.Scaled(wait))
	served := make(chan error, 1)
	go func() {
		served <- control.Serve(ctx, l, control.Handlers{control.OpConnect: func(ctx context.Context, arguments json.RawMessage) (any, error) {
			var d client.Destination
			if err := json.Unmarshal(arguments, &d); err != nil {
				return nil, err
			}
			return p.Connect(ctx, d)
		}})
	}()
	defer func() {
		cancel()
		if err := <-served; err != nil {
			p.t.Error(err)
		}
	}()
	dial := func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", l.Addr().String())
	}
	var out bytes.Buffer
	err = control.Connect(ctx, dial, d, strings.NewReader(text), &out, func() error { return nil })
	return out.String(), err
}

func TestConnectToAService(t *testing.T) {
	_, s := inviting(t)
	ada, bob, right := sharing(t, s)
	code := ada.key.Public().Machine().SecurityCode()
	for _, d := range []client.Destination{
		{Service: "echo", Person: "Ada", Machine: "tower"},
		{Service: "echo", Person: ada.rights().Code, Machine: strings.ToLower(code)},
	} {
		if got, err := bob.through(d, "hello"); err != nil || got != "hello" {
			t.Fatalf("%+v: got %q, err %v", d, got, err)
		}
	}

	for _, d := range []client.Destination{
		{Service: "ssh", Person: "Ada", Machine: "tower"}, // shared, but not with Bob
		{Service: "echo", Person: "Bob", Machine: "tower"},
		{Service: "echo", Person: "Ada", Machine: "laptop"},
		{Service: "echo", Person: "", Machine: ""},
	} {
		_, err := bob.through(d, "hello")
		wantCode(t, err, output.CodeNotFound)
	}
	_, err := ada.through(client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}, "hello")
	wantCode(t, err, output.CodeNotFound)

	// The machine answers for its service.
	if _, err := shares.Change(t.Context(), ada.store, shares.Share{Name: "echo", Target: closedPort(t)}); err != nil {
		t.Fatal(err)
	}
	_, err = bob.through(client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}, "hello")
	wantCode(t, err, output.CodeUnreachable)

	if err := ada.Revoke(t.Context(), right.ID); err != nil {
		t.Fatal(err)
	}
	_, err = bob.through(client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}, "hello")
	wantCode(t, err, output.CodeNotFound)
	bob.stop()
	_, err = bob.through(client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}, "hello")
	wantCode(t, err, output.CodeUnreachable)
}

func closedPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// A name is the word of the server. One that meant another machine before opens no connection until the person compared
// the code.
func TestConnectDoubtsAKnownName(t *testing.T) {
	r, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	named := client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}
	if _, err := bob.through(named, "hello"); err != nil {
		t.Fatal(err)
	}

	eve := partner(t, s, "Eve", "phone", false)
	if _, err := shares.Add(t.Context(), eve.store, shares.Share{Name: "echo", Target: answering(t)}); err != nil {
		t.Fatal(err)
	}
	eve.NamesChanged()
	if _, err := eve.Give(t.Context(), client.GiveRequest{Service: "echo", Person: bob.rights().Contact}); err != nil {
		t.Fatal(err)
	}
	bob.waitRights("the right of Eve", received(2))
	testwait.Until(t, wait, "Bob to reach the service of Eve", func() bool { return bob.reaches(eve, "echo") })
	// The server gives Eve the names of Ada.
	ada.stop()
	bob.stop()
	for _, change := range []string{
		"UPDATE members SET name = 'Other' WHERE name = 'Ada'", "UPDATE members SET name = 'Ada' WHERE name = 'Eve'",
		"UPDATE machines SET name = 'tower' WHERE name = 'phone'",
	} {
		if _, err := r.store.SQL().Exec(change); err != nil {
			t.Fatal(err)
		}
	}
	bob.start()
	bob.waitRights("the rights to come back", received(2))
	_, err := bob.through(named, "hello")
	wantCode(t, err, output.CodeInvalidRequest)
	if _, err := bob.Compared(t.Context(), eve.rights().Code); err != nil {
		t.Fatal(err)
	}
	if got, err := bob.through(named, "hello"); err != nil || got != "hello" {
		t.Fatalf("got %q, err %v", got, err)
	}
}
