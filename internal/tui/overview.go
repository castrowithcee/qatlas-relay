package tui

import (
	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// overlays are what leads on from every page: the action overview, the command line and the menu. One is open at a time.
type overlays struct {
	actions *actionList
	line    *commandLine
	menu    *menu
}

// modal returns the open one.
func (o *overlays) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case o.actions != nil:
		return o.actions, o.actions.Input(), m.answerActions
	case o.line != nil:
		return o.line, kit.InputText, m.answerCommand
	case o.menu != nil:
		return o.menu, kit.InputNavigation, m.answerMenu
	}
	return nil, kit.InputNavigation, nil
}

// actionList is the action overview with what runs a chosen action.
type actionList struct {
	*kit.ActionOverview
	windowID
	act func(kit.ActionID) tea.Cmd
}

// openActions lists what acts now in the open window, or else on the open page and everywhere.
func (m *model) openActions() {
	if m.over.actions != nil {
		return
	}
	m.over = overlays{}
	if w, _, _ := m.window(); w != nil {
		m.listActions(windowActions(w), []kit.ActionID{actHelp}, m.answerKeys(), func(a kit.ActionID) tea.Cmd { return m.actIn(w, a) })
		return
	}
	var rows []kit.ActionOverviewRow
	listed := map[kit.ActionID]bool{}
	for _, h := range m.pageHints() {
		if !listed[h.Action] {
			rows = append(rows, kit.ActionOverviewRow{Action: h.Action, Name: h.Label})
		}
		listed[h.Action] = true
	}
	var everywhere []kit.ActionID
	for _, id := range []kit.ActionID{actLeft, actRight, actMenu, actCommand, actUpdate, actHelp, actQuit} {
		if !listed[id] {
			everywhere = append(everywhere, id)
		}
	}
	m.listActions(rows, everywhere, m.pageKeys(), m.runChosen)
}

func (m *model) listActions(rows []kit.ActionOverviewRow, everywhere []kit.ActionID, keys *kit.Keymap, act func(kit.ActionID) tea.Cmd) {
	overview, err := kit.NewActionOverview(kit.ActionOverviewSpec{Screen: rows, Everywhere: everywhere, CloseOutside: true,
		Keys: kit.ActionOverviewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
			Enter: actEnter, Search: actSearch, Back: actBack, Overview: actActions}}, keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.over.actions = &actionList{overview, winActions, act}
}

func (m *model) answerActions(action kit.ActionID, ok bool) tea.Cmd {
	if !ok || action == "" {
		return nil
	}
	act := m.over.actions.act
	m.over.actions = nil
	if action == actBack || action == actActions {
		return nil
	}
	return act(action)
}

// runChosen runs an action that was chosen from a list, unless a question came up behind the list.
func (m *model) runChosen(action kit.ActionID) tea.Cmd {
	if part, _, _ := m.modal(); part != nil {
		return nil
	}
	return m.run(action)
}

// menu is the overview of all pages as a kit.Modal. It keeps the place that was chosen.
type menu struct {
	*kit.PathNav
	windowID
	chosen kit.PathChoice
}

func (o *menu) Update(msg tea.KeyPressMsg) (kit.ActionID, bool) {
	choice, _ := o.PathNav.Update(msg)
	return o.closed(choice)
}

func (o *menu) Click(r kit.MouseResult) (kit.ActionID, bool) {
	choice, _ := o.PathNav.Click(r)
	return o.closed(choice)
}

// closed reports actBack once the menu is closed, with or without a choice.
func (o *menu) closed(choice kit.PathChoice) (kit.ActionID, bool) {
	o.chosen = choice
	return actBack, !o.Open()
}

func (m *model) openMenu() {
	nav, err := kit.NewPathNav(kit.PathNavKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
		Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, CloseOutside: true}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	if nav.OpenOverview(m.frameSpec()) {
		m.over.menu = &menu{PathNav: nav, windowID: winMenu}
	}
}

func (m *model) answerMenu(_ kit.ActionID, closed bool) tea.Cmd {
	if closed {
		choice := m.over.menu.chosen
		m.over.menu = nil
		m.openPlace(choice.Area, choice.Tab)
	}
	return nil
}

// openPlace opens a page, or an area on its first page. Nothing happens without either.
func (m *model) openPlace(area kit.AreaID, tab kit.TabID) {
	if tab != "" {
		m.open(tab)
		return
	}
	for _, a := range areasOf(m.shown) {
		if a.ID == area {
			m.open(firstPage(a))
		}
	}
}
