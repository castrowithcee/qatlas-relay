package client_test

import (
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func TestServerShowsWhatRuns(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	until := func(what string, ok func(server.Live) bool) server.Live {
		t.Helper()
		var live server.Live
		testwait.Until(t, wait, what, func() bool { live = s.Live(); return ok(live) })
		return live
	}
	none := func(l server.Live) bool { return len(l.Connections) == 0 }
	until("both machines and no connection", func(l server.Live) bool { return len(l.Machines) == 2 && none(l) })

	conn := bob.mustReach(ada, "echo")
	wantEcho(t, conn, "hello")
	first := until("the connection", func(l server.Live) bool { return len(l.Connections) == 1 }).Connections[0]
	if first.From.Person != "Bob" || first.From.Machine != "laptop" || first.To.Person != "Ada" || first.To.Machine != "tower" ||
		first.Service != "echo" || first.Since.IsZero() || first.SentBytes == 0 || first.ReceivedBytes == 0 {
		t.Fatalf("got %+v", first)
	}
	wantEcho(t, conn, "more")
	until("both directions to grow", func(l server.Live) bool {
		return len(l.Connections) == 1 && l.Connections[0].SentBytes > first.SentBytes && l.Connections[0].ReceivedBytes > first.ReceivedBytes
	})
	_ = conn.Close() // an abort
	until("the aborted connection to go", none)

	wantEcho(t, bob.mustReach(ada, "echo"), "hello")
	until("the next connection", func(l server.Live) bool { return len(l.Connections) == 1 })
	bob.stop()
	until("the machine and its connection to go", func(l server.Live) bool { return len(l.Machines) == 1 && none(l) })
}
