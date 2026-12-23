package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pageGroups kit.TabID = "server-groups"

// grouper manages the groups of the running server of a mode and who its operator is.
type grouper interface {
	Groups(ctx context.Context, mode state.Mode) ([]server.Group, error)
	AddGroup(ctx context.Context, mode state.Mode, g server.Group) error
	ChangeGroup(ctx context.Context, mode state.Mode, c server.GroupChange) error
	RemoveGroup(ctx context.Context, mode state.Mode, name string) error
	// SetOperator takes the name of a member, or an empty one for none.
	SetOperator(ctx context.Context, mode state.Mode, person string) error
}

func (serverMembers) Groups(ctx context.Context, mode state.Mode) ([]server.Group, error) {
	return control.Groups(ctx, service.DialServer(mode))
}

func (serverMembers) AddGroup(ctx context.Context, mode state.Mode, g server.Group) error {
	_, err := control.AddGroup(ctx, service.DialServer(mode), g)
	return err
}

func (serverMembers) ChangeGroup(ctx context.Context, mode state.Mode, c server.GroupChange) error {
	_, err := control.ChangeGroup(ctx, service.DialServer(mode), c)
	return err
}

func (serverMembers) RemoveGroup(ctx context.Context, mode state.Mode, name string) error {
	return control.RemoveGroup(ctx, service.DialServer(mode), name)
}

func (serverMembers) SetOperator(ctx context.Context, mode state.Mode, person string) error {
	return control.SetOperator(ctx, service.DialServer(mode), person)
}

// groupSavedMsg answers a group that was made or changed.
type groupSavedMsg struct{ err error }

// groupsPage is the part of the pages of the server about the groups.
type groupsPage struct {
	groups []server.Group
	list   *kit.List

	form *formWindow
	old  server.Group // what form changes; without a name form makes a new group
	busy bool         // the group is being saved
}

func (m *model) rebuildGroups() error {
	var items []kit.ListItem
	for _, g := range m.members.group.groups {
		sight := textGroupHidden
		if g.Visible {
			sight = textGroupVisible
		}
		people := strings.Join(g.People, ", ")
		if people == "" {
			people = m.text.Lookup(textGroupNobody)
		}
		items = append(items, kit.ListItem{ID: kit.ItemID(g.Name), Cells: []string{g.Name, m.text.Lookup(sight), people}})
	}
	list, err := m.newList(m.members.group.list, textGroupsNone, items, textGroupName, textGroupSight, textGroupPeople)
	if err == nil {
		m.members.group.list = list
	}
	return err
}

// markedGroup is the group that is marked in the list.
func (m *model) markedGroup() (server.Group, bool) {
	id, _ := m.members.group.list.Selected()
	groups := m.members.group.groups
	if i := slices.IndexFunc(groups, func(g server.Group) bool { return g.Name == string(id) }); i >= 0 {
		return groups[i], true
	}
	return server.Group{}, false
}

// groupsAction runs an action of the page of the groups.
func (m *model) groupsAction(action kit.ActionID) {
	marked, ok := m.markedGroup()
	switch {
	case action == actNew:
		m.openGroupForm(server.Group{})
	case action == actEnter && ok:
		m.openGroupForm(marked)
	case action == actDelete && ok:
		m.askServer(winGroupRemove, kit.DialogSpec{Title: textGroupRemoveTitle, Question: m.text.Lookup(textGroupRemoveAsk, marked.Name),
			Consequence: m.text.Lookup(textGroupRemoveEffect)}, textGroupRemove,
			func(src inviter, mode state.Mode) error {
				return src.RemoveGroup(context.Background(), mode, marked.Name)
			})
	}
}

const (
	fieldGroup  kit.FieldID = "group"
	fieldSight  kit.FieldID = "sight"
	fieldPeople kit.FieldID = "people"

	sightOff kit.ChoiceID = "off"
	sightOn  kit.ChoiceID = "on"
)

