package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

const pageSettings kit.TabID = "settings"

// settingsPage is the form with the settings of this device. The page opens without the focus on the form, so that
// left and right go on to the next page; what was changed and not saved stays in the form.
type settingsPage struct {
	form    *kit.Form
	focused bool
}

func (m *model) settingsFocused() bool { return m.page == pageSettings && m.settings.focused }

func (m *model) focusSettings(on bool) {
	m.settings.focused = on
	m.settings.form.SetFocused(on)
}

// rebuildSettings builds the form again with the values in force.
func (m *model) rebuildSettings() error {
	fields, err := uiprefs.Settings{Schema: m.schema}.Fields(m.prefs)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(fields, func(f kit.FormField) bool { return f.ID == uiprefs.FieldStart })
	fields[at].Choices = m.startChoices()
	form, err := kit.NewForm(kit.FormSpec{Fields: fields, Keys: formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: kit.TextKeySave, Primary: true}}}, m.keys, m.text)
	if err != nil {
		return err
	}
	if m.settings.form != nil {
		form.Focus(m.settings.form.Focused())
	}
	m.settings.form = form
	m.focusSettings(m.settings.focused)
	return nil
}

// discardSettings brings the form back to the values in force.
func (m *model) discardSettings() {
	if err := m.rebuildSettings(); err != nil {
		m.fail(err)
	}
}

// startChoices are the pages shown now and the one in force, whose role may be gone.
func (m *model) startChoices() []kit.Choice {
	choices := []kit.Choice{{ID: kit.ChoiceID(startPage), Label: textSettingsFirst}}
	for _, p := range pages {
		if p.id != startPage && (string(p.id) == m.prefs.Start || slices.Contains(m.shown, p)) {
			choices = append(choices, kit.Choice{ID: kit.ChoiceID(p.id), Text: m.pageName(p)})
		}
	}
	return choices
}

// offerStartPages brings the choice of the start page up to the roles set up now, unless values wait to be saved.
func (m *model) offerStartPages() {
	if m.settings.form.Changed() {
		return
	}
	if err := m.rebuildSettings(); err != nil {
		m.fail(err)
	}
}

// settingsDone runs what the form reported for a key or a click. done is false for what the form leaves to the page.
func (m *model) settingsDone(action kit.ActionID, handled bool) (cmd tea.Cmd, done bool) {
	switch action {
	case actSave:
		return m.saveSettings(), true
	case actBack:
		if m.settings.form.Changed() { // the save bar names the key as discard
			m.discardSettings()
		} else {
			m.focusSettings(false)
		}
		return nil, true
	}
	return nil, handled
}

// settingsPointer takes the mouse on the form. A button acts without taking the focus, as its key does.
func (m *model) settingsPointer(res kit.MouseResult) tea.Cmd {
	if res.WheelSteps != 0 {
		m.settings.form.Wheel(res.WheelSteps)
		return nil
	}
	m.toast = kit.Toast{}
	action, handled := m.settings.form.Click(res)
	if action == "" && handled {
		m.focusSettings(true)
	}
	cmd, _ := m.settingsDone(action, handled)
	return cmd
}

// saveSettings keeps the values of the form and puts them in force; the start page counts from the next start.
func (m *model) saveSettings() tea.Cmd {
	if m.page != pageSettings {
		return nil
	}
	next, problems := uiprefs.Settings{Schema: m.schema}.Take(m.prefs, m.settings.form.Values(), m.text)
	if len(problems) > 0 {
		m.settings.form.SetProblems(problems)
		return nil
	}
	if err := uiprefs.Save(uiprefs.Path(m.dir), next, m.schema); err != nil {
		m.tell(kit.MessageError, m.text.Lookup(kit.TextSettingsNotSaved)+" "+err.Error())
		return nil
	}
	m.settings.form.MarkSaved()
	m.prefs = next
	m.restyle()
	if err := m.rebuildText(); err != nil {
		m.fail(err)
		return nil
	}
	m.tell(kit.MessageResult, m.text.Lookup(kit.TextSettingsSaved))
	return tea.Batch(m.askColors(), m.checkRelease())
}

func (m *model) settingsHints() []kit.Hint {
	switch {
	case m.page != pageSettings:
		return nil
	case m.settings.focused:
		return m.settings.form.Hints()
	}
	return []kit.Hint{{Action: actEnter, Label: textSettingsChange}}
}

func (m *model) settingsView(room kit.Rect) (string, []kit.Target) {
	lead := ""
	top := 0
	if room.Height >= 16 {
		lead = m.wrapped(m.text.Lookup(textSettingsLead), room.Width) + "\n\n"
		top = strings.Count(lead, "\n")
	}
	view, targets := m.settings.form.View(m.styles, room.Width, room.Height-top)
	return lead + view, kit.OffsetTargets(targets, room.X, room.Y+top)
}
