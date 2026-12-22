package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

func TestToastRedrawsUntilItEndsOrIsClicked(t *testing.T) {
	m := newTestModel(t)
	now := time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)
	m.clock = func() time.Time { return now }
	m.tell(kit.MessageResult, "Done.")
	if _, cmd := m.Update(tea.FocusMsg{}); cmd == nil {
		t.Fatal("a standing toast asks for no drawing")
	}
	wantScreen(t, m, "Done.")
	now = now.Add(time.Minute)
	if _, cmd := m.Update(toastTickMsg{}); cmd != nil || m.toast.Active(now) {
		t.Fatal("an ended toast still asks for drawings")
	}

	m.tell(kit.MessageError, "Failed.")
	m.Update(tea.FocusMsg{})
	clickText(t, m, "Failed.")
	if m.toast.Text != "" {
		t.Fatal("a click leaves the toast")
	}
}
