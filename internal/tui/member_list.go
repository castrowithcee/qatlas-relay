package tui

import (
	"slices"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// rebuildPeople builds the list of the machines of the members. It has a column of limits only where one holds.
func (m *model) rebuildPeople() error {
	p := &m.members
	var people []kit.ListItem
	limited := m.anyLimit()
	for _, person := range p.members {
		name := person.Person
		if person.Operator {
			name = m.text.Lookup(textOperatorMark, name)
		}
		for _, machine := range person.Machines {
			condition := textMemberOffline
			switch {
			case machine.Waiting:
				condition = textMemberWaiting
			case machine.Online:
				condition = textMemberOnline
			}
			cells := []string{name, machine.Name, m.text.Lookup(condition)}
			if limited {
				cells = append(cells, m.limitText(person.Limits))
			}
			people = append(people, kit.ListItem{ID: kit.ItemID(machine.Code), Cells: append(cells, machine.Code)})
		}
	}
	columns := []kit.TextID{textMemberPerson, textMemberMachine, textMemberState, textMemberCode}
	if limited {
		columns = slices.Insert(columns, 3, textLimitColumn)
	}
	list, err := m.newList(p.people, textMembersNone, people, columns...)
	if err == nil {
		p.people = list
	}
	return err
}

// personAction runs an action on the members that only their page has.
func (m *model) personAction(action kit.ActionID) {
	if action == actOperator {
		m.askOperator()
		return
	}
	m.limitsAction(action)
}
