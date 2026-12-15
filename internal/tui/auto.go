package tui

import (
	"errors"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// autosOf reads what is known about the updates of the programs that the roles in infos run.
func (m *model) autosOf(infos []service.RoleInfo) map[state.Mode]update.Auto {
	autos := map[state.Mode]update.Auto{}
	if m.readAuto == nil {
		return autos
	}
	for _, i := range infos {
		if _, read := autos[i.Mode]; read || i.Service == service.NotInstalled {
			continue
		}
		if a, err := m.readAuto(i.Mode); err == nil {
			autos[i.Mode] = a
		}
	}
	return autos
}

// infoOf is the role that the page p shows, or nil.
func (m *model) infoOf(p page) *service.RoleInfo {
	for i := range m.infos {
		if m.infos[i].Role == p.role {
			return &m.infos[i]
		}
	}
	return nil
}

// neededMessage warns on every page of a client that the server needs an update of this machine.
func (m *model) neededMessage() *kit.Message {
	for _, i := range m.infos {
		id := textUpdateNeededNow
		needed, release := update.NeededBy(i.Connection)
		switch needed {
		case "":
			continue
		case update.NeededSoon:
			id = textUpdateNeededSoon
		}
		text := m.text.Lookup(id)
		if release != "" {
			text += " " + m.text.Lookup(textNeededRelease, release)
		}
		return &kit.Message{Kind: kit.MessageWarning, Text: text}
	}
	return nil
}

// availableText tells on the page that shows how a role runs about the update of its program.
func (m *model) availableText(p page) string {
	if p.id != "client-status" && p.id != "server-operation" {
		return ""
	}
	i := m.infoOf(p)
	if i == nil {
		return ""
	}
	a, ok := m.autos[i.Mode]
	if text := m.autoText(a); ok && text != "" {
		return "\n\n" + text
	}
	return ""
}

// autoText tells about an available release and how it gets installed, or why that does not work.
func (m *model) autoText(a update.Auto) string {
	text := ""
	add := func(id kit.TextID, args ...any) {
		if text != "" {
			text += "\n"
		}
		text += m.text.Lookup(id, args...)
	}
	if a.Missing && a.On {
		add(textAutoMissing)
	}
	if a.Problem != "" {
		add(textAutoProblem, a.Problem)
	}
	if a.Available == "" {
		return text
	}
	add(textUpdatesAvailable, a.Available)
	switch {
	case !a.On:
		add(textAutoByHand, a.Command())
	case a.WaitingSince != nil:
		add(textAutoWaits, a.WaitingSince.Local().Format("2006-01-02 15:04"))
		add(textAutoCut, a.Command())
	case !a.Installs || a.Missing || a.Problem != "":
		add(textAutoByHand, a.Command())
	default:
		add(textAutoSoon)
	}
	return text
}

// autoLine is the switch as the page of the updates shows it.
func (m *model) autoLine() string {
	a, err := m.updates.src.Auto()
	switch {
	case err != nil:
		return err.Error()
	case a.On:
		return m.text.Lookup(textAutoOn)
	}
	return m.text.Lookup(textAutoOff)
}

// switchAuto turns the automatic updates of this program on or off.
func (m *model) switchAuto() {
	if !showsUpdates(m.page) || m.updates.src == nil {
		return
	}
	a, err := m.updates.src.Auto()
	if err == nil {
		err = m.updates.src.SetAuto(!a.On)
	}
	if err == nil {
		return
	}
	var e *core.Error
	if errors.As(err, &e) {
		m.message = &kit.Message{Kind: kit.MessageError, Text: e.Message + ". " + e.NextStep}
		return
	}
	m.fail(err)
}
