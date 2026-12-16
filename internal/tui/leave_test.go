package tui

import (
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

func TestLeaveTheRelay(t *testing.T) {
	src := &fakeJoiner{err: errors.New("no answer")}
	m := withConnection(t, uiprefs.LanguageEnglish, waitingStatus())
	m.join.src = src
	press(m, "h")
	typed(m, tea.KeyEnter)
	if m.leave.ask != nil || len(src.left) != 0 {
		t.Fatal("enter left the relay")
	}
	press(m, "h")
	settle(m, press(m, "y"))
	wantScreen(t, m, "no answer")
	src.err = nil
	press(m, "h")
	settle(m, press(m, "d"))
	wantScreen(t, m, "its client is removed")
	src.idle = errors.New("started by hand")
	press(m, "h")
	settle(m, press(m, "y"))
	wantScreen(t, m, "still runs, without a relay")
	if !slices.Equal(src.left, []bool{false, true, false}) {
		t.Fatalf("got %v", src.left)
	}
}

func TestWhoCanLeave(t *testing.T) {
	for phase, want := range map[client.Phase]bool{client.Unset: false, client.Removed: true, client.Connected: true, client.Waiting: false} {
		src := &fakeJoiner{}
		m := withConnection(t, uiprefs.LanguageEnglish, client.Status{Phase: phase})
		m.join.src = src
		if press(m, "h"); (m.leave.ask != nil) != want {
			t.Errorf("%s: the question opens: %v", phase, !want)
		}
		if !want {
			continue
		}
		// With one machine there is no choice.
		if press(m, "d"); m.leave.ask == nil || len(src.left) != 0 {
			t.Errorf("%s: the person left", phase)
		}
	}
}

func TestRemoveAMember(t *testing.T) {
	src := ada()
	m := membersModel(t, src, pageMembers)
	typed(m, tea.KeyDown)
	press(m, "d")
	wantScreen(t, m, "Remove the machine phone, or Ada with all machines?")
	typed(m, tea.KeyEnter)
	if m.members.ask != nil || len(src.removed) != 0 {
		t.Fatal("enter removed the machine")
	}
	press(m, "d")
	settle(m, press(m, "y"))
	press(m, "d")
	settle(m, press(m, "d"))
	person := src.members[0]
	if !slices.Equal(src.removed, []server.Removal{{Person: person.Code, Machine: person.Machines[1].Code}, {Person: person.Code}}) {
		t.Fatalf("got %+v", src.removed)
	}
}

func TestGoldenLeave(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := withConnection(t, pref, waitingStatus())
		press(m, "h")
		checkGolden(t, "leave."+code, m)
		m = membersModel(t, ada(), pageMembers)
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		press(m, "d")
		checkGolden(t, "member-remove."+code, m)
	}
}
