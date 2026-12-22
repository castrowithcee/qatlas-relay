package client_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func (p *party) check(d client.Destination) core.Check {
	p.t.Helper()
	got, err := p.Check(p.t.Context(), d)
	if err != nil {
		p.t.Fatal(err)
	}
	return got
}

// waitCheck waits until the check of d says want.
func (p *party) waitCheck(d client.Destination, want core.Check) {
	p.t.Helper()
	testwait.Until(p.t, wait, "the check to say "+string(want.State), func() bool { return p.check(d) == want })
}

func (p *party) restart(v protocol.Range) {
	p.t.Helper()
	p.stop()
	p.versions = v
	p.start()
}

// gone makes ada share a service that does not answer and gives bob a right to it.
func gone(t *testing.T, ada, bob *party) client.Destination {
	t.Helper()
	if _, err := shares.Add(t.Context(), ada.store, shares.Share{Name: "gone", Target: closedPort(t)}); err != nil {
		t.Fatal(err)
	}
	ada.NamesChanged()
	if _, err := ada.Give(t.Context(), client.GiveRequest{Service: "gone", Person: bob.rights().Contact}); err != nil {
		t.Fatal(err)
	}
	d := client.Destination{Service: "gone", Person: "Ada", Machine: "tower"}
	// The right and the name of the service travel apart from each other.
	testwait.Until(t, wait, "Bob to be able to check the service", func() bool {
		_, err := bob.Check(t.Context(), d)
		return err == nil
	})
	return d
}

var (
	reachable = core.Check{State: core.Reachable}
	noAnswer  = core.Check{State: core.NoAnswer}
	offline   = core.Check{State: core.MachineOffline}
	oldServer = core.Check{State: core.NotCheckable, Update: core.UpdateServer}
	oldPeer   = core.Check{State: core.NotCheckable, Update: core.UpdatePeer}
)

func TestCheckTellsTheResultsApart(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	down := gone(t, ada, bob)
	bob.waitCheck(echo, reachable)
	bob.waitCheck(down, noAnswer)
	ada.stop()
	bob.waitCheck(echo, offline)
	bob.stop()
	bob.waitCheck(echo, core.Check{State: core.ClientOffline})
}

// Who has no right learns neither whether the machine is connected nor what it speaks: every answer is the same.
func TestCheckWithoutARight(t *testing.T) {
	_, s := inviting(t)
	ada, _, _ := sharing(t, s)
	eve := partner(t, s, "Eve", "phone", false)
	old := partner(t, s, "Dan", "old", false)
	old.restart(protocol.Range{Min: 1, Max: 1})
	away := partner(t, s, "Carl", "desk", false)
	away.stop()

	_, want := eve.Connect(t.Context(), echo)
	_, err := eve.Check(t.Context(), echo)
	wantCode(t, err, output.CodeNotFound)
	if err.Error() != want.Error() {
		t.Errorf("check says %q, connect %q", err, want)
	}

	var first string
	for _, c := range []struct {
		target  *party
		service string
	}{{ada, "echo"}, {ada, "none"}, {old, "ssh"}, {away, "ssh"}, {&party{key: newKey(t)}, "echo"}} {
		_, err := eve.Probe(t.Context(), c.target.key.Public().Machine(), c.service)
		wantCode(t, err, output.CodeNotFound)
		if first == "" {
			first = err.Error()
		} else if err.Error() != first {
			t.Errorf("%s: %q, want %q", c.service, err, first)
		}
	}
}

func TestCheckWithAnOlderVersion(t *testing.T) {
	old := protocol.Range{Min: 1, Max: 1}
	for _, c := range []struct {
		name                 string
		server, caller, peer protocol.Range
		want                 core.Check
		offline              core.Check
	}{
		{"all current", protocol.Range{}, protocol.Range{}, protocol.Range{}, reachable, offline},
		{"server", old, protocol.Range{}, protocol.Range{}, oldServer, oldServer},
		{"caller", protocol.Range{}, old, protocol.Range{}, oldServer, oldServer},
		{"peer", protocol.Range{}, protocol.Range{}, old, oldPeer, offline},
		{"server and peer", old, protocol.Range{}, old, oldServer, oldServer},
		{"caller and peer", protocol.Range{}, old, old, oldServer, oldServer},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, ada, bob, _ := team(t, func(s *server.Server) {
				if c.server != (protocol.Range{}) {
					s.Versions = c.server
				}
			})
			ada.restart(c.peer)
			bob.restart(c.caller)
			if _, err := shares.Add(t.Context(), ada.store, shares.Share{Name: "echo", Target: answering(t)}); err != nil {
				t.Fatal(err)
			}
			ada.NamesChanged()
			if _, err := ada.Give(t.Context(), client.GiveRequest{Service: "echo", Person: "Bob"}); err != nil {
				t.Fatal(err)
			}
			// Connecting works whatever the versions are.
			testwait.Until(t, wait, "Bob to reach the service", func() bool {
				got, err := bob.through(echo, "hello")
				return err == nil && got == "hello"
			})
			bob.waitCheck(echo, c.want)
			ada.stop()
			testwait.Until(t, wait, "the server to miss the machine", func() bool { return len(s.Live().Machines) == 2 })
			bob.waitCheck(echo, c.offline)
		})
	}
}

func TestCheckEndsWithoutAnAnswer(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	ada.stop()
	taken := make(chan *mux.Stream, 16)
	ada.Client = client.New(ada.relay(), ada.key, "v0.1.0")
	ada.Names = func(context.Context) ([]string, error) { return []string{"echo"}, nil }
	ada.Streams = func(ctx context.Context, session *mux.Session) {
		for {
			st, err := session.Accept(ctx)
			if err != nil {
				return
			}
			taken <- st
		}
	}
	ada.stop = run(t, ada.Client)
	waitPhase(t, ada.Client, client.Connected)

	bob.SetCheckTimeout(testwait.Scaled(time.Second))
	done := make(chan error, 1)
	go func() {
		_, err := bob.Check(t.Context(), echo)
		done <- err
	}()
	// What the peer got is a check, not a connection, and the server shows none.
	st := <-taken
	if n := len(s.Live().Connections); n != 0 || st.Kind() != protocol.KindCheck {
		t.Errorf("kind %d, %d connections", st.Kind(), n)
	}
	wantCode(t, <-done, output.CodeUnreachable)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := bob.Check(ctx, echo); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// A check counts for the limit of connections, or its stream would be a way around it.
func TestCheckCountsForTheLimit(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	testwait.Until(t, wait, "the trial connections to go", func() bool { return len(s.Live().Connections) == 0 })
	limit(t, s, "", "", "1")
	held := bob.mustReach(ada, "echo")
	defer held.Close()
	wantEcho(t, held, "hello")
	_, err := bob.Check(t.Context(), echo)
	wantCode(t, err, output.CodeUnreachable)
	if !strings.Contains(err.Error(), "limit of connections") {
		t.Fatalf("got %v", err)
	}
}
