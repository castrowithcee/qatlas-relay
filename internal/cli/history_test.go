package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// testHistory switches the history of a running server with a connected client.
func testHistory(t *testing.T, says func(string, ...string)) {
	t.Helper()
	says("The history is off", "server", "history")
	says("confirmation-required", "server", "history", "on")
	says("The history is off", "server", "history")
	says("keeps each entry for 30 days", "server", "history", "on", "--yes")
	testwait.Until(t, 20*time.Second, "the client to be told", func() bool {
		_, out, _ := run(t, "status")
		return strings.Contains(out, "keeps a history of connections")
	})
	says(`"history":true,"history_days":30`, "--output", "json", "status")
	says("confirmation-required", "server", "history", "keep", "7")
	says("keeps each entry for 40 days", "server", "history", "keep", "40")
	says("Entries deleted: 0", "server", "history", "delete", "--yes")
	says("is no day", "server", "history", "--since", "soon")
	says(`"history":false,"history_days":40`, "--output", "json", "server", "history", "off")
}

func TestShownHistory(t *testing.T) {
	page := server.HistoryPage{State: server.HistoryState{Enabled: true, Days: 1}, Entries: []server.PastConnection{
		{From: server.Party{Person: "Bob", Machine: "laptop"}, To: server.Party{Person: "Ada", Machine: "tower"}, Service: "ssh",
			SentBytes: 12, ReceivedBytes: 3 << 20}}}
	var out strings.Builder
	if err := showHistory(&out, output.FormatTable, page); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Bob/laptop", "Ada/tower", "ssh", "12 B", "3.0 MiB", "for 1 day."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q misses %s", out.String(), want)
		}
	}
	if rows := historyRows(page.Entries).Rows; len(rows) != 1 || rows[0]["to_person"] != "Ada" || rows[0]["sent_bytes"] != int64(12) {
		t.Errorf("got %v", rows)
	}
}
