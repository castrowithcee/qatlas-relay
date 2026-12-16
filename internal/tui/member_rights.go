package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// showsMemberRights reports whether the page of the members shows the rights between them instead.
func (m *model) showsMemberRights() bool { return m.page == pageMembers && m.members.showRights }

func (serverMembers) Rights(ctx context.Context, mode state.Mode) ([]server.Right, error) {
	return control.RelayRights(ctx, service.DialServer(mode))
}

func (serverMembers) EndRight(ctx context.Context, mode state.Mode, id string) error {
	return control.RevokeRight(ctx, service.DialServer(mode), id)
}

func (m *model) rebuildMemberRights() error {
	var items []kit.ListItem
	for _, r := range m.members.rights {
		machine := r.Machine
		if machine == "" {
			machine = m.text.Lookup(textRightAllMachines)
		}
		items = append(items, kit.ListItem{ID: kit.ItemID(r.ID), Cells: []string{r.Person, machine, r.Service, r.Owner, r.OwnerMachine}})
	}
	list, err := m.newList(m.members.given, textMemberRightsNone, items, textMemberPerson, textMemberMachine, textRightService, textRightOwner, textRightOwnerMachine)
	if err == nil {
		m.members.given = list
	}
	return err
}

// askEndRight asks whether to end the marked right.
func (m *model) askEndRight() {
	id, _ := m.members.given.Selected()
	i := slices.IndexFunc(m.members.rights, func(r server.Right) bool { return r.ID == string(id) })
	if i < 0 {
		return
	}
	r := m.members.rights[i]
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textRightRevokeTitle, Question: m.text.Lookup(textMemberRightAsk, r.Person, r.Service, r.Owner),
		Consequence: m.text.Lookup(textMemberRightEffect, r.Owner),
		Answers:     []kit.Answer{{Action: actEnter, Label: textRightRevoke}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.answerKeys(), m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.members.ask = ask
	m.members.confirmed = map[kit.ActionID]func(inviter, state.Mode) error{
		actEnter: func(src inviter, mode state.Mode) error { return src.EndRight(context.Background(), mode, r.ID) }}
}

// answerQuestion does what the open question of the pages of the server is about, or nothing.
func (m *model) answerQuestion(answer kit.ActionID, ok bool) tea.Cmd {
	do := m.members.confirmed[answer]
	if !ok || do == nil && answer != actBack {
		return nil
	}
	m.members.ask = nil
	if answer == actBack {
		return nil
	}
	mode, _ := m.managedServer()
	src := m.members.src
	return func() tea.Msg { return withdrawnMsg{do(src, mode)} }
}
