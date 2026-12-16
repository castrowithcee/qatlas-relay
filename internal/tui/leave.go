package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func (thisClient) Leave(ctx context.Context, mode state.Mode, person bool) (service.Left, error) {
	return service.Leave(ctx, mode, person)
}

func (serverMembers) Remove(ctx context.Context, mode state.Mode, r server.Removal) error {
	_, err := control.Remove(ctx, service.DialServer(mode), r)
	return err
}

// leaving is the state of the question whether to leave the relay.
type leaving struct {
	ask  *kit.Dialog
	mode state.Mode
	busy bool
}

type leftMsg struct {
	left service.Left
	err  error
}

// offersLeave is the client on the status page that can leave its relay, with its connection.
func (m *model) offersLeave() (state.Mode, *client.Status) {
	mode, ok := m.managedClient()
	if !ok || m.page != pageStatus || m.join.src == nil || m.leave.busy {
		return "", nil
	}
	s := m.connectionOf(mode)
	if s == nil || s.Phase != client.Connected && s.Phase != client.Removed {
		return "", nil
	}
	return mode, s
}

func (m *model) leaveHints() []kit.Hint {
	if _, s := m.offersLeave(); s == nil {
		return nil
	}
	return []kit.Hint{{Action: actLeave, Label: textKeyLeave}}
}

func (m *model) askLeave() {
	mode, s := m.offersLeave()
	if s == nil {
		return
	}
	answers := []kit.Answer{{Action: actConfirm, Label: textLeaveThis}}
	if s.Phase == client.Connected && !s.Unconfirmed && len(s.Machines) > 1 {
		answers = append(answers, kit.Answer{Action: actDelete, Label: textLeaveAll})
	}
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textLeaveTitle, Question: m.text.Lookup(textLeaveAsk), Consequence: m.text.Lookup(textLeaveEffect),
		Answers: append(answers, kit.Answer{Action: actBack, Label: textCancel}),
		Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.answerKeys(), m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.leave.ask, m.leave.mode = ask, mode
}

func (m *model) answerLeave(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || !slices.Contains([]kit.ActionID{actConfirm, actDelete, actBack}, answer) {
		return nil
	}
	m.leave.ask = nil
	if answer == actBack {
		return nil
	}
	m.leave.busy = true
	src, mode := m.join.src, m.leave.mode
	return func() tea.Msg {
		left, err := src.Leave(context.Background(), mode, answer == actDelete)
		return leftMsg{left, err}
	}
}

func (m *model) handleLeft(msg leftMsg) tea.Cmd {
	m.leave.busy = false
	switch {
	case msg.err != nil:
		m.message = &kit.Message{Kind: kit.MessageError, Text: explained(msg.err)}
	case msg.left.Problem != nil:
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textLeftProblem, msg.left.Problem.Error())}
	case msg.left.Stays:
		m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textLeftStays)}
	default:
		m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textLeft)}
	}
	return m.readStatus()
}

// askMemberRemoval asks whether to remove the marked machine or its person from the relay.
func (m *model) askMemberRemoval() {
	code, _ := m.members.people.Selected()
	for _, person := range m.members.members {
		i := slices.IndexFunc(person.Machines, func(o server.MemberMachine) bool { return o.Code == string(code) })
		if i < 0 {
			continue
		}
		machine := person.Machines[i]
		removing := func(r server.Removal) func(inviter, state.Mode) error {
			return func(src inviter, mode state.Mode) error { return src.Remove(context.Background(), mode, r) }
		}
		m.members.confirmed = map[kit.ActionID]func(inviter, state.Mode) error{
			actConfirm: removing(server.Removal{Person: person.Code, Machine: machine.Code}),
			actDelete:  removing(server.Removal{Person: person.Code}),
		}
		ask, err := kit.NewDialog(kit.DialogSpec{
			Title: textRemoveTitle, Question: m.text.Lookup(textRemoveAsk, machine.Name, person.Person),
			Consequence: m.text.Lookup(textRemoveEffect),
			Answers: []kit.Answer{{Action: actConfirm, Label: textRemoveMachine}, {Action: actDelete, Label: textRemovePerson},
				{Action: actBack, Label: textCancel}},
			Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
		}, m.answerKeys(), m.text)
		if err != nil {
			m.fail(err)
			return
		}
		m.members.ask = ask
		return
	}
}
