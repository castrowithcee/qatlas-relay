package tui

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// modeSwitch is the state of the switch between a client of the signed-in user and a service of the system.
type modeSwitch struct {
	// run switches and answers with a switchedMsg; nil offers no switch.
	run  func(state.Mode) tea.Cmd
	ask  *dialogWindow
	mode state.Mode // the one the question is about
	busy bool
}

type switchedMsg struct {
	done service.Moved
	err  error
}

// switching is one switch while the interface leaves the terminal to it, because sudo asks for the password there.
type switching struct {
	mode state.Mode
	done service.Moved
}

func (s *switching) Run() (err error) {
	s.done, err = service.Switch(context.Background(), s.mode, true)
	return err
}

func (*switching) SetStdin(io.Reader)  {}
func (*switching) SetStdout(io.Writer) {}
func (*switching) SetStderr(io.Writer) {}

func switchClient(mode state.Mode) tea.Cmd {
	s := &switching{mode: mode}
	return tea.Exec(s, func(err error) tea.Msg { return switchedMsg{s.done, err} })
}

// offersSwitch is the mode that the client on the status page can change to.
func (m *model) offersSwitch() (state.Mode, bool) {
	if m.page != pageStatus || m.mode.run == nil || m.mode.busy {
		return "", false
	}
	own, system := false, false
	for _, i := range m.infos {
		switch {
		case i.Role != state.RoleClient:
		case i.Mode == state.ModeUser:
			own = i.Start == service.AtSignIn || i.Start == service.AtBoot || i.Service == service.Running
		default:
			system = i.Service != service.NotInstalled
		}
	}
	switch {
	case own && !system:
		return state.ModeSystem, true
	case system && !own:
		return state.ModeUser, true
	}
	return "", false
}

func (m *model) switchHints() []kit.Hint {
	mode, ok := m.offersSwitch()
	if !ok {
		return nil
	}
	label := textKeyToSystem
	if mode == state.ModeUser {
		label = textKeyToUser
	}
	return []kit.Hint{{Action: actSwitch, Label: label}}
}

func (m *model) askSwitch() {
	mode, ok := m.offersSwitch()
	if !ok {
		return
	}
	title, question, effect := textToSystemTitle, textToSystemAsk, textToSystemEffect
	if mode == state.ModeUser {
		title, question, effect = textToUserTitle, textToUserAsk, textToUserEffect
	}
	ask, err := m.newDialog(winMode, kit.DialogSpec{
		Title: title, Question: m.text.Lookup(question), Consequence: m.text.Lookup(effect),
		Answers: []kit.Answer{{Action: actConfirm, Label: textSwitch}, {Action: actBack, Label: textCancel}},
		Default: actBack, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.mode.ask, m.mode.mode = ask, mode
}

func (m *model) answerSwitch(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actConfirm && answer != actBack {
		return nil
	}
	m.mode.ask = nil
	if answer == actBack {
		return nil
	}
	m.mode.busy = true
	return m.mode.run(m.mode.mode)
}

func (m *model) handleSwitch(msg switchedMsg) tea.Cmd {
	m.mode.busy = false
	if msg.err != nil {
		m.tell(kit.MessageError, explained(msg.err))
		return m.readStatus()
	}
	text := m.text.Lookup(textSwitchedToSystem)
	if msg.done.Mode == state.ModeUser {
		text = m.text.Lookup(textSwitchedToUser)
		if msg.done.AtBoot {
			text = m.text.Lookup(textClientStartedAtBoot)
		}
		if msg.done.Another {
			text += " " + m.text.Lookup(textSwitchedProgram, msg.done.Program)
		}
	}
	kind := kit.MessageResult
	if msg.done.Left != nil {
		kind = kit.MessageWarning
		text += " " + m.text.Lookup(textSwitchedLeft, msg.done.Left.Error())
	}
	m.tell(kind, text)
	if msg.done.DisableLinger != "" {
		m.noteLingerStays(msg.done.DisableLinger)
	}
	return m.readStatus()
}
