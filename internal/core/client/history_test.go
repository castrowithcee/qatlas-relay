package client_test

import (
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func TestMembersLearnOfTheHistory(t *testing.T) {
	_, s := inviting(t)
	ada, bob, _ := sharing(t, s)
	told := func(days uint32) {
		t.Helper()
		testwait.Until(t, wait, "both clients to be told", func() bool {
			return ada.Status().HistoryDays == days && bob.Status().HistoryDays == days
		})
	}
	told(0)
	testwait.Until(t, wait, "no connection", func() bool { return len(s.Live().Connections) == 0 })
	set := func(on bool) {
		t.Helper()
		if _, err := s.SetHistory(t.Context(), server.HistoryChange{Enabled: &on}); err != nil {
			t.Fatal(err)
		}
	}
	set(true)
	told(server.DefaultHistoryDays)

	conn := bob.mustReach(ada, "echo")
	wantEcho(t, conn, "hello")
	_ = conn.Close() // an abort
	var page server.HistoryPage
	testwait.Until(t, wait, "the entry", func() bool {
		var err error
		if page, err = s.History(t.Context(), server.HistoryFilter{Person: "Bob"}); err != nil {
			t.Fatal(err)
		}
		return len(page.Entries) == 1
	})
	if e := page.Entries[0]; e.From.Machine != "laptop" || e.To.Person != "Ada" || e.Service != "echo" || e.SentBytes == 0 || e.ReceivedBytes == 0 {
		t.Fatalf("got %+v", e)
	}
	set(false)
	told(0)
}
