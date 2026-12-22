package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// userClientSource sets up the client of the signed-in user; tests answer it without changing a machine.
type userClientSource interface {
	Install(ctx context.Context) error
	// Remove returns the command that ends lingering, where it stays on.
	Remove(ctx context.Context) (string, error)
	AtBootSupported() bool
	// StartAtBoot enables lingering, after setting the client up where setUp says so. It returns the command for an
	// administrator where the system refuses.
	StartAtBoot(ctx context.Context, setUp bool) (string, error)
}

// ownClient is the client of the user who runs the interface.
type ownClient struct{}

func (ownClient) Install(ctx context.Context) error {
	_, err := service.InstallForUser(ctx)
	return err
}

func (ownClient) Remove(ctx context.Context) (string, error) {
	if _, err := service.RemoveForUser(ctx); err != nil {
		return "", err
	}
	return service.DisableLingerCommand(ctx), nil
}

// userClient is the state of setting up and removing the client of the signed-in user.
type userClient struct {
	src  userClientSource
	ask  *dialogWindow
	note *dialogWindow // what a person has to copy about lingering
	busy bool
}

type userClientMsg struct {
	done    kit.TextID // the result to tell
	command string     // ends lingering after a removal, or enables it where the system refused
	refused bool
	err     error
}

// ownClientInfo is the client of the signed-in user, if the status page tells about one.
func (m *model) ownClientInfo() (service.RoleInfo, bool) {
	if i := slices.IndexFunc(m.infos, func(i service.RoleInfo) bool {
		return i.Role == state.RoleClient && i.Mode == state.ModeUser
	}); i >= 0 && m.page == pageStatus {
		return m.infos[i], true
	}
	return service.RoleInfo{}, false
}

// offersUserClient tells whether the open page offers to start the client for good, or to end that.
func (m *model) offersUserClient() (start, end bool) {
	i, ok := m.ownClientInfo()
	if !ok || m.own.src == nil || m.own.busy {
		return false, false
	}
	start = i.Start != service.AtSignIn && i.Start != service.AtBoot || i.Service != service.Running || i.Access != service.Manage
	return start, !start
}

func (m *model) userClientHints() []kit.Hint {
	var hints []kit.Hint
	switch start, end := m.offersUserClient(); {
	case start:
		label := textKeyClientStart
		if i, _ := m.ownClientInfo(); i.Lingers {
			label = textKeyClientBoot
		}
		hints = []kit.Hint{{Action: actStart, Label: label}}
	case end:
		hints = []kit.Hint{{Action: actStop, Label: textKeyClientEnd}}
	}
	return hints
}

// startUserClient starts the client for good.
func (m *model) startUserClient() tea.Cmd {
	if start, _ := m.offersUserClient(); !start {
		return nil
	}
	done := textClientStarted
	if i, _ := m.ownClientInfo(); i.Lingers {
		done = textClientStartedAtBoot
	}
	src := m.own.src
	return m.changeUserClient(func(ctx context.Context) userClientMsg {
		return userClientMsg{done: done, err: src.Install(ctx)}
	})
}

// askUserClientEnd asks whether to stop the client and to start it no more.
func (m *model) askUserClientEnd() {
	if _, end := m.offersUserClient(); !end {
		return
	}
	ask, err := m.newDialog(winClientStop, kit.DialogSpec{
		Title: textClientEndTitle, Question: m.text.Lookup(textClientEndAsk), Consequence: m.text.Lookup(textClientEndEffect),
		Answers: []kit.Answer{{Action: actConfirm, Label: textClientEnd}, {Action: actBack, Label: textCancel}},
		Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.own.ask = ask
}

func (m *model) answerUserClient(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actConfirm && answer != actBack {
		return nil
	}
	boot := m.own.ask.window() == winClientBoot
	m.own.ask = nil
	if answer == actBack {
		return nil
	}
	if boot {
		return m.startAtBoot()
	}
	src := m.own.src
	return m.changeUserClient(func(ctx context.Context) userClientMsg {
		command, err := src.Remove(ctx)
		return userClientMsg{done: textClientEnded, command: command, err: err}
	})
}

func (m *model) changeUserClient(change func(context.Context) userClientMsg) tea.Cmd {
	m.own.busy = true
	m.toast = kit.Toast{}
	return func() tea.Msg { return change(context.Background()) }
}

func (m *model) handleUserClient(msg userClientMsg) tea.Cmd {
	m.own.busy = false
	if msg.err != nil {
		m.tell(kit.MessageError, explained(msg.err))
		return m.readStatus()
	}
	switch {
	case msg.refused:
		m.noteLinger(textClientRefusedAsk, textClientRefusedEffect, msg.command)
	case msg.command != "":
		m.tell(kit.MessageResult, m.text.Lookup(msg.done))
		m.noteLingerStays(msg.command)
	default:
		m.tell(kit.MessageResult, m.text.Lookup(msg.done))
	}
	return m.readStatus()
}

// userClientText tells on the status page for whom the client runs and what starts it.
func (m *model) userClientText(i service.RoleInfo) string {
	id := textClientByHand
	switch i.Start {
	case service.AtSignIn:
		id = textClientAtSignIn
	case service.AtBoot:
		id = textClientAtBoot
	case "":
		id = textClientStartUnknown
	}
	text := "\n\n" + m.text.Lookup(textClientForYou, m.text.Lookup(conditionText(i.Service))) + "\n" + m.text.Lookup(id)
	if m.offersAtBoot() {
		text += "\n" + m.text.Lookup(textClientBootOffer)
	}
	return text
}
