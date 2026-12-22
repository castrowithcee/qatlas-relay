package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

func TestShownConnections(t *testing.T) {
	ada, bob := server.Party{Person: "Ada", Machine: "tower"}, server.Party{Person: "Bob", Machine: "laptop"}
	live := server.Live{Machines: []server.ConnectedMachine{{Party: bob, Since: time.Now()}},
		Connections: []server.Connection{{From: bob, To: ada, Service: "ssh", SentBytes: 12, ReceivedBytes: 3 << 20, SentRate: 2048}}}
	var out strings.Builder
	if err := showLive(&out, live); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Bob/laptop", "Ada/tower", "ssh", "12 B", "3.0 MiB", "2.0 KiB/s"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q misses %s", out.String(), want)
		}
	}
	rows := liveRows(live).Rows
	if len(rows) != 2 || rows[0]["type"] != "machine" || rows[1]["to_person"] != "Ada" || rows[1]["sent_bytes"] != int64(12) {
		t.Errorf("got %v", rows)
	}
}

// wantNobodyConnected asks a running server that no machine has joined.
func wantNobodyConnected(t *testing.T) {
	t.Helper()
	if _, out, errOut := run(t, "server", "connections"); !strings.Contains(out, "No machine is connected") {
		t.Errorf("got %q, stderr %q", out, errOut)
	}
	if _, out, errOut := run(t, "--output", "compact", "server", "connections"); !strings.Contains(out, "type|person|") {
		t.Errorf("got %q, stderr %q", out, errOut)
	}
}
