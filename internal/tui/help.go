package tui

import (
	"embed"
	"io/fs"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

//go:embed help
var helpFiles embed.FS

func (m *model) openHelp() {
	pages, err := fs.Sub(helpFiles, "help")
	if err != nil {
		m.fail(err)
		return
	}
	h, err := kit.NewHelp(kit.HelpSpec{
		Pages: pages, Lang: uiprefs.Language(m.prefs.Language), CloseOutside: true,
		Keys: kit.HelpKeys{Left: actLeft, Right: actRight, Up: actUp, Down: actDown, PageUp: actPageUp,
			PageDown: actPageDown, First: actFirst, Last: actLast, Back: actBack, Help: actHelp,
			Outline: actOutline, Enter: actEnter, Search: actSearch},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	h.OpenScreen(m.screen()...)
	m.help = h
}

// memberRights is the state of the page of the members that shows the rights between them.
const memberRights = string(pageMembers) + "/rights"

// screen are the IDs of what is open below the help, the most specific first.
func (m *model) screen() []string {
	var ids []string
	if part, _, _ := m.belowHelp(); part != nil {
		if w, ok := part.(window); ok {
			ids = append(ids, w.window().String())
		}
	}
	if m.showsMemberRights() {
		ids = append(ids, memberRights)
	}
	if m.page == pageConnections && m.live.history.show {
		ids = append(ids, historyScreen)
	}
	return append(ids, string(m.page))
}

// screenIDs are the IDs of everything the interface can show.
func screenIDs() []string {
	ids := append(pageIDs(pages), memberRights, historyScreen)
	for id := range windowCount {
		ids = append(ids, id.String())
	}
	return ids
}

// helpDone closes the help on the action that ends it. Its last line leads to the action overview of what lies below.
func (m *model) helpDone(action kit.ActionID, ok bool) tea.Cmd {
	if ok && (action == actBack || action == actHelp) {
		m.help = nil
	}
	if action == actActions {
		m.help = nil
		m.openActions()
	}
	return nil
}

// firstOpen returns the first part that one of the pages has open.
func (m *model) firstOpen(pages ...func(*model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd)) (part kit.Modal, input kit.InputFocus, answer func(kit.ActionID, bool) tea.Cmd) {
	for _, page := range pages {
		if part, input, answer = page(m); part != nil {
			break
		}
	}
	return part, input, answer
}

// drawOver draws the help or a question over the dimmed screen where it fits, else in the workspace with its keys in
// the footer.
func (m *model) drawOver(part kit.Modal, input kit.InputFocus, spec kit.FrameSpec, screen string) (string, []kit.Target) {
	if view, targets, ok := part.Overlay(m.styles, screen, m.width, m.height, kit.Rect{Width: m.width, Height: m.height}); ok {
		return view, targets
	}
	spec.Footer, spec.Input, spec.Toast = part.Hints(), input, kit.Toast{}
	frame := kit.NewFrame(m.answerKeys(), m.text)
	room := frame.Workspace(spec)
	text, inside := part.View(m.styles, room.Width, room.Height)
	spec.Workspace = text
	view, targets := frame.Render(m.styles, spec)
	// The tabs stay visible but lead nowhere while the part is open; the footer keys stand below the workspace.
	var footer []kit.Target
	for _, t := range targets {
		if t.Rect.Y >= room.Y+room.Height {
			footer = append(footer, t)
		}
	}
	return view, append(footer, kit.OffsetTargets(inside, room.X, room.Y)...)
}
