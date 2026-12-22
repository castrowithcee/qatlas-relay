package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// limiter sees and sets the limits of the members of the running server of a mode.
type limiter interface {
	DefaultLimits(ctx context.Context, mode state.Mode) (server.Limits, error)
	SetLimits(ctx context.Context, mode state.Mode, c server.LimitChange) error
}

func (serverMembers) DefaultLimits(ctx context.Context, mode state.Mode) (server.Limits, error) {
	return control.DefaultLimits(ctx, service.DialServer(mode))
}

func (serverMembers) SetLimits(ctx context.Context, mode state.Mode, c server.LimitChange) error {
	_, err := control.SetLimits(ctx, service.DialServer(mode), c)
	return err
}

// limitSavedMsg answers a change of limits.
type limitSavedMsg struct{ err error }

// limitsPage is the part of the page of the members about the limits.
type limitsPage struct {
	everybody server.Limits

	form   *formWindow
	person string // whose limits form changes, empty for everybody
	start  map[kit.FieldID]kit.FormValue
	busy   bool // the limits are being saved
}

const (
	fieldSpeed            kit.FieldID = "speed"
	fieldSpeedValue       kit.FieldID = "speed.value"
	fieldConnections      kit.FieldID = "connections"
	fieldConnectionsValue kit.FieldID = "connections.value"

	limitDefault kit.ChoiceID = "default"
	limitNone    kit.ChoiceID = "none"
	limitOwn     kit.ChoiceID = "own"
)

// anyLimit reports whether a limit holds for somebody, so the list has something to show.
func (m *model) anyLimit() bool {
	return slices.ContainsFunc(m.members.members, func(p server.Member) bool { return p.Limits != server.Limits{} })
}

// limitText writes the limits that hold for a person, or nothing without one.
func (m *model) limitText(l server.Limits) string {
	var parts []string
	if l.Speed != 0 {
		parts = append(parts, server.ShownSpeed(l.Speed))
	}
	if l.Connections != 0 {
		parts = append(parts, m.text.Lookup(textLimitCount, l.Connections))
	}
	return strings.Join(parts, ", ")
}

// limitsAction opens the form for the person of the marked machine or for everybody.
func (m *model) limitsAction(action kit.ActionID) {
	if !m.membersActive() || m.page != pageMembers || m.members.showRights {
		return
	}
	if action == actLimitAll {
		l := m.members.limits.everybody
		m.openLimitForm("", server.OwnLimits{Speed: &l.Speed, Connections: &l.Connections})
		return
	}
	id, _ := m.members.people.Selected()
	for _, p := range m.members.members {
		if slices.ContainsFunc(p.Machines, func(o server.MemberMachine) bool { return o.Code == string(id) }) {
			m.openLimitForm(p.Person, p.Own)
			return
		}
	}
}

// limitFields are the choice and the value of one limit; own is nil where the person follows the default.
func (m *model) limitFields(choice, value kit.FieldID, label, valueLabel, hint, valueHint kit.TextID,
	person, usual string, own *int64, shown func(int64) string) []kit.FormField {
	picked := kit.FormValue{Choice: limitDefault}
	text := ""
	switch {
	case own == nil:
	case *own == 0:
		picked.Choice = limitNone
	default:
		picked.Choice, text = limitOwn, shown(*own)
	}
	choices := []kit.Choice{{ID: limitNone, Label: textLimitNone}, {ID: limitOwn, Label: textLimitOwn}}
	if person != "" {
		choices = append([]kit.Choice{{ID: limitDefault, Text: m.text.Lookup(textLimitDefault, usual)}}, choices...)
	}
	return []kit.FormField{
		{ID: choice, Kind: kit.FieldChoice, Label: label, Hint: hint, Value: picked, Choices: choices},
		{ID: value, Kind: kit.FieldText, Label: valueLabel, Hint: valueHint, Value: kit.FormValue{Text: text}},
	}
}

