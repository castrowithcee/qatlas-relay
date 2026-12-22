package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

const (
	chooseNone kit.ChoiceID = "none"
	chooseNew  kit.ChoiceID = "new"
	chooseOld               = "share "
)

// openAnswerForm asks which service r gets. No shared one is chosen beforehand: the text of the request only fills in
// the name of a new share.
func (m *model) openAnswerForm(r client.AccessRequest) {
	choices := []kit.Choice{{ID: chooseNone, Label: textRequestChoose}}
	for _, s := range m.requests.data.services {
		choices = append(choices, kit.Choice{ID: kit.ChoiceID(chooseOld + s.Name), Text: s.Name})
	}
	choices = append(choices, kit.Choice{ID: chooseNew, Label: textRequestNewShare})
	name := r.Service
	if _, err := (shares.Share{Name: name, Target: "1"}).Check(); err != nil {
		name = ""
	}
	form, err := m.newForm(winRequestConfirm, kit.FormSpec{
		Title: textRequestAnswerTitle,
		Fields: []kit.FormField{
			{ID: fieldService, Kind: kit.FieldChoice, Label: textRightService, Hint: textRequestShareHint, Choices: choices,
				Value: kit.FormValue{Choice: chooseNone}},
			{ID: fieldName, Kind: kit.FieldText, Label: textShareName, Hint: textRequestNameHint, Value: kit.FormValue{Text: name}},
			{ID: fieldTarget, Kind: kit.FieldText, Label: textShareTarget, Hint: textShareTargetHint},
		},
		Keys:    formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textRequestContinue, Primary: true}, {Action: actBack, Label: textCancel}},
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.requests.answer, m.requests.marked = form, r
}

func (m *model) answerChoice(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.requests
	switch {
	case p.busy:
	case action == actBack:
		p.answer = nil
	case action == actSave:
		share, problem := m.chosenShare(p.answer.Values())
		if problem != nil {
			p.answer.SetProblems([]kit.FormProblem{*problem})
			return nil
		}
		m.askGrant(share)
	}
	return nil
}

// chosenShare is the share that the form describes: a shared one by its name alone, a new one with its target.
func (m *model) chosenShare(values map[kit.FieldID]kit.FormValue) (shares.Share, *kit.FormProblem) {
	target := strings.TrimSpace(values[fieldTarget].Text)
	switch choice := values[fieldService].Choice; {
	case choice == chooseNone:
		return shares.Share{}, &kit.FormProblem{Field: fieldService, Cause: m.text.Lookup(textRequestNoChoice)}
	case choice != chooseNew && target != "":
		return shares.Share{}, &kit.FormProblem{Field: fieldTarget, Cause: m.text.Lookup(textRequestTargetTwice)}
	case choice != chooseNew:
		return shares.Share{Name: strings.TrimPrefix(string(choice), chooseOld)}, nil
	}
	s := shares.Share{Name: strings.TrimSpace(values[fieldName].Text), Target: target}
	if _, err := s.Check(); err != nil {
		problem := m.shareProblem(err)
		return s, &problem
	}
	if slices.ContainsFunc(m.requests.data.services, func(o shares.Share) bool { return o.Name == s.Name }) {
		return s, &kit.FormProblem{Field: fieldName, Cause: m.text.Lookup(textShareTaken), NextStep: m.text.Lookup(textRequestTakenNext)}
	}
	return s, nil
}

// thisMachine names this machine as its client knows it.
func (m *model) thisMachine() (client.Machine, bool) {
	mode, _ := m.managedClient()
	for _, i := range m.infos {
		if i.Mode != mode || i.Access != service.Manage || i.Connection == nil {
			continue
		}
		if at := slices.IndexFunc(i.Connection.Machines, func(o client.Machine) bool { return o.This }); at >= 0 {
			return i.Connection.Machines[at], true
		}
	}
	return client.Machine{}, false
}

