package tui

import (
	"embed"
	"io/fs"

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
	h.OpenScreen(string(m.page))
	m.help = h
}

// helpDone closes the help on the action that ends it.
func (m *model) helpDone(action kit.ActionID, ok bool) {
	if ok && (action == actBack || action == actHelp) {
		m.help = nil
	}
}

// drawHelp draws the help over the dimmed screen where it fits, else in the workspace with its keys in the footer.
func (m *model) drawHelp(spec kit.FrameSpec, screen string) (string, []kit.Target) {
	if view, targets, ok := m.help.Overlay(m.styles, screen, m.width, m.height, kit.Rect{Width: m.width, Height: m.height}); ok {
		return view, targets
	}
	spec.Footer, spec.Input, spec.Message = m.help.Hints(), m.help.Input(), nil
	room := m.frame.Workspace(spec)
	text, inside := m.help.View(m.styles, room.Width, room.Height)
	spec.Workspace = text
	view, targets := m.frame.Render(m.styles, spec)
	// The tabs stay visible but lead nowhere while the help is open; the footer keys stand below the workspace.
	var footer []kit.Target
	for _, t := range targets {
		if t.Rect.Y >= room.Y+room.Height {
			footer = append(footer, t)
		}
	}
	return view, append(footer, kit.OffsetTargets(inside, room.X, room.Y)...)
}