func (m *model) openLimitForm(person string, own server.OwnLimits) {
	p := &m.members.limits
	id, title := winLimitAll, textLimitAllTitle
	var fields []kit.FormField
	if person != "" {
		id, title = winLimit, textLimitTitle
		fields = []kit.FormField{{ID: fieldPerson, Kind: kit.FieldReadOnly, Label: textMemberPerson, Value: kit.FormValue{Text: person}}}
	}
	usualSpeed, usualConnections := m.text.Lookup(textLimitNone), m.text.Lookup(textLimitNone)
	if n := p.everybody.Speed; n != 0 {
		usualSpeed = server.ShownSpeed(n)
	}
	if n := p.everybody.Connections; n != 0 {
		usualConnections = server.ShownConnections(n)
	}
	fields = append(fields, m.limitFields(fieldSpeed, fieldSpeedValue, textLimitSpeed, textLimitSpeedValue,
		textLimitSpeedHint, textLimitSpeedValueHint, person, usualSpeed, own.Speed, server.ShownSpeed)...)
	fields = append(fields, m.limitFields(fieldConnections, fieldConnectionsValue, textLimitConnections, textLimitConnectionsValue,
		textLimitConnectionsHint, textLimitConnectionsValueHint, person, usualConnections, own.Connections, server.ShownConnections)...)
	form, err := m.newForm(id, kit.FormSpec{Title: title, Fields: fields, Keys: formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textLimitSave, Primary: true}, {Action: actBack, Label: textCancel}}})
	if err != nil {
		m.fail(err)
		return
	}
	p.form, p.person, p.start = form, person, form.Values()
}

// limitChange reads the form. A limit that was not touched stays, so a rounded speed is not written back.
func (m *model) limitChange() (server.LimitChange, []kit.FormProblem) {
	p := &m.members.limits
	values := p.form.Values()
	c := server.LimitChange{Person: p.person}
	var problems []kit.FormProblem
	read := func(choice, value kit.FieldID, bad kit.TextID, least, most int64,
		parse func(string) (*server.LimitSetting, error)) *server.LimitSetting {
		picked, text := values[choice].Choice, strings.TrimSpace(values[value].Text)
		typed := text != strings.TrimSpace(p.start[value].Text)
		cause := bad
		switch {
		case picked == p.start[choice].Choice && !typed:
			return nil
		case picked != limitOwn && typed && text != "":
			cause = textLimitUnused
		case picked == limitDefault:
			return &server.LimitSetting{Default: true}
		case picked == limitNone:
			return &server.LimitSetting{}
		default:
			if s, err := parse(text); err == nil && s != nil && s.Value >= least && s.Value <= most {
				return s
			}
		}
		problems = append(problems, kit.FormProblem{Field: value, Cause: m.text.Lookup(cause)})
		return nil
	}
	c.Speed = read(fieldSpeed, fieldSpeedValue, textLimitBadSpeed, server.MinSpeed, server.MaxSpeed,
		func(s string) (*server.LimitSetting, error) {
			c, err := server.ParseLimitChange("", s, "")
			return c.Speed, err
		})
	c.Connections = read(fieldConnections, fieldConnectionsValue, textLimitBadConnections, 1, server.MaxConnections,
		func(s string) (*server.LimitSetting, error) {
			c, err := server.ParseLimitChange("", "", s)
			return c.Connections, err
		})
	return c, problems
}

func (m *model) answerLimit(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.members.limits
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		c, problems := m.limitChange()
		p.form.SetProblems(problems)
		if len(problems) > 0 {
			return nil
		}
		if c.Speed == nil && c.Connections == nil {
			p.form = nil
			return nil
		}
		mode, _ := m.managedServer()
		p.busy = true
		src := m.members.src
		return func() tea.Msg { return limitSavedMsg{src.SetLimits(context.Background(), mode, c)} }
	}
	return nil
}

func (m *model) limitSaved(err error) {
	p := &m.members.limits
	p.busy, m.members.read = false, false
	switch {
	case err == nil:
		p.form = nil
	case p.form != nil:
		p.form.SetProblems([]kit.FormProblem{problemOf(err)})
	default:
		m.fail(err)
	}
}