// grantLines are all that the person has to see before the right is given.
func (m *model) grantLines(r client.AccessRequest, s shares.Share) []kit.DialogLine {
	lines := []kit.DialogLine{{Text: m.text.Lookup(textRequestAskedByName, partyName(r.Asker))}}
	if r.Asker.Code != r.For.Code {
		lines = m.partyLines(textRequestAskedBy, r.Asker)
	}
	lines = append(lines, m.partyLines(textRequestRightFor, r.For)...)
	opens := m.text.Lookup(textRequestOpensNew, s.Name, s.Target)
	if i := slices.IndexFunc(m.requests.data.services, func(o shares.Share) bool { return o.Name == s.Name }); i >= 0 && s.Target == "" {
		opens = m.text.Lookup(textRequestOpens, s.Name, m.requests.data.services[i].Target)
	}
	lines = append(lines, kit.DialogLine{Text: opens})
	if o, ok := m.thisMachine(); ok {
		lines = append(lines, kit.DialogLine{Text: m.text.Lookup(textRequestMachine, foreign(o.Name, 24))},
			kit.DialogLine{Prefix: "  ", Text: o.Code, Style: kit.StyleHint})
	} else {
		lines = append(lines, kit.DialogLine{Text: m.text.Lookup(textRequestThisMachine)})
	}
	return append(lines, m.requestLines(r)...)
}

// askGrant shows what the request opens. The way back is the default, because this opens access.
func (m *model) askGrant(s shares.Share) {
	p := &m.requests
	ask, err := m.newDialog(winRequestGrant, kit.DialogSpec{
		Title: textRequestAnswerTitle, Question: m.text.Lookup(textRequestGrantAsk, partyName(p.marked.For), s.Name),
		Consequence: m.text.Lookup(textRequestGrantEffect), Details: m.grantLines(p.marked, s),
		Answers: []kit.Answer{{Action: actConfirm, Label: textRightGive}, {Action: actBack, Label: textCancel}},
		Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	p.grant, p.share = ask, s
}

func (m *model) answerGrant(answer kit.ActionID, ok bool) tea.Cmd {
	p := &m.requests
	if !ok || answer != actConfirm && answer != actBack {
		return nil
	}
	p.grant = nil
	if answer == actBack {
		return nil
	}
	return m.confirmRequest()
}

// confirmRequest gives the right to the code that the dialog showed.
func (m *model) confirmRequest() tea.Cmd {
	p := &m.requests
	mode, _ := m.managedClient()
	src, share := p.src, p.share
	r := client.ConfirmRequest{ID: p.marked.ID, Service: share.Name, For: p.marked.For.Code}
	p.busy = true
	return func() tea.Msg {
		if share.Target == "" {
			return answeredMsg{src.Confirm(context.Background(), mode, r)}
		}
		return answeredMsg{src.ConfirmSharing(context.Background(), mode, r, share)}
	}
}

func (m *model) answered(err error) {
	p := &m.requests
	p.busy, p.read = false, false
	refused, _ := errors.AsType[*core.Error](err)
	switch {
	case refused != nil && refused.Reason == string(shares.Powerful):
		m.askPowerfulGrant()
	case err == nil:
		p.answer = nil
		m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textRequestGiven)}
	case p.answer != nil:
		problem := m.shareProblem(err)
		if refused != nil && requestErrors[refused.Message] != "" {
			problem = m.requestProblem(err)
		}
		p.answer.SetProblems([]kit.FormProblem{problem})
	default:
		m.fail(err)
	}
}

// askPowerfulGrant asks on its own before a socket is shared that gives practically root, as the page of the shared
// services does.
func (m *model) askPowerfulGrant() {
	ask, err := m.newDialog(winRequestPowerful, kit.DialogSpec{
		Title:       textSharePowerfulTitle,
		Question:    m.text.Lookup(textSharePowerfulAsk, m.requests.share.Target),
		Consequence: m.text.Lookup(textSharePowerfulEffect),
		Answers:     []kit.Answer{{Action: actConfirm, Label: textSharePowerful}, {Action: actBack, Label: textCancel}},
		Default:     actBack, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.requests.powerful = ask
}

func (m *model) answerPowerful(answer kit.ActionID, ok bool) tea.Cmd {
	p := &m.requests
	if !ok || answer != actConfirm && answer != actBack {
		return nil
	}
	p.powerful = nil
	if answer == actBack {
		return nil
	}
	p.share.Confirmed = true
	return m.confirmRequest()
}
