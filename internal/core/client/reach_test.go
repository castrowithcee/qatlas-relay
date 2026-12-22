package client_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// answering starts a service that sends back what it gets, and returns its address.
func answering(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(conn, conn); _ = conn.Close() }()
		}
	}()
	return l.Addr().String()
}

// sharing makes ada share echo and gives bob a right to it.
func sharing(t *testing.T, s *server.Server) (ada, bob *party, right client.Right) {
	t.Helper()
	ada, bob = partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	if _, err := shares.Add(t.Context(), ada.store, shares.Share{Name: "echo", Target: answering(t)}); err != nil {
		t.Fatal(err)
	}
	ada.NamesChanged()
	right, err := ada.Give(t.Context(), client.GiveRequest{Service: "echo", Person: bob.rights().Contact})
	if err != nil {
		t.Fatal(err)
	}
	// The names travel on their own, apart from the right.
	testwait.Until(t, wait, "Bob to reach the service", func() bool {
		if _, err := bob.Find(t.Context(), "", client.Destination{Service: "echo", Person: "Ada", Machine: "tower"}); err != nil {
			return false
		}
		return bob.reaches(ada, "echo")
	})
	return ada, bob, right
}

func (p *party) reaches(target *party, service string) bool {
	p.t.Helper()
	conn, err := p.reach(target, service)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (p *party) reach(target *party, service string) (*e2e.Conn, error) {
	ctx, cancel := context.WithTimeout(p.t.Context(), testwait.Scaled(wait))
	defer cancel()
	return p.Reach(ctx, target.key.Public().Machine(), service)
}

func (p *party) mustReach(target *party, service string) *e2e.Conn {
	p.t.Helper()
	conn, err := p.reach(target, service)
	if err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func wantEcho(t *testing.T, conn *e2e.Conn, text string) {
	t.Helper()
	if _, err := conn.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(text))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != text {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestReachAService(t *testing.T) {
	_, s := inviting(t)
	ada, bob, right := sharing(t, s)
	conn := bob.mustReach(ada, "echo")
	if conn.Peer().Machine != ada.key.Public().Machine() {
		t.Fatalf("got %+v", conn.Peer())
	}
	wantEcho(t, conn, "hello")

	// A right that ended keeps new streams away at once, whoever took it back.
	if err := s.EndRight(t.Context(), right.ID); err != nil {
		t.Fatal(err)
	}
	_, err := bob.reach(ada, "echo")
	wantCode(t, err, output.CodeNotFound)
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if rest, err := io.ReadAll(conn); err != nil || len(rest) != 0 {
		t.Fatalf("the open stream did not end well: %q, err %v", rest, err)
	}
}

func TestReachOnlyWithARight(t *testing.T) {
	r, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	eve := partner(t, s, "Eve", "phone", false)
	away := partner(t, s, "Carl", "desk", false)
	away.stop()
	// Nobody finds out who is a member, what is shared or who is connected: every refusal is the same.
	nobody := &party{key: newKey(t)}
	for _, c := range []struct {
		who, target *party
		service     string
	}{{eve, ada, "echo"}, {eve, ada, "none"}, {eve, away, "ssh"}, {eve, nobody, "echo"}, {bob, ada, "ssh"}, {ada, bob, "echo"}} {
		if got := refusal(t, r, c.who, c.target.key.Public().Machine(), c.service); got != protocol.CodeRefused {
			t.Errorf("%s: got %v", c.service, got)
		}
	}
}

// refusal opens a stream as the machine of p without its client and returns how the server turns it down.
func refusal(t *testing.T, r *relay, p *party, target protocol.MachineID, service string) protocol.Code {
	t.Helper()
	p.stop()
	defer p.start()
	session, _ := open(t, r, p.key, protocol.IntentLogin)
	defer session.Close(protocol.CodeShutdown)
	// The server takes no word of the caller about who it is.
	body, err := protocol.Encode(&protocol.OpenService{Target: target, Service: service, From: target})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := session.Open(protocol.KindTCP, body)
	if err != nil {
		t.Fatal(err)
	}
	var cut *mux.Error
	if _, err := stream.Read(make([]byte, 1)); !errors.As(err, &cut) || cut.Link {
		t.Fatalf("got %v", err)
	}
	return cut.Code
}

func TestStreamEndsWithTheConnectionOfAMachine(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	conn := bob.mustReach(ada, "echo")
	wantEcho(t, conn, "hello")
	ada.stop()
	_, err := conn.Read(make([]byte, 1))
	var cut *mux.Error
	if !errors.As(err, &cut) || (cut.Code != protocol.CodeOffline && cut.Code != protocol.CodeShutdown) || cut.Link {
		t.Fatalf("got %v", err)
	}
	// Only whoever has the right learns that the machine is away.
	testwait.Until(t, wait, "the server to notice", func() bool { return !online(t, s, "Ada") })
	_, err = bob.reach(ada, "echo")
	wantCode(t, err, output.CodeUnreachable)

	ada.start()
	wantEcho(t, bob.mustReach(ada, "echo"), "again")
}

func online(t *testing.T, s *server.Server, person string) bool {
	t.Helper()
	for _, m := range members(t, s) {
		for _, machine := range m.Machines {
			if m.Person == person && machine.Online {
				return true
			}
		}
	}
	return false
}

func TestReachWithoutAConnection(t *testing.T) {
	_, s := inviting(t)
	bob := partner(t, s, "Bob", "laptop", false)
	bob.stop()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := bob.Reach(ctx, protocol.MachineID{1}, "ssh")
	wantCode(t, err, output.CodeUnreachable)
}
