package client_test

import (
	"io"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func limit(t *testing.T, s *server.Server, person, speed, connections string) {
	t.Helper()
	c, err := server.ParseLimitChange(person, speed, connections)
	if err == nil {
		_, err = s.SetLimits(t.Context(), c)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestLimitOfConnectionsIsNamed(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	testwait.Until(t, wait, "the trial connections to go", func() bool { return len(s.Live().Connections) == 0 })
	limit(t, s, "", "", "1")

	first := bob.mustReach(ada, "echo")
	wantEcho(t, first, "hello")
	_, err := bob.reach(ada, "echo")
	wantCode(t, err, output.CodeUnreachable)
	if !strings.Contains(err.Error(), "limit of connections") {
		t.Fatalf("got %v", err)
	}
	_, err = bob.Connect(t.Context(), client.Destination{Service: "echo", Person: "Ada", Machine: "tower"})
	if err == nil || !strings.Contains(err.Error(), "limit of connections") {
		t.Fatalf("got %v", err)
	}
	wantEcho(t, first, "still there")
	_ = first.Close()
	testwait.Until(t, wait, "the place to be free", func() bool {
		conn, err := bob.reach(ada, "echo")
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	})
}

func TestLimitedSpeedHoldsNobodyElseUp(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	eve := partner(t, s, "Eve", "phone", false)
	if _, err := ada.Give(t.Context(), client.GiveRequest{Service: "echo", Person: eve.rights().Contact}); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, wait, "Eve to reach the service", func() bool {
		conn, err := eve.reach(ada, "echo")
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	})
	slow, fast := bob.mustReach(ada, "echo"), eve.mustReach(ada, "echo")
	wantEcho(t, slow, "hello")
	// From here on this much would take Bob a quarter of an hour.
	limit(t, s, "Bob", "1KiB", "")
	arrived, got := echoed(slow), echoed(fast)
	var err error
	testwait.Until(t, wait, "Eve to get everything", done(got, &err))
	if err != nil {
		t.Fatal(err)
	}
	bob.give(client.GiveRequest{Person: eve.rights().Contact}) // the control stream still answers
	select {
	case <-arrived:
		t.Fatal("Bob was not held back")
	default:
	}

	limit(t, s, "Bob", "none", "")
	testwait.Until(t, wait, "Bob to get everything", done(arrived, &err))
	if err != nil {
		t.Fatal(err)
	}
}

// echoed sends a lot to an echo service and tells once it all came back.
func echoed(conn io.ReadWriter) <-chan error {
	data := strings.Repeat("x", 1<<20)
	out := make(chan error, 1)
	go func() {
		go func() { _, _ = io.WriteString(conn, data) }()
		_, err := io.ReadFull(conn, make([]byte, len(data)))
		out <- err
	}()
	return out
}

// done reports whether c has something, which it then puts into err.
func done(c <-chan error, err *error) func() bool {
	return func() bool {
		select {
		case *err = <-c:
			return true
		default:
			return false
		}
	}
}
