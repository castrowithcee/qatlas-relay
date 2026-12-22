package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func (f *fakeInviter) DefaultLimits(context.Context, state.Mode) (server.Limits, error) {
	return f.everybody, f.err
}

func (f *fakeInviter) SetLimits(_ context.Context, _ state.Mode, c server.LimitChange) error {
	f.limited = append(f.limited, c)
	return f.err
}

func TestSetLimits(t *testing.T) {
	src := ada()
	m := membersModel(t, src, pageMembers)
	if strings.Contains(m.view, "LIMIT") {
		t.Fatalf("a list without any limit shows a column:\n%s", m.view)
	}

	press(m, "l")
	wantScreen(t, m, "Ada", "default (no limit)")
	typed(m, tea.KeyF2) // nothing touched, nothing sent
	if m.members.limits.form != nil || len(src.limited) != 0 {
		t.Fatalf("got %+v", src.limited)
	}

	press(m, "l")
	typed(m, tea.KeyTab, "fast", tea.KeyF2)
	wantScreen(t, m, "Choose \"a value\" above")
	typed(m, tea.KeyEscape)
	press(m, "l")
	typed(m, tea.KeyRight, tea.KeyRight, tea.KeyTab, "fast", tea.KeyF2)
	wantScreen(t, m, "Write a speed from 1KiB")
	typed(m, tea.KeyEscape)
	press(m, "l")
	// The saved limits are read again; the fake server holds them from here on.
	src.members[0].Limits = server.Limits{Speed: 2 << 20, Connections: 3}
	typed(m, tea.KeyRight, tea.KeyTab, tea.KeyTab, tea.KeyRight, tea.KeyRight, tea.KeyTab, "1", tea.KeyF2)
	if len(src.limited) != 1 {
		t.Fatalf("got %+v\n%s", src.limited, m.view)
	}
	got := src.limited[0]
	if got.Person != "Ada" || got.Speed == nil || *got.Speed != (server.LimitSetting{}) ||
		got.Connections == nil || *got.Connections != (server.LimitSetting{Value: 1}) {
		t.Fatalf("got %+v", got)
	}

	wantScreen(t, m, "LIMIT", "2.0 MiB/s, 3×")

	press(m, "L")
	typed(m, tea.KeyRight, tea.KeyTab, "500KiB", tea.KeyF2)
	if got := src.limited[len(src.limited)-1]; got.Person != "" || got.Speed == nil || got.Speed.Value != 500<<10 || got.Connections != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestGoldenLimits(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		src := adaAndBob()
		src.everybody = server.Limits{Speed: 2 << 20}
		own := int64(3)
		src.members[0].Own = server.OwnLimits{Connections: &own}
		src.members[0].Limits = server.Limits{Speed: 2 << 20, Connections: 3}
		m := membersModel(t, src, pageMembers)
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		checkGolden(t, "members-limited."+code, m)
		press(m, "l")
		checkGolden(t, "limit-form."+code, m)
		typed(m, tea.KeyEscape)
		press(m, "L")
		checkGolden(t, "limit-all-form."+code, m)
	}
}
