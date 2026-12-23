package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

func (ownClient) AtBootSupported() bool { return service.AtBootSupported() }

func (ownClient) StartAtBoot(ctx context.Context, setUp bool) (string, error) {
	if setUp {
		if _, err := service.InstallForUser(ctx); err != nil {
			return "", err
		}
	}
	return service.StartAtBoot(ctx)
}

// offersAtBoot tells whether the open page offers to start the own client at boot. Where the user lingers already,
// starting it does that.
func (m *model) offersAtBoot() bool {
	i, ok := m.ownClientInfo()
	return ok && m.own.src != nil && !m.own.busy && m.own.src.AtBootSupported() && !i.Lingers && i.Start != service.AtBoot
}

// atBootHints follow the other hints, so that a narrow footer drops this one first.
func (m *model) atBootHints() []kit.Hint {
	if !m.offersAtBoot() {
		return nil
	}
	return []kit.Hint{{Action: actBoot, Label: textKeyClientBoot}}
}

// askUserClient opens the question of one of the actions on the own client.
func (m *model) askUserClient(action kit.ActionID) {
	if action == actBoot {
		m.askAtBoot()
		return
	}
	m.askUserClientEnd()
}

// askAtBoot asks whether to enable lingering, which applies to all services of the user.
func (m *model) askAtBoot() {
	if !m.offersAtBoot() {
		return
	}
	ask, err := m.newDialog(winClientBoot, kit.DialogSpec{
		Title: textClientBootTitle, Question: m.text.Lookup(textClientBootAsk), Consequence: m.text.Lookup(textClientBootEffect),
		Answers: []kit.Answer{{Action: actConfirm, Label: textClientBoot}, {Action: actBack, Label: textCancel}},
		Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.own.ask = ask
}

func (m *model) startAtBoot() tea.Cmd {
	setUp, _ := m.offersUserClient()
	src := m.own.src
	return m.changeUserClient(func(ctx context.Context) userClientMsg {
		command, err := src.StartAtBoot(ctx, setUp)
		return userClientMsg{done: textClientStartedAtBoot, command: command, refused: command != "", err: err}
	})
}

// noteLingerStays tells that the removed client left lingering on.
func (m *model) noteLingerStays(command string) {
	m.noteLinger(textClientLingerAsk, textClientLingerEffect, command)
}

// noteLinger shows a command to copy, which a message that goes away by itself cannot.
func (m *model) noteLinger(question, consequence kit.TextID, command string) {
	note, err := m.newDialog(winClientLinger, kit.DialogSpec{Title: textClientLingerTitle, Notice: true,
		Question: m.text.Lookup(question), Consequence: m.text.Lookup(consequence),
		Details: []kit.DialogLine{{Prefix: "  ", Text: command}},
		Answers: []kit.Answer{{Action: actBack, Label: textClose}}, Keys: dialogKeys()})
	if err != nil {
		m.fail(err)
		return
	}
	m.own.note = note
}

func (m *model) answerLingerNote(answer kit.ActionID, ok bool) tea.Cmd {
	if ok && answer == actBack {
		m.own.note = nil
	}
	return nil
}
