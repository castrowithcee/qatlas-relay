package server

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// keeping is a server with a state and a clock that the test sets, without a listener.
type keeping struct {
	*Server
	t     *testing.T
	clock time.Time
}

func newKeeping(t *testing.T) *keeping {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	settings, err := LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	k := &keeping{Server: New(settings, store, "v0.1.0"), t: t, clock: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}
	k.history.now = func() time.Time { return k.clock }
	if err := k.loadHistory(t.Context()); err != nil {
		t.Fatal(err)
	}
	return k
}

func (k *keeping) set(on bool, days int) {
	k.t.Helper()
	if _, err := k.SetHistory(k.t.Context(), HistoryChange{Enabled: &on, Days: &days}); err != nil {
		k.t.Fatal(err)
	}
}

// connection starts a connection of a person with this name.
func (k *keeping) connection(name string) (*flow, func()) {
	var id protocol.MemberID
	copy(id[:], name)
	f := &flow{from: Party{PersonID: id, Person: name}, to: Party{Person: "Ada"}, service: "ssh"}
	return f, k.track(f)
}

func (k *keeping) entries(f HistoryFilter) []PastConnection {
	k.t.Helper()
	page, err := k.History(k.t.Context(), f)
	if err != nil {
		k.t.Fatal(err)
	}
	return page.Entries
}

func TestHistoryIsOffUntilSwitchedOn(t *testing.T) {
	k := newKeeping(t)
	if got := k.HistoryState(); got != (HistoryState{Days: DefaultHistoryDays}) || k.announcedHistory() != 0 {
		t.Fatalf("got %+v", got)
	}
	_, done := k.connection("Bob")
	done()
	running, done := k.connection("Bob")
	running.count.Sent.Add(100)
	k.clock = k.clock.Add(time.Hour)
	k.set(true, 30)
	switched := k.clock
	running.count.Sent.Add(7)
	running.count.Received.Add(9)
	k.clock = k.clock.Add(time.Minute)
	done()
	got := k.entries(HistoryFilter{})
	if len(got) != 1 || !got[0].Started.Equal(switched) || !got[0].Ended.Equal(k.clock) || got[0].SentBytes != 7 ||
		got[0].ReceivedBytes != 9 || got[0].From.Person != "Bob" || got[0].To.Person != "Ada" || got[0].Service != "ssh" {
		t.Fatalf("got %+v", got)
	}

	running, done = k.connection("Bob")
	running.count.Sent.Add(50)
	k.set(false, 30)
	k.clock = k.clock.Add(time.Hour)
	k.set(true, 30)
	switched = k.clock
	running.count.Sent.Add(3)
	done()
	if got = k.entries(HistoryFilter{}); len(got) != 2 || !got[0].Started.Equal(switched) || got[0].SentBytes != 3 {
		t.Fatalf("got %+v", got)
	}
	_, done = k.connection("Bob")
	k.set(false, 30)
	done()
	if got = k.entries(HistoryFilter{}); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
}

// end records a connection of a person that starts and ends now.
func (k *keeping) end(name string) {
	_, done := k.connection(name)
	done()
}

func (k *keeping) stored() (n int) {
	k.t.Helper()
	if err := k.store.SQL().QueryRow("SELECT count(*) FROM history").Scan(&n); err != nil {
		k.t.Fatal(err)
	}
	return n
}

const day = 24 * time.Hour

// twoEntries is a history with a connection of Bob ten days before one of Eve.
func twoEntries(t *testing.T) *keeping {
	t.Helper()
	k := newKeeping(t)
	k.set(true, 30)
	k.end("Bob")
	k.clock = k.clock.Add(10 * day)
	k.end("Eve")
	return k
}

func TestHistoryFilters(t *testing.T) {
	k := twoEntries(t)
	// Neither has a row in members, like removed persons.
	for _, c := range []struct {
		filter HistoryFilter
		want   []string
	}{
		{HistoryFilter{Person: "Bob"}, []string{"Bob"}},
		{HistoryFilter{Person: codeOfName("Eve")}, []string{"Eve"}},
		{HistoryFilter{Person: "Nobody"}, nil},
		{HistoryFilter{Since: k.clock.Add(-day)}, []string{"Eve"}},
		{HistoryFilter{Until: k.clock.Add(-day)}, []string{"Bob"}},
		{HistoryFilter{}, []string{"Eve", "Bob"}},
	} {
		var got []string
		for _, e := range k.entries(c.filter) {
			got = append(got, e.From.Person)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%+v: got %v, want %v", c.filter, got, c.want)
		}
	}
	if page, err := k.History(t.Context(), HistoryFilter{Limit: 1}); err != nil || len(page.Entries) != 1 || !page.More {
		t.Fatalf("got %+v, %v", page, err)
	}
}

// Expired entries are not read before they are deleted, and they are deleted while the history is off.
func TestHistoryExpiresAndIsDeleted(t *testing.T) {
	k := twoEntries(t)
	k.entries(HistoryFilter{}) // writes what waits
	k.set(false, 30)
	k.clock = k.clock.Add(21 * day)
	if got := k.entries(HistoryFilter{}); len(got) != 1 || k.stored() != 2 {
		t.Fatalf("got %+v of %d", got, k.stored())
	}
	k.purgeHistory(t.Context())
	if k.stored() != 1 {
		t.Fatalf("%d entries", k.stored())
	}
	k.set(false, 1) // a shorter time takes effect at once
	if k.stored() != 0 {
		t.Fatalf("%d entries", k.stored())
	}
	k.set(true, 30)
	k.end("Bob")
	if n, err := k.DeleteHistory(t.Context()); err != nil || n != 1 || k.stored() != 0 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	if _, err := k.SetHistory(t.Context(), HistoryChange{Days: new(0)}); err == nil {
		t.Fatal("no days were accepted")
	}
}

func codeOfName(name string) string {
	var id protocol.MemberID
	copy(id[:], name)
	return id.SecurityCode()
}

func TestHistoryThatCannotBeWritten(t *testing.T) {
	k := newKeeping(t)
	k.set(true, 30)
	exec := func(query string) {
		t.Helper()
		if err := k.store.Write(t.Context(), func(tx state.Tx) error {
			_, err := tx.ExecContext(context.Background(), query)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TRIGGER full BEFORE INSERT ON history BEGIN SELECT RAISE(ABORT, 'disk full'); END")
	for range maxUnwritten + 5 {
		_, done := k.connection("Bob")
		done()
	}
	k.flushHistory(t.Context())
	if got := k.HistoryState(); got.Problem == "" || len(k.history.pending) != maxUnwritten || k.history.lost != 5 {
		t.Fatalf("got %+v with %d waiting and %d lost", got, len(k.history.pending), k.history.lost)
	}
	exec("DROP TRIGGER full")
	// Stopping writes what still waits.
	ctx, cancel := context.WithCancel(t.Context())
	stop, err := k.keepHistory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	stop()
	if len(k.history.pending) != 0 || k.history.writeFailed != nil {
		t.Fatalf("%d waiting: %v", len(k.history.pending), k.history.writeFailed)
	}
}