// openGroupForm asks for a new group, or changes old.
func (m *model) openGroupForm(old server.Group) {
	title, sight := textGroupNew, sightOff
	if old.Name != "" {
		title = textGroupChange
	}
	if old.Visible {
		sight = sightOn
	}
	fields := []kit.FormField{
		{ID: fieldGroup, Kind: kit.FieldText, Label: textGroupName, Hint: textGroupNameHint, Value: kit.FormValue{Text: old.Name}},
		{ID: fieldSight, Kind: kit.FieldChoice, Label: textGroupSight, Hint: textGroupSightHint, Value: kit.FormValue{Choice: sight},
			Choices: []kit.Choice{{ID: sightOff, Label: textGroupHidden}, {ID: sightOn, Label: textGroupVisible}}},
	}
	people := kit.FormField{ID: fieldPeople, Kind: kit.FieldMultiple, Label: textGroupPeople, Hint: textGroupPeopleHint}
	for _, p := range m.members.members {
		people.Choices = append(people.Choices, kit.Choice{ID: kit.ChoiceID(p.Person), Text: p.Person})
		if slices.Contains(old.People, p.Person) {
			people.Value.Selected = append(people.Value.Selected, kit.ChoiceID(p.Person))
		}
	}
	if len(people.Choices) > 0 {
		fields = append(fields, people)
	}
	form, err := m.newForm(winGroup, kit.FormSpec{Title: title, Creates: old.Name == "", Fields: fields, Keys: formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textGroupSave, Primary: true}, {Action: actBack, Label: textCancel}}})
	if err != nil {
		m.fail(err)
		return
	}
	m.members.group.form, m.members.group.old = form, old
}

func (m *model) answerGroup(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.members.group
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		values := p.form.Values()
		g := server.Group{Name: strings.TrimSpace(values[fieldGroup].Text), Visible: values[fieldSight].Choice == sightOn}
		for _, person := range values[fieldPeople].Selected {
			g.People = append(g.People, string(person))
		}
		if cause := m.groupProblem(g.Name); cause != "" {
			p.form.SetProblems([]kit.FormProblem{{Field: fieldGroup, Cause: m.text.Lookup(cause)}})
			return nil
		}
		mode, _ := m.managedServer()
		p.busy = true
		src, old := m.members.src, p.old
		return func() tea.Msg {
			if old.Name == "" {
				return groupSavedMsg{src.AddGroup(context.Background(), mode, g)}
			}
			return groupSavedMsg{src.ChangeGroup(context.Background(), mode, changeOf(old, g))}
		}
	}
	return nil
}

// groupProblem is why the server would refuse the name, or empty; it speaks the language of the person.
func (m *model) groupProblem(name string) kit.TextID {
	p := &m.members.group
	switch {
	case !protocol.ValidName(name):
		return textGroupBadName
	case name != p.old.Name && slices.ContainsFunc(p.groups, func(g server.Group) bool { return g.Name == name }):
		return textGroupTaken
	}
	return ""
}

// changeOf is what turns old into g. It leaves alone what somebody else changed in the meantime.
func changeOf(old, g server.Group) server.GroupChange {
	c := server.GroupChange{Group: old.Name, Name: g.Name}
	if g.Visible != old.Visible {
		c.Visible = &g.Visible
	}
	for _, person := range g.People {
		if !slices.Contains(old.People, person) {
			c.Add = append(c.Add, person)
		}
	}
	for _, person := range old.People {
		if !slices.Contains(g.People, person) {
			c.Remove = append(c.Remove, person)
		}
	}
	return c
}

func (m *model) groupSaved(err error) {
	p := &m.members.group
	p.busy, m.members.read = false, false
	switch {
	case err == nil:
		p.form = nil
	case p.form != nil:
		p.form.SetProblems([]kit.FormProblem{problemOf(err)})
	default:
		m.fail(err)
	}
}

// askOperator asks whether the person of the marked machine runs the relay, or does not any more.
func (m *model) askOperator() {
	if !m.membersActive() || m.page != pageMembers || m.members.showRights {
		return
	}
	id, _ := m.members.people.Selected()
	for _, p := range m.members.members {
		if !slices.ContainsFunc(p.Machines, func(o server.MemberMachine) bool { return o.Code == string(id) }) {
			continue
		}
		question, effect, answer, person := textOperatorAsk, textOperatorEffect, textOperatorSet, p.Person
		if p.Operator {
			question, effect, answer, person = textOperatorEndAsk, textOperatorEndEffect, textOperatorEnd, ""
		}
		m.askServer(winOperator, kit.DialogSpec{Title: textOperatorTitle, Question: m.text.Lookup(question, p.Person), Consequence: m.text.Lookup(effect)}, answer,
			func(src inviter, mode state.Mode) error { return src.SetOperator(context.Background(), mode, person) })
		return
	}
}

// askServer opens a question whose answer yes, worded by label, does something at the server.
func (m *model) askServer(id windowID, spec kit.DialogSpec, label kit.TextID, do func(src inviter, mode state.Mode) error) {
	spec.Answers = []kit.Answer{{Action: actEnter, Label: label}, {Action: actBack, Label: textCancel}}
	spec.Default, spec.CloseOutside, spec.Keys = actEnter, actBack, dialogKeys()
	ask, err := m.newDialog(id, spec)
	if err != nil {
		m.fail(err)
		return
	}
	m.members.ask = ask
	m.members.confirmed = map[kit.ActionID]func(inviter, state.Mode) error{actEnter: do}
}
