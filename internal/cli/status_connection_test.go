package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

func TestConnectionInTheStatus(t *testing.T) {
	retry := time.Now()
	const address = "https://relay.example"
	for _, c := range []struct {
		name   string
		status client.Status
		text   []string
		row    output.Row
	}{
		{"unset", client.Status{Phase: client.Unset}, []string{"belongs to no relay"}, output.Row{"connection": "not set up"}},
		{"connected", client.Status{Phase: client.Connected, Address: address, Relay: "Home"},
			[]string{"connected to Home at " + address}, output.Row{"connection": "connected", "relay": address}},
		{"too old", client.Status{Phase: client.Waiting, Address: address, Retry: &retry,
			Problem: &client.Problem{Reason: client.ClientTooOld, Release: "9.0.0"}},
			[]string{"not connected to " + address, "too old for the server", "release 9.0.0 or newer", "tries again at"},
			output.Row{"connection": "waiting", "relay": address, "problem": "client-old", "needed_release": "9.0.0"}},
	} {
		var out bytes.Buffer
		if err := writeConnections(&out, []service.RoleInfo{{}, {Connection: &c.status}}); err != nil {
			t.Fatal(err)
		}
		for _, want := range c.text {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: %q misses %q", c.name, out.String(), want)
			}
		}
		row := output.Row{}
		addConnection(row, &c.status)
		if len(row) != len(c.row) {
			t.Errorf("%s: got %v, want %v", c.name, row, c.row)
		}
		for k, v := range c.row {
			if row[k] != v {
				t.Errorf("%s: %s is %v, want %v", c.name, k, row[k], v)
			}
		}
	}
}
