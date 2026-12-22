package tui

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeWatcher is a server that tells what runs through it.
type fakeWatcher struct {
	live  server.Live
	err   error
	asked int
}

func (f *fakeWatcher) Live(context.Context, state.Mode) (server.Live, error) {
	f.asked++
	return f.live, f.err
}

func someLive() *fakeWatcher {
	since := time.Date(2020, 1, 2, 3, 4, 5, 0, time.Local)
	ada := server.Party{Person: "Ada", Machine: "laptop", MachineCode: "AAAAA"}
	bob := server.Party{Person: "Bob", Machine: "tower", MachineCode: "BBBBB"}
	return &fakeWatcher{live: server.Live{
		Machines: []server.ConnectedMachine{{Party: ada, Since: since}, {Party: bob, Since: since}},
		Connections: []server.Connection{{From: ada, To: bob, Service: "ssh", Since: since,
			SentBytes: 2048, ReceivedBytes: 3 << 20, SentRate: 12, ReceivedRate: 4096}},
	}}
}

func liveModel(t *testing.T, src *fakeWatcher) *model {
	t.Helper()
	m := newTestModel(t, state.RoleServer)
	m.live.src = src
	m.infos[0].Access = service.Manage
	settle(m, show(m, pageConnections))
	return m
}

func TestConnectionsFollowTheServer(t *testing.T) {
	src := someLive()
	m := liveModel(t, src)
	wantScreen(t, m, "Connected machines", "laptop", "Running connections", "Ada/laptop", "Bob/tower", "ssh", "2.0 KiB, 12 B/s", "3.0 MiB, 4.0 KiB/s")

	// A look at the roles asks again, and the ended connection leaves.
	src.live.Connections = nil
	_, cmd := m.Update(freshMsg{infos: m.infos})
	settle(m, cmd)
	wantScreen(t, m, "No connection is running.")

	src.live, src.err = server.Live{}, errors.New("unknown request")
	settle(m, press(m, "R"))
	wantScreen(t, m, "cannot be read: unknown request")

	src.err = nil
	settle(m, press(m, "R"))
	wantScreen(t, m, "No machine is connected.", "No connection is running.")
}

func TestConnectionsAskOneAtATime(t *testing.T) {
	m := liveModel(t, someLive())
	_, first := m.Update(freshMsg{infos: m.infos})
	if first == nil || !m.live.loading {
		t.Fatal("a look at the roles asks nothing")
	}
	m.Update(freshMsg{infos: m.infos})
	if m.loadLive() != nil {
		t.Fatal("a second question starts beside the first")
	}
	// The look in between is not lost: the answer leads to the next question.
	_, next := m.Update(liveMsg{})
	if next == nil || !m.live.loading {
		t.Fatal("the page does not ask again")
	}
}

func TestConnectionsNeedAServerToManage(t *testing.T) {
	m := newTestModel(t, state.RoleServer)
	src := someLive()
	m.live.src = src
	for access, want := range map[service.Access]string{"": "The server does not run.", service.Denied: "sudo usermod -aG qrelay-server"} {
		m.infos[0].Access = access
		settle(m, show(m, pageOperation))
		settle(m, show(m, pageConnections))
		wantScreen(t, m, want)
	}
	if src.asked != 0 {
		t.Fatal("a server out of reach was asked")
	}
}

// A click turns the keys and the wheel to the list it meant, tab does it without a mouse.
func TestConnectionsChooseAList(t *testing.T) {
	m := liveModel(t, someLive())
	clickText(t, m, "Bob/tower")
	if !m.live.second {
		t.Fatal("the click does not reach the connections")
	}
	clickText(t, m, "laptop")
	if m.live.second {
		t.Fatal("the click does not reach the machines")
	}
	typed(m, tea.KeyTab)
	if !m.live.second {
		t.Fatal("tab does not change the list")
	}
}

func TestGoldenConnections(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := liveModel(t, someLive())
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.Update(tea.WindowSizeMsg{Width: 100, Height: testHeight})
		checkGolden(t, "connections."+code, m)
		m.live.live = server.Live{}
		m.Update(liveMsg{})
		checkGolden(t, "connections-none."+code, m)
	}
}

// Every machine and connection has its line, and a long list scrolls within its share of the page.
func TestConnectionsShareTheRoom(t *testing.T) {
	src := someLive()
	m := liveModel(t, src)
	wantScreen(t, m, "Bob     tower")
	for range 40 {
		src.live.Machines = append(src.live.Machines, src.live.Machines[0])
		src.live.Machines[len(src.live.Machines)-1].MachineCode += fmt.Sprint(len(src.live.Machines))
	}
	settle(m, press(m, "R"))
	wantScreen(t, m, "Running connections", "Ada/laptop")
}

func TestSince(t *testing.T) {
	now := time.Date(2020, 1, 3, 12, 0, 0, 0, time.Local)
	for at, want := range map[time.Time]string{now.Add(-time.Hour): "11:00", now.Add(-24 * time.Hour): "01-02"} {
		if got := since(at, now); got != want {
			t.Errorf("%s shows as %q, want %q", at, got, want)
		}
	}
}
