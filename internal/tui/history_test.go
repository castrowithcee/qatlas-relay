package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeHistorian is a server with a history.
type fakeHistorian struct {
	page    server.HistoryPage
	err     error
	filters []server.HistoryFilter
	changes []server.HistoryChange
	deleted int
}

func (f *fakeHistorian) Read(_ context.Context, _ state.Mode, filter server.HistoryFilter) (server.HistoryPage, error) {
	f.filters = append(f.filters, filter)
	return f.page, f.err
}

func (f *fakeHistorian) Set(_ context.Context, _ state.Mode, c server.HistoryChange) (server.HistoryState, error) {
	f.changes = append(f.changes, c)
	if c.Enabled != nil {
		f.page.State.Enabled = *c.Enabled
	}
	if c.Days != nil {
		f.page.State.Days = *c.Days
	}
	return f.page.State, f.err
}

func (f *fakeHistorian) Delete(context.Context, state.Mode) (int64, error) {
	f.deleted++
	n := len(f.page.Entries)
	f.page.Entries = nil
	return int64(n), f.err
}

func someHistory(enabled bool) *fakeHistorian {
	f := &fakeHistorian{page: server.HistoryPage{State: server.HistoryState{Enabled: enabled, Days: 30}}}
	if enabled {
		at := time.Date(2020, 1, 2, 3, 4, 0, 0, time.Local)
		f.page.Entries = []server.PastConnection{{From: server.Party{Person: "Ada", Machine: "laptop"}, To: server.Party{Person: "Bob", Machine: "tower"},
			Service: "ssh", Started: at, Ended: at.Add(5 * time.Minute), SentBytes: 2048, ReceivedBytes: 3 << 20}}
	}
	return f
}

func historyModel(t *testing.T, src *fakeHistorian) *model {
	t.Helper()
	m := liveModel(t, someLive())
	m.live.history.src = src
	settle(m, press(m, "h"))
	return m
}

func TestHistorySwitchesOnOnlyAfterAQuestion(t *testing.T) {
	src := someHistory(false)
	m := historyModel(t, src)
	wantScreen(t, m, "The history is off.")
	press(m, "w")
	wantScreen(t, m, "All members of the relay see")
	typed(m, tea.KeyEscape)
	if len(src.changes) != 0 {
		t.Fatal("switched on without a yes")
	}
	press(m, "w")
	settle(m, clickText(t, m, "enter turn on"))
	wantScreen(t, m, "keeps each entry for 30 days", "No connection has ended yet.")
	settle(m, press(m, "w"))
	wantScreen(t, m, "The history is off.")
}

func TestHistoryAsksBeforeItDeletes(t *testing.T) {
	src := someHistory(true)
	m := historyModel(t, src)
	wantScreen(t, m, "Ada/laptop", "Bob/tower", "01-02 03:04", "03:09", "2.0 KiB", "3.0 MiB")

	// A longer time needs no question, a shorter one does.
	press(m, "K")
	typed(m, tea.KeyBackspace, tea.KeyBackspace, "60")
	settle(m, save(m))
	if len(src.changes) != 1 || *src.changes[0].Days != 60 {
		t.Fatalf("changes %v", src.changes)
	}
	press(m, "K")
	typed(m, tea.KeyBackspace, tea.KeyBackspace, "7")
	settle(m, save(m))
	wantScreen(t, m, "Keep each entry for 7 days only?")
	if len(src.changes) != 1 {
		t.Fatal("shortened without a yes")
	}
	settle(m, clickText(t, m, "enter shorten"))
	if len(src.changes) != 2 || *src.changes[1].Days != 7 {
		t.Fatalf("changes %v", src.changes)
	}

	press(m, "d")
	typed(m, tea.KeyEscape)
	if src.deleted != 0 {
		t.Fatal("deleted without a yes")
	}
	press(m, "d")
	m.clicks = kit.Clicks{} // a click as quick as this one after the last is none on a new window
	settle(m, clickText(t, m, "enter delete all"))
	wantScreen(t, m, "Entries deleted: 1.", "No connection has ended yet.")
}

func save(m *model) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyF2})
	return cmd
}

func TestHistoryTakesNoOutdatedAnswer(t *testing.T) {
	src := someHistory(true)
	m := historyModel(t, src)
	_, first := m.Update(freshMsg{infos: m.infos})
	if first == nil || !m.live.history.loading {
		t.Fatal("a look at the roles asks nothing")
	}
	// Another filter while the question is on its way starts no second one.
	press(m, "f")
	typed(m, "Ada")
	if cmd := save(m); cmd != nil || m.live.history.person != "Ada" {
		t.Fatalf("a second question, filter %q", m.live.history.person)
	}
	_, next := m.Update(first())
	if m.live.history.known || next == nil {
		t.Fatal("the answer to the old filter was taken")
	}
	src.page.More = true
	settle(m, next)
	if got := src.filters[len(src.filters)-1].Person; got != "Ada" {
		t.Fatalf("asked for %q", got)
	}
	wantScreen(t, m, "Filter: Person Ada", "Only the newest 1 entries show")

	src.page.State.Problem, src.page.More = "disk full", false
	settle(m, press(m, "R"))
	wantScreen(t, m, "The history is incomplete: disk full")
	src.err = errors.New("unknown request")
	settle(m, press(m, "R"))
	wantScreen(t, m, "cannot be read: unknown request")
	typed(m, tea.KeyEscape)
	wantScreen(t, m, "Connected machines", "The history is incomplete: disk full")
}

func TestClientShowsThatAHistoryIsKept(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	s := client.Status{Phase: client.Connected, Relay: "Home", HistoryDays: 30}
	m.infos[0].Connection = &s
	show(m, pageStatus)
	wantScreen(t, m, "keeps a history of connections, each entry for 30 days")
	s.HistoryDays = 0
	show(m, pageStatus)
	if got := m.connectionText(s); strings.Contains(got, "history") {
		t.Fatalf("the note stays: %s", got)
	}
}

func TestGoldenHistory(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		for name, on := range map[string]bool{"history": true, "history-off": false} {
			m := historyModel(t, someHistory(on))
			m.prefs.Language = pref
			if err := m.rebuildText(); err != nil {
				t.Fatal(err)
			}
			m.Update(tea.WindowSizeMsg{Width: 80, Height: testHeight})
			checkGolden(t, name+"."+code, m)
		}
	}
}
