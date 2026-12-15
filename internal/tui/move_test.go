package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func operationModel(t *testing.T, src *fakeSetup) *model {
	t.Helper()
	m := newTestModel(t, state.RoleServer)
	m.setup.src, m.infos[0].Access = src, service.Manage
	m.page = "server-operation"
	m.refresh()
	return m
}

func TestExportTheServer(t *testing.T) {
	src := &fakeSetup{}
	m := operationModel(t, src)
	press(m, "h")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "Say which file.")
	typed(m, "/tmp/x", tea.KeyTab, "short", tea.KeyF2)
	wantScreen(t, m, "Use at least 12 characters.")
	typed(m, " but longer", tea.KeyTab, "other", tea.KeyF2)
	wantScreen(t, m, "The two passwords differ.")
	if strings.Contains(m.view, "but longer") || len(src.exported) != 0 {
		t.Fatalf("exported %q, screen:\n%s", src.exported, ansi.Strip(m.view))
	}
	typed(m, tea.KeyBackspace, tea.KeyBackspace, tea.KeyBackspace, tea.KeyBackspace, tea.KeyBackspace, "short but longer")
	src.fail = errors.New("/tmp/x exists already")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "exists already")
	src.fail = nil
	typed(m, tea.KeyF2)
	if want := "system /tmp/x short but longer"; len(src.exported) != 2 || src.exported[1] != want {
		t.Fatalf("got %q", src.exported)
	}
	wantScreen(t, m, "The server is in /tmp/x.")
}

func TestImportAServer(t *testing.T) {
	src := &fakeSetup{check: &core.Error{Message: "needs rights", NextStep: "Use sudo."}}
	m := newTestModel(t)
	m.setup.src = src
	press(m, "h")
	typed(m, tea.KeyTab, "/tmp/x", tea.KeyTab, "wrong", tea.KeyF2)
	wantScreen(t, m, "needs rights", "Use sudo.")
	src.check = nil
	typed(m, tea.KeyF2)
	wantScreen(t, m, "does not open this export")
	for range "wrong" {
		typed(m, tea.KeyBackspace)
	}
	typed(m, "right password", tea.KeyF2)
	// Nothing changes before the question, which says what is lost.
	if len(src.applied) != 0 {
		t.Fatalf("applied %q", src.applied)
	}
	wantScreen(t, m, "moved.example", "Home", "Its members cannot connect")
	typed(m, tea.KeyEnter)
	if !slices.Equal(src.applied, []string{"moved.example"}) {
		t.Fatalf("applied %q", src.applied)
	}
}

func TestGoldenMoveTheServer(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := operationModel(t, &fakeSetup{})
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		checkGolden(t, "operation."+code, m)
		press(m, "h")
		typed(m, tea.KeyTab, "/root/relay.export", tea.KeyTab, "right password")
		checkGolden(t, "move-form."+code, m)
		typed(m, tea.KeyUp, tea.KeyUp, tea.KeyRight, tea.KeyF2)
		checkGolden(t, "move-ask."+code, m)
		if strings.Contains(ansi.Strip(m.view), "%!") {
			t.Fatal("a text misses a value")
		}
	}
}
