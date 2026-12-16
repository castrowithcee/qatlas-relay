package tui

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	fieldService kit.FieldID = "service"
	fieldTo      kit.FieldID = "to"
	fieldScope   kit.FieldID = "scope"

	toText   kit.ChoiceID = "text"
	scopeAll kit.ChoiceID = "all"
	scopeOne kit.ChoiceID = "one"
)

// groupGivenMsg answers the rights for the persons of a group.
type groupGivenMsg struct {
	given int
	err   error
}

// recipients are whom the open form offers, as they were when it opened.
type recipients struct {
	people map[kit.ChoiceID]client.Person
	groups map[kit.ChoiceID]client.Group
}

func (clientRights) GiveAll(ctx context.Context, mode state.Mode, name string, people []client.Party) (int, error) {
	given, err := control.GiveRights(ctx, service.DialClient(mode), name, people)
	return len(given), err
}

// offer returns the field to choose whom a right is for, or false while this machine sees nobody.
func (m *model) offer() (kit.FormField, bool) {
	p := &m.rights
	p.offered = recipients{map[kit.ChoiceID]client.Person{}, map[kit.ChoiceID]client.Group{}}
	choices := []kit.Choice{{ID: toText, Label: textRightToText}}
	for i, g := range p.rights.Groups {
		if len(g.People) == 0 {
			continue
		}
		id := kit.ChoiceID("group " + strconv.Itoa(i))
		p.offered.groups[id] = g
		choices = append(choices, kit.Choice{ID: id, Text: m.text.Lookup(textRightToGroup, g.Name, len(g.People))})
	}
	for _, o := range p.rights.People {
		id := kit.ChoiceID(o.Code)
		p.offered.people[id] = o
		name := nameOf(o.Party)
		if o.Operator {
			name = m.text.Lookup(textOperatorMark, name)
		}
		choices = append(choices, kit.Choice{ID: id, Text: name})
	}
	return kit.FormField{ID: fieldTo, Kind: kit.FieldChoice, Label: textRightTo, Hint: textRightToHint, Choices: choices,
		Value: kit.FormValue{Choice: toText}}, len(choices) > 1
}

// openGiveForm asks who may reach which service.
func (m *model) openGiveForm() {
	p := &m.rights
	if len(p.services) == 0 {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textRightNoShare)}
		return
	}
	var services []kit.Choice
	for _, s := range p.services {
		services = append(services, kit.Choice{ID: kit.ChoiceID(s.Name), Text: s.Name})
	}
	fields := []kit.FormField{{ID: fieldService, Kind: kit.FieldChoice, Label: textRightService, Hint: textRightServiceHint, Choices: services,
		Value: kit.FormValue{Choice: services[0].ID}}}
	if to, ok := m.offer(); ok {
		fields = append(fields, to)
	}
	fields = append(fields,
		kit.FormField{ID: fieldPerson, Kind: kit.FieldText, Label: textMemberPerson, Hint: textRightPersonHint},
		kit.FormField{ID: fieldScope, Kind: kit.FieldChoice, Label: textRightScope, Hint: textRightScopeHint, Value: kit.FormValue{Choice: scopeAll},
			Choices: []kit.Choice{{ID: scopeAll, Label: textRightAllMachines}, {ID: scopeOne, Label: textRightOneMachine}}},
		kit.FormField{ID: fieldMachine, Kind: kit.FieldText, Label: textMemberMachine, Hint: textRightMachineHint})
	form, err := kit.NewForm(kit.FormSpec{
		Title: textRightGiveTitle, Fields: fields, Keys: formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textRightGive, Primary: true}, {Action: actBack, Label: textCancel}},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	p.form = form
}

func (m *model) answerGive(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.rights
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		return m.give(p.form.Values())
	}
	return nil
}

