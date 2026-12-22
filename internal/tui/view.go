package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// The icons of the areas. An area without one shows its name alone.
const (
	iconClient   kit.IconName = "client"
	iconServer   kit.IconName = "server"
	iconSettings kit.IconName = "settings"
)

func areaIcons() []kit.Icon {
	return []kit.Icon{
		{Name: iconClient, Symbol: "\u25a2", NerdFont: "\U000f0379"},
		{Name: iconServer, Symbol: "\u25a4", NerdFont: "\U000f048b"},
		{Name: iconSettings, Symbol: "\u2732", NerdFont: "\uf013"},
	}
}

// pageHints are the actions that act on the open page now, the main ones first.
func (m *model) pageHints() []kit.Hint {
	return slices.Concat(m.joinHints(), m.userClientHints(), m.switchHints(), m.leaveHints(), m.atBootHints(), m.setupHints(), m.moveHints(), m.updatesHints(),
		m.sharesHints(), m.membersHints(), m.rightsHints(), m.requestsHints(), m.portsHints(), m.liveHints(), m.settingsHints())
}

// aside reports an action of the other role, which acts on the open page as well but stays out of its footer.
func (m *model) aside(h kit.Hint) bool {
	switch h.Action {
	case actServer, actMove:
		return m.page == pageStatus
	case actJoin:
		return m.page == pageOperation
	}
	return false
}

// input is what the open page does with a key press.
func (m *model) input() kit.InputFocus {
	if m.settingsFocused() {
		return m.settings.form.Input()
	}
	return kit.InputNavigation
}

func (m *model) frameSpec() kit.FrameSpec {
	area, _ := areaOf(m.shown[m.index()])
	footer := append(slices.DeleteFunc(m.pageHints(), m.aside),
		kit.Hint{Action: actMenu, Label: kit.TextKeyMenu, Priority: 1},
		kit.Hint{Action: actCommand, Label: kit.TextKeyCommands, Priority: 2},
		kit.Hint{Action: actActions, Label: kit.TextKeyActions, Kind: kit.HintAlways},
		kit.Hint{Action: actHelp, Label: kit.TextKeyHelp, Kind: kit.HintAlways},
		kit.Hint{Action: actQuit, Label: kit.TextKeyQuit, Kind: kit.HintAlways})
	if !m.settingsFocused() {
		footer = append(footer, kit.Hint{Action: actLeft, Label: textHintStep, Kind: kit.HintNavigation},
			kit.Hint{Action: actRight, Label: textHintStep, Kind: kit.HintNavigation})
	}
	focus := kit.ZoneTabs
	if list, _ := m.rows(); list != nil {
		focus = kit.ZoneRows
	} else if m.settingsFocused() {
		focus = kit.ZoneForm
	} else if m.shown[m.index()].role != "" {
		focus = kit.ZoneSubtabs
	}
	return kit.FrameSpec{
		Width: m.width, Height: m.height, FooterRows: m.prefs.FooterRows,
		Product: m.text.Lookup(textProduct), ProductShort: "qrelay", Status: m.marks(),
		Areas: areasOf(m.shown), ActiveArea: area, ActiveTab: m.page,
		Focus: focus, Input: m.input(), Toast: m.toast, Now: m.clock(), Footer: footer,
	}
}

// refresh draws the screen once and keeps its click targets.
func (m *model) refresh() {
	if m.width < minWidth || m.height < minHeight {
		m.view = m.text.Lookup(textTooSmall)
		m.mouse = kit.NewMouseMap(nil, false, &m.clicks)
		return
	}
	spec := m.frameSpec()
	frame := kit.NewFrame(m.pageKeys(), m.text)
	room := frame.Workspace(spec)
	standing := m.standingLines(room.Width)
	room.Height = max(room.Height-len(standing), 0)
	var inside []kit.Target
	switch {
	case showsUpdates(m.page):
		spec.Workspace, inside = m.listPage(m.updatesText(), room)
	case m.page == pageShares:
		spec.Workspace, inside = m.listPage(m.sharesText(), room)
	case showsMembers(m.page):
		spec.Workspace, inside = m.listPage(m.membersText(), room)
	case m.page == pageRights:
		spec.Workspace, inside = m.listPage(m.rightsText(), room)
	case m.page == pageRequests:
		spec.Workspace, inside = m.listPage(m.requestsPageText(), room)
	case m.page == pagePorts:
		spec.Workspace, inside = m.listPage(m.portsText(), room)
	case m.page == pageConnections:
		spec.Workspace, inside = m.liveView(room)
	case m.page == pageSettings:
		spec.Workspace, inside = m.settingsView(room)
	default:
		p := m.shown[m.index()]
		spec.Workspace = m.wrapped(m.withJoinNote(m.statusText(p)+m.serviceText(p)+m.availableText(p)+m.restartNote()+m.setupText()), room.Width)
	}
	spec.Workspace = below(spec.Workspace, room.Height, standing)
	view, targets := frame.Render(m.styles, spec)
	targets = append(targets, inside...)
	// Each part stands over the one below it, and only the top one takes clicks.
	type open struct {
		part  kit.Modal
		input kit.InputFocus
	}
	var window, below, top open
	window.part, window.input, _ = m.window()
	below.part, below.input, _ = m.belowHelp()
	top.part, top.input, _ = m.modal()
	for _, o := range slices.Compact([]open{window, below, top}) {
		if o.part != nil {
			view, targets = m.drawOver(o.part, o.input, spec, view)
		}
	}
	m.view, _ = m.icons.Place(m.styles, m.styles.Paint(view, m.width, m.height), m.width, m.height)
	m.mouse = kit.NewMouseMap(targets, m.prefs.MouseEnabled, &m.clicks)
}

func (m *model) View() tea.View {
	v := tea.NewView(m.view)
	v.AltScreen = true
	if m.prefs.MouseEnabled {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}
