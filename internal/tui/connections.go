package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pageConnections kit.TabID = "server-connections"

// since is short, so the columns of a connection fit beside each other: the time today, the day before that.
func since(t, now time.Time) string {
	t = t.Local()
	if t.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	return t.Format("01-02")
}

// The prefixes of the entries tell which of the two lists a click meant.
const (
	liveMachine    = "m:"
	liveConnection = "c:"
)

// watcher reads what runs through the running server of a mode; tests answer it without a server.
type watcher interface {
	Live(ctx context.Context, mode state.Mode) (server.Live, error)
}

type serverLive struct{}

func (serverLive) Live(ctx context.Context, mode state.Mode) (server.Live, error) {
	return control.Live(ctx, service.DialServer(mode))
}

type liveMsg struct {
	live server.Live
	err  error
}

// livePage is the state behind the page of the connections.
type livePage struct {
	src         watcher
	read        bool // asked for since the page opened or the last look at the roles
	loading     bool // one question at a time, so an older answer never overwrites a newer one
	known       bool // live or err hold an answer
	live        server.Live
	err         error
	machines    *kit.List
	connections *kit.List
	second      bool // the keys act on the connections
	history     historyPage
}

// loadLive asks when the page opens and with every look at the roles.
func (m *model) loadLive() tea.Cmd {
	p := &m.live
	if p.history.show {
		return m.loadHistory()
	}
	mode, ok := m.managedServer()
	if m.page != pageConnections || p.read || p.loading || p.history.loading || p.src == nil || !ok {
		return nil
	}
	p.read, p.loading = true, true
	src := p.src
	return func() tea.Msg {
		live, err := src.Live(context.Background(), mode)
		return liveMsg{live, err}
	}
}

func (m *model) handleLive(answer tea.Msg) {
	msg, ok := answer.(liveMsg)
	if !ok {
		m.handleHistory(answer)
		return
	}
	p := &m.live
	p.loading, p.known, p.live, p.err = false, true, msg.live, msg.err
	if err := m.rebuildLive(); err != nil {
		m.fail(err)
	}
}

// rebuildLive builds both lists again for the language in force and keeps the marked entries.
func (m *model) rebuildLive() error {
	p := &m.live
	var machines, connections []kit.ListItem
	now := time.Now()
	for _, c := range p.live.Machines {
		machines = append(machines, kit.ListItem{ID: kit.ItemID(liveMachine + c.MachineCode),
			Cells: []string{c.Person, c.Machine, since(c.Since, now)}})
	}
	amount := func(bytes, rate int64) string {
		return server.ShownBytes(bytes) + ", " + server.ShownBytes(rate) + "/s"
	}
	for _, c := range p.live.Connections {
		id := fmt.Sprintf("%s%s:%s:%s:%d", liveConnection, c.From.MachineCode, c.To.MachineCode, c.Service, c.Since.UnixNano())
		connections = append(connections, kit.ListItem{ID: kit.ItemID(id), Cells: []string{c.From.Person + "/" + c.From.Machine,
			c.To.Person + "/" + c.To.Machine, c.Service, amount(c.SentBytes, c.SentRate), amount(c.ReceivedBytes, c.ReceivedRate),
			since(c.Since, now)}})
	}
	var errMachines, errConnections error
	p.machines, errMachines = m.newList(p.machines, textLiveNoMachine, machines, textMemberPerson, textMemberMachine, textLiveSince)
	p.connections, errConnections = m.newList(p.connections, textLiveNoConnection, connections,
		textLiveFrom, textLiveTo, textRightService, textLiveSent, textLiveReceived, textLiveSince)
	return errors.Join(errMachines, errConnections, m.rebuildHistory())
}

// liveActive reports whether the page shows its lists.
func (m *model) liveActive() bool {
	_, ok := m.managedServer()
	if m.live.history.show {
		return m.page == pageConnections && ok && m.historyListed()
	}
	return m.page == pageConnections && ok && m.live.known && m.live.err == nil
}

// liveList is the list the keys and the wheel act on.
func (m *model) liveList() *kit.List {
	if m.live.history.show {
		return m.live.history.list
	}
	if m.live.second {
		return m.live.connections
	}
	return m.live.machines
}

func (m *model) switchLive() { m.live.second = !m.live.second }

// focusLive turns to the list that holds id.
func (m *model) focusLive(id kit.ItemID) *kit.List {
	m.live.second = strings.HasPrefix(string(id), liveConnection)
	return m.liveList()
}

func (m *model) liveHints() []kit.Hint {
	_, ok := m.managedServer()
	switch {
	case m.page != pageConnections || !ok:
		return nil
	case m.live.history.show:
		return m.historyHints()
	}
	hints := []kit.Hint{{Action: actHistory, Label: textHistoryShow}}
	if m.live.known {
		hints = append(hints, kit.Hint{Action: actReload, Label: kit.TextKeyReload})
	}
	return hints
}

// liveView is the sentence of the page and below it the two lists, each with its label.
func (m *model) liveView(room kit.Rect) (string, []kit.Target) {
	p := &m.live
	if p.history.show {
		return m.historyView(room)
	}
	text := m.text.Lookup(textServerConnections)
	if _, ok := m.managedServer(); !ok {
		text += "\n\n" + m.noServerText(textLiveNoServer)
	} else if p.known && p.err != nil {
		text += "\n\n" + m.text.Lookup(textLiveFailed, p.err.Error())
	}
	text += m.historyLine()
	text = m.wrapped(text, room.Width)
	top := strings.Count(text, "\n") + 1
	// Two labels, each with a blank line above it.
	free := room.Height - top - 4
	if !m.liveActive() || free < 6 {
		return text, nil
	}
	// The machines take what they need, up to half of the room or what the connections leave.
	// A list takes two lines for its head.
	first := max(3, min(len(p.live.Machines)+2, max(free/2, free-len(p.live.Connections)-2)))
	var targets []kit.Target
	add := func(label kit.TextID, list *kit.List, focused bool, height int) {
		list.SetFocused(focused)
		text += "\n\n  " + m.text.Lookup(label) + "\n"
		top += 2
		rows, inside := list.View(m.styles, room.Width-3, height) // its last column is for the scroll bar
		text += "  " + strings.ReplaceAll(rows, "\n", "\n  ")
		targets = append(targets, kit.OffsetTargets(inside, room.X+2, room.Y+top)...)
		top += strings.Count(rows, "\n") + 1
	}
	add(textLiveMachines, p.machines, !p.second, first)
	add(textLiveConnections, p.connections, p.second, free-first)
	return text, targets
}
