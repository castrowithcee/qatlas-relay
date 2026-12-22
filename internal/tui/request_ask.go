package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
)

const (
	fieldFor    kit.FieldID = "for"
	fieldReason kit.FieldID = "reason"

	forSelf kit.ChoiceID = "self"
)

// openAskForm asks whom to ask for what, offering only the people that this machine sees.
func (m *model) openAskForm() {
	var people []kit.Choice
	for _, o := range m.requests.data.people {
		name := partyName(o.Party)
		if o.Operator {
			name = m.text.Lookup(textOperatorMark, name)
		}
		if o.Suspicious {
			name += " (" + m.text.Lookup(textRightSuspicious) + ")"
		}
		people = append(people, kit.Choice{ID: kit.ChoiceID(o.Code), Text: name})
	}
	if len(people) == 0 {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textRequestNobody)}
		return
	}
	form, err := m.newForm(winRequestAsk, kit.FormSpec{
		Title: textRequestAskTitle,
		Fields: []kit.FormField{
			{ID: fieldPerson, Kind: kit.FieldChoice, Label: textMemberPerson, Hint: textRequestPersonHint, Choices: people,
				Value: kit.FormValue{Choice: people[0].ID}},
			{ID: fieldFor, Kind: kit.FieldChoice, Label: textRequestFor, Hint: textRequestForHint, Value: kit.FormValue{Choice: forSelf},
				Choices: append([]kit.Choice{{ID: forSelf, Label: textRequestForMe}}, people...)},
			{ID: fieldService, Kind: kit.FieldText, Label: textRightService, Hint: textRequestServiceHint},
			{ID: fieldReason, Kind: kit.FieldText, Label: textRequestReasonField, Hint: textRequestReasonHint},
		},
		Keys:    formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textRequestAsk, Primary: true}, {Action: actBack, Label: textCancel}},
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.requests.ask = form
}

func (m *model) answerAsk(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.requests
	switch {
	case p.busy:
	case action == actBack:
		p.ask = nil
	case action == actSave:
		values := p.ask.Values()
		r := client.AskRequest{Person: string(values[fieldPerson].Choice), Service: strings.TrimSpace(values[fieldService].Text),
			Reason: strings.TrimSpace(values[fieldReason].Text)}
		if to := values[fieldFor].Choice; to != forSelf {
			r.For = string(to)
		}
		if r.Service == "" {
			p.ask.SetProblems([]kit.FormProblem{{Field: fieldService, Cause: m.text.Lookup(textRequestNoService)}})
			return nil
		}
		mode, _ := m.managedClient()
		p.busy = true
		src := p.src
		return func() tea.Msg { return askedMsg{src.Ask(context.Background(), mode, r)} }
	}
	return nil
}
