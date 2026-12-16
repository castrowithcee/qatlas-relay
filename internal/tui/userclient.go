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
	Remove(ctx context.Context) error
}

// ownClient is the client of the user who runs the interface.
type ownClient struct{}

func (ownClient) Install(ctx context.Context) error {
	_, err := service.InstallForUser(ctx)
	return err
}

func (ownClient) Remove(ctx context.Context) error {
	_, err := service.RemoveForUser(ctx)
	return err
}

// userClient is the state of setting up and removing the client of the signed-in user.
type userClient struct {
	src  userClientSource
	ask  *kit.Dialog
	busy bool
}

type userClientMsg struct {
	removed bool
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
	start = i.Start != service.AtSignIn || i.Service != service.Running || i.Access != service.Manage
	return start, !start
}

func (m *model) userClientHints() []kit.Hint {
	start, end := m.offersUserClient()
	switch {
	case start:
		return []kit.Hint{{Action: actStart, Label: textKeyClientStart}}
	case end:
		return []kit.Hint{{Action: actStop, Label: textKeyClientEnd}}
	}
	return nil
}

// startUserClient starts the client for good.
func (m *model) startUserClient() tea.Cmd {
	if start, _ := m.offersUserClient(); !start {
		return nil
	}
	return m.changeUserClient(false)
}

// askUserClientEnd asks whether to stop the client and to start it no more.
func (m *model) askUserClientEnd() {
	if _, end := m.offersUserClient(); !end {
		return
	}
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textClientEndTitle, Question: m.text.Lookup(textClientEndAsk), Consequence: m.text.Lookup(textClientEndEffect),
		Answers: []kit.Answer{{Action: actConfirm, Label: textClientEnd}, {Action: actBack, Label: textCancel}},
		Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.answerKeys(), m.text)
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
	m.own.ask = nil
	if answer == actBack {
		return nil
	}
	return m.changeUserClient(true)
}

func (m *model) changeUserClient(remove bool) tea.Cmd {
	m.own.busy = true
	m.message = nil
	change := m.own.src.Install
	if remove {
		change = m.own.src.Remove
	}
	return func() tea.Msg { return userClientMsg{remove, change(context.Background())} }
}

func (m *model) handleUserClient(msg userClientMsg) tea.Cmd {
	m.own.busy = false
	if msg.err != nil {
		m.message = &kit.Message{Kind: kit.MessageError, Text: explained(msg.err)}
		return m.readStatus()
	}
	id := textClientStarted
	if msg.removed {
		id = textClientEnded
	}
	m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(id)}
	return m.readStatus()
}

// userClientText tells on the status page for whom the client runs and what starts it.
func (m *model) userClientText(i service.RoleInfo) string {
	id := textClientByHand
	switch i.Start {
	case service.AtSignIn:
		id = textClientAtSignIn
	case "":
		id = textClientStartUnknown
	}
	return "\n\n" + m.text.Lookup(textClientForYou, m.text.Lookup(conditionText(i.Service))) + "\n" + m.text.Lookup(id)
}
