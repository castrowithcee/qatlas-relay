package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// deed is an action that is easier to call by its name than by its key. It acts where its key acts.
type deed struct {
	name    string
	action  kit.ActionID
	explain kit.TextID
	idle    kit.TextID // why it does not act on one of its pages; empty for an action that always acts
}

var deeds = []deed{
	{"join relay", actJoin, textExplainJoin, textIdleJoin},
	{"leave relay", actLeave, textExplainLeave, textIdleLeave},
	{"check machine", actCheck, textExplainCheck, textIdleCheck},
	{"check service", actTest, textExplainService, textIdleService},
	{"start client", actStart, textExplainStart, textIdleStart},
	{"stop client", actStop, textExplainStop, textIdleStop},
	{"start client at boot", actBoot, textExplainBoot, textIdleBoot},
	{"switch mode", actSwitch, textExplainSwitch, textIdleSwitch},
	{"set up server", actServer, textExplainServer, textIdleServer},
	{"move server", actMove, textExplainMove, textIdleServer},
	{"switch operator", actOperator, textExplainOperator, textIdleOperator},
	{"limit member", actLimit, textExplainLimit, textIdleLimit},
	{"limit all members", actLimitAll, textExplainLimitAll, textIdleLimitAll},
	{"switch updates", actAuto, textExplainAuto, textIdleAuto},
	{"update", actUpdate, kit.TextExplainUpdate, ""},
	{"help", actHelp, kit.TextExplainHelp, ""},
	{"quit", actQuit, kit.TextExplainQuit, ""},
}

// commands are a go for every area and page and a do for every deed.
func (m *model) commands() []kit.Command {
	var list []kit.Command
	for i, p := range pages {
		area, title := areaOf(p)
		available := m.opens(p)
		hidden := !slices.Contains(m.shown, p)
		if p.role != "" && (i == 0 || pages[i-1].role != p.role) {
			list = append(list, kit.Command{Name: string(area), Kind: kit.CommandGo, Description: textGoPage, DescriptionArgs: []any{m.text.Lookup(title)},
				Area: area, Hidden: hidden, Available: available})
		}
		tab := p.id
		if p.role == "" {
			tab = ""
		}
		list = append(list, kit.Command{Name: strings.ReplaceAll(string(p.id), "-", " "), Kind: kit.CommandGo, Description: textGoPage,
			DescriptionArgs: []any{m.pageName(p)}, Area: area, Tab: tab, Hidden: hidden, Available: available})
	}
	for _, d := range deeds {
		list = append(list, kit.Command{Name: d.name, Kind: kit.CommandDo, Description: d.explain, Action: d.action, Available: m.acts(d)})
	}
	return list
}

// opens reports whether the page p shows, and otherwise what it takes.
func (m *model) opens(p page) func(kit.Context) (bool, string) {
	return func(kit.Context) (bool, string) {
		switch {
		case slices.Contains(m.shown, p):
			return true, ""
		case p.role == state.RoleClient:
			return false, m.text.Lookup(textGoNoClient)
		case p.role == state.RoleServer:
			return false, m.text.Lookup(textGoNoServer)
		}
		return false, m.text.Lookup(textGoNoStart)
	}
}

// acts reports whether the key of d acts on the open page, and otherwise why not.
func (m *model) acts(d deed) func(kit.Context) (bool, string) {
	on := actionPages()[d.action]
	return func(kit.Context) (bool, string) {
		if len(on) == 0 || slices.ContainsFunc(m.pageHints(), func(h kit.Hint) bool { return h.Action == d.action }) {
			return true, ""
		}
		if slices.Contains(on, string(m.page)) {
			return false, m.text.Lookup(d.idle)
		}
		var names []string
		for _, p := range m.shown {
			if slices.Contains(on, string(p.id)) {
				names = append(names, m.pageName(p))
			}
		}
		if len(names) == 0 {
			return false, m.text.Lookup(textDoNoRole)
		}
		return false, m.text.Lookup(textDoElsewhere, strings.Join(names, ", "))
	}
}

// commandLine is the command line as a kit.Modal. It keeps the command that was chosen.
type commandLine struct {
	*kit.CommandLine
	windowID
	chosen kit.Command
}

func (c *commandLine) Update(msg tea.KeyPressMsg) (kit.ActionID, bool) {
	chosen, done := c.CommandLine.Update(msg)
	c.chosen = chosen
	return actBack, done
}

func (c *commandLine) Click(r kit.MouseResult) (kit.ActionID, bool) {
	chosen, done := c.CommandLine.Click(r)
	c.chosen = chosen
	return actBack, done
}

func (m *model) openCommands() {
	line, err := kit.NewCommandLine(kit.CommandLineSpec{Commands: m.commands(), CloseOutside: true,
		Keys: kit.CommandLineKeys{Up: actUp, Down: actDown, Next: actNext, Prev: actPrev, Enter: actEnter, Back: actBack}}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	area, _ := areaOf(m.shown[m.index()])
	line.SetContext(kit.Context{Area: area, Tab: m.page, Focus: m.input()})
	m.over.line = &commandLine{CommandLine: line, windowID: winCommands}
}

func (m *model) answerCommand(_ kit.ActionID, done bool) tea.Cmd {
	if !done {
		return nil
	}
	chosen := m.over.line.chosen
	m.over.line = nil
	if chosen.Action != "" {
		return m.runChosen(chosen.Action)
	}
	m.openPlace(chosen.Area, chosen.Tab)
	return nil
}
