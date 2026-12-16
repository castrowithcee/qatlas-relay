package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const fieldUsers kit.FieldID = "users"

// usersMsg answers the change of the local users of a right.
type usersMsg struct {
	users []client.LocalUser
	err   error
}

// usersPart is what the page of the rights shows about the local users of the marked right.
type usersPart struct {
	form *kit.Form
	join *kit.Dialog // the commands that users need before they can connect
	busy bool
}

func (clientRights) SetUsers(ctx context.Context, mode state.Mode, r client.Right, users []string) ([]client.LocalUser, error) {
	return control.SetLocalUsers(ctx, service.DialClient(mode), r, users)
}

// servesUsers reports whether the client serves users who do not manage it.
func (m *model) servesUsers() bool {
	mode, ok := m.managedClient()
	return ok && mode == state.ModeSystem
}

func (m *model) openUsers(r client.Right) {
	var names []string
	for _, u := range r.LocalUsers {
		names = append(names, u.Name)
	}
	form, err := kit.NewForm(kit.FormSpec{Title: textUsersTitle, Keys: formKeys(),
		Fields: []kit.FormField{{ID: fieldUsers, Kind: kit.FieldText, Label: textUsers, Hint: textUsersHint,
			Value: kit.FormValue{Text: strings.Join(names, ", ")}}},
		Buttons: []kit.FormButton{{Action: actSave, Label: textUsersSave, Primary: true}, {Action: actBack, Label: textCancel}},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.rights.users.form, m.rights.marked = form, r
}

func (m *model) answerUsers(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.rights.users
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		names := strings.FieldsFunc(p.form.Values()[fieldUsers].Text, func(r rune) bool { return r == ',' })
		for i := range names {
			names[i] = strings.TrimSpace(names[i])
		}
		names = slices.DeleteFunc(names, func(s string) bool { return s == "" })
		mode, _ := m.managedClient()
		p.busy = true
		src, right := m.rights.src, m.rights.marked
		return func() tea.Msg {
			users, err := src.SetUsers(context.Background(), mode, right, names)
			return usersMsg{users, err}
		}
	}
	return nil
}

// usersSet closes the form and shows what the users still need.
func (m *model) usersSet(msg usersMsg) {
	p := &m.rights.users
	p.busy, m.rights.read = false, false
	if msg.err != nil {
		if p.form == nil {
			m.fail(msg.err)
			return
		}
		p.form.SetProblems([]kit.FormProblem{problemOf(msg.err)})
		return
	}
	p.form = nil
	var commands []kit.DialogLine
	for _, u := range msg.users {
		if u.Join != "" {
			commands = append(commands, kit.DialogLine{Prefix: "  ", Text: u.Join})
		}
	}
	if len(commands) == 0 {
		m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textUsersSet, len(msg.users), m.rights.marked.Service)}
		return
	}
	dialog, err := kit.NewDialog(kit.DialogSpec{Title: textUsersTitle, Notice: true, Question: m.text.Lookup(textUsersJoin),
		Consequence: m.text.Lookup(textUsersJoinEffect), Details: commands,
		Answers: []kit.Answer{{Action: actBack, Label: textClose}}, Keys: dialogKeys()}, m.answerKeys(), m.text)
	if err != nil {
		m.fail(err)
		return
	}
	p.join = dialog
}

func (m *model) answerUsersJoin(answer kit.ActionID, ok bool) tea.Cmd {
	if ok && answer == actBack {
		m.rights.users.join = nil
	}
	return nil
}
