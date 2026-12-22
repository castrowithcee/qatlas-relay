package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// choose puts a value in a field of the settings, as if the person had picked it.
func choose(t *testing.T, m *model, field kit.FieldID, value string) {
	t.Helper()
	if err := m.settings.form.SetValue(field, kit.FormValue{Choice: kit.ChoiceID(value)}); err != nil {
		t.Fatal(err)
	}
	m.refresh()
}

func TestSettingsApplyOnceSavedAndSurviveANewRole(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay")
	m := modelIn(t, dir, nil)
	show(m, pageSettings)
	choose(t, m, uiprefs.FieldLanguage, uiprefs.LanguageGerman)
	choose(t, m, uiprefs.FieldTheme, "nord")
	choose(t, m, uiprefs.FieldMouse, string(uiprefs.ChoiceOff))
	if m.prefs.Language != uiprefs.LanguageEnglish {
		t.Fatal("a value applies before it is saved")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF2})
	wantScreen(t, m, "Einstellungen", "Auf diesem Gerät gespeichert.")
	if m.View().MouseMode != tea.MouseModeNone || m.settings.form.Changed() {
		t.Fatal("the saved values are not in force")
	}
	again := modelIn(t, dir, []state.Role{state.RoleClient})
	if again.prefs.Language != uiprefs.LanguageGerman || again.prefs.Theme != "nord" || again.prefs.MouseEnabled {
		t.Fatalf("the settings were not kept: %+v", again.prefs)
	}
	if again.toast.Text != "" || again.page != pageStatus {
		t.Fatalf("page %s, toast %+v", again.page, again.toast)
	}
}

// A file that an earlier version wrote has no key for the footer, the icons or the check for a release.
func TestSettingsOfAnEarlierVersionLoad(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(uiprefs.Path(dir), []byte("theme: nord\nstart: client-rights\nicons: unicode\nlanguage: deutsch\nmouse: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := modelIn(t, dir, []state.Role{state.RoleClient})
	if m.toast.Text != "" {
		t.Fatalf("a warning: %s", m.toast.Text)
	}
	if m.prefs.Theme != "nord" || m.prefs.Language != uiprefs.LanguageGerman || m.page != pageRights || !m.prefs.ReleaseCheck {
		t.Fatalf("page %s, settings %+v", m.page, m.prefs)
	}
}

func TestSettingsFormTakesAndLeavesTheFocus(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: testWidth, Height: testHeight}, {Width: minWidth, Height: minHeight}} {
		m := newTestModel(t, state.RoleClient)
		m.Update(size)
		show(m, pageSettings)
		enter(m)
		was := m.settings.form.Values()[uiprefs.FieldTheme]
		typed(m, nextValue)
		if m.page != pageSettings || m.settings.form.Values()[uiprefs.FieldTheme].Choice == was.Choice {
			t.Fatal("the list does not change the value of the field")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		if m.settings.focused {
			t.Fatal("up does not leave the form from the first field")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		if m.page != pageStatus {
			t.Fatalf("right leads to %s", m.page)
		}
		// What was not saved waits for the person.
		show(m, pageSettings)
		if !m.settings.form.Changed() {
			t.Fatal("the changed value is gone")
		}
		enter(m)
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.settings.form.Changed() || !m.settings.focused {
			t.Fatal("back does not discard the changes")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.settings.focused {
			t.Fatal("back does not leave the form")
		}
	}
}

func TestSettingsSaveByClick(t *testing.T) {
	dir := t.TempDir()
	m := modelIn(t, dir, nil)
	m.Update(tea.WindowSizeMsg{Width: testWidth, Height: 60})
	show(m, pageSettings)
	choose(t, m, uiprefs.FieldIcons, uiprefs.IconsNone)
	clickText(t, m, "save ]")
	if prefs, _ := uiprefs.Load(uiprefs.Path(dir), m.schema); prefs.Icons != uiprefs.IconsNone || strings.Contains(m.view, "✲") {
		t.Fatalf("got %+v:\n%s", prefs, m.view)
	}
}

func TestStartPageOffersThePagesOfTheRoles(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	ids := func() (out []string) {
		for _, c := range m.startChoices() {
			out = append(out, string(c.ID))
		}
		return out
	}
	if got := ids(); !slices.Contains(got, string(startPage)) || !slices.Contains(got, string(pageShares)) || slices.Contains(got, string(pageMembers)) {
		t.Fatalf("got %v", got)
	}
	m.prefs.Start = string(pageMembers) // kept while its role is gone
	if got := ids(); !slices.Contains(got, string(pageMembers)) {
		t.Fatalf("got %v", got)
	}
}

func TestGoldenSettings(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := newTestModel(t, state.RoleClient)
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		show(m, pageSettings)
		checkGolden(t, "settings."+code, m)
		enter(m)
		checkGolden(t, "settings-focus."+code, m)
	}
}