// give gives the right that the form describes, or asks first when it is for a group.
func (m *model) give(values map[kit.FieldID]kit.FormValue) tea.Cmd {
	p := &m.rights
	r := client.GiveRequest{Service: string(values[fieldService].Choice), Person: strings.TrimSpace(values[fieldPerson].Text)}
	if r.Only = values[fieldScope].Choice == scopeOne; r.Only {
		r.Machine = strings.TrimSpace(values[fieldMachine].Text)
	}
	to := values[fieldTo].Choice
	group, isGroup := p.offered.groups[to]
	person, isPerson := p.offered.people[to]
	var problem *kit.FormProblem
	switch {
	case (isGroup || isPerson) && r.Person != "":
		problem = &kit.FormProblem{Field: fieldPerson, Cause: m.text.Lookup(textRightTwice)}
	case isGroup && r.Only:
		problem = &kit.FormProblem{Field: fieldScope, Cause: m.text.Lookup(textRightGroupScope)}
	case isGroup:
		m.askGroup(r.Service, group)
		return nil
	default:
		if isPerson {
			r.Person = person.Code
		}
		// The client checks again; checking here names the field and speaks the language of the person.
		problem = m.recipientProblem(r)
	}
	if problem != nil {
		p.form.SetProblems([]kit.FormProblem{*problem})
		return nil
	}
	mode, _ := m.managedClient()
	p.busy = true
	src := p.src
	return func() tea.Msg {
		right, err := src.Give(context.Background(), mode, r)
		return givenMsg{right, err}
	}
}

func (m *model) recipientProblem(r client.GiveRequest) *kit.FormProblem {
	isContact := protocol.IsContact(r.Person)
	_, err := protocol.ParseContact(r.Person)
	switch {
	case r.Person == "":
		return &kit.FormProblem{Field: fieldPerson, Cause: m.text.Lookup(textRightNobody)}
	case isContact && err != nil:
		return &kit.FormProblem{Field: fieldPerson, Cause: m.text.Lookup(textRightDamaged)}
	case r.Only && !isContact && r.Machine == "":
		return &kit.FormProblem{Field: fieldMachine, Cause: m.text.Lookup(textRightNoMachine)}
	}
	return nil
}

// askGroup shows the persons of a group before each of them gets a right.
func (m *model) askGroup(service string, g client.Group) {
	var details []kit.DialogLine
	for _, o := range g.People {
		line := kit.DialogLine{Prefix: "  ", Text: nameOf(o) + ", " + m.text.Lookup(rightState(client.Right{Person: o}))}
		if o.Suspicious {
			line.Style = kit.StyleWarn
		}
		details = append(details, line, kit.DialogLine{Prefix: "    ", Text: o.Code, Style: kit.StyleHint})
	}
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textRightGiveTitle, Question: m.text.Lookup(textRightGroupAsk, len(g.People), service),
		Consequence: m.text.Lookup(textRightGroupEffect, g.Name), Details: details,
		Answers: []kit.Answer{{Action: actEnter, Label: textRightGive}, {Action: actBack, Label: textCancel}},
		Default: actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.answerKeys(), m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.rights.groupAsk, m.rights.service, m.rights.group = ask, service, g
}

func (m *model) answerGiveGroup(answer kit.ActionID, ok bool) tea.Cmd {
	p := &m.rights
	if !ok || p.busy || answer != actEnter && answer != actBack {
		return nil
	}
	p.groupAsk = nil
	if answer == actBack {
		return nil
	}
	mode, _ := m.managedClient()
	p.busy = true
	src, service, people := p.src, p.service, p.group.People
	return func() tea.Msg {
		given, err := src.GiveAll(context.Background(), mode, service, people)
		return groupGivenMsg{given, err}
	}
}

func (m *model) groupGiven(msg groupGivenMsg) {
	p := &m.rights
	p.busy, p.read = false, false
	if msg.given == 0 && msg.err != nil && p.form != nil {
		p.form.SetProblems([]kit.FormProblem{m.giveProblem(msg.err)})
		return
	}
	p.form = nil
	if msg.err != nil {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textRightGroupPart, msg.given, len(p.group.People), msg.err.Error())}
		return
	}
	m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textRightGroupGiven, msg.given, p.service)}
}
