package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// historyScreen is the state of the page of the connections that shows the past ones.
const historyScreen = string(pageConnections) + "/history"

// historian reads and changes the history of the running server of a mode; tests answer it without a server.
type historian interface {
	Read(ctx context.Context, mode state.Mode, f server.HistoryFilter) (server.HistoryPage, error)
	Set(ctx context.Context, mode state.Mode, c server.HistoryChange) (server.HistoryState, error)
	Delete(ctx context.Context, mode state.Mode) (int64, error)
}

type serverHistory struct{}

func (serverHistory) Read(ctx context.Context, mode state.Mode, f server.HistoryFilter) (server.HistoryPage, error) {
	return control.History(ctx, service.DialServer(mode), f)
}

func (serverHistory) Set(ctx context.Context, mode state.Mode, c server.HistoryChange) (server.HistoryState, error) {
	return control.SetHistory(ctx, service.DialServer(mode), c)
}

func (serverHistory) Delete(ctx context.Context, mode state.Mode) (int64, error) {
	return control.DeleteHistory(ctx, service.DialServer(mode))
}

type (
	historyMsg struct {
		page server.HistoryPage
		err  error
		gen  int
	}
	historyChangedMsg struct {
		state server.HistoryState
		err   error
	}
	historyDeletedMsg struct {
		n   int64
		err error
	}
)

// historyPage is the state behind the view of the past connections.
type historyPage struct {
	src     historian
	show    bool // the view is open instead of what runs now
	read    bool
	loading bool // one question at a time
	// gen counts what makes an answer on its way out of date: another filter, a change or leaving the view.
	gen    int
	known  bool // page or err hold an answer
	page   server.HistoryPage
	err    error
	list   *kit.List
	person string
	since  time.Time
	until  time.Time

	ask  *dialogWindow
	form *formWindow
	days int  // what the question about a shorter time asks for
	busy bool // a change is on its way
}

// drop forgets the answer, so the view asks again and an older answer on its way is not taken.
func (p *historyPage) drop() { p.read, p.gen = false, p.gen+1 }

// close leaves the view and forgets the filter.
func (p *historyPage) close() {
	p.drop()
	p.show, p.known, p.page, p.err = false, false, server.HistoryPage{}, nil
	p.person, p.since, p.until = "", time.Time{}, time.Time{}
}

func (p *historyPage) filter() server.HistoryFilter {
	f := server.HistoryFilter{Person: p.person}
	if !p.since.IsZero() {
		f.Since, _ = server.ParseHistoryTime(p.since.Format(time.DateOnly), false)
	}
	if !p.until.IsZero() {
		f.Until, _ = server.ParseHistoryTime(p.until.Format(time.DateOnly), true)
	}
	return f
}

func (m *model) loadHistory() tea.Cmd {
	p := &m.live.history
	mode, ok := m.managedServer()
	if m.page != pageConnections || !p.show || p.read || p.loading || p.busy || m.live.loading || p.src == nil || !ok {
		return nil
	}
	p.read, p.loading = true, true
	src, f, gen := p.src, p.filter(), p.gen
	return func() tea.Msg {
		page, err := src.Read(context.Background(), mode, f)
		return historyMsg{page, err, gen}
	}
}

func (m *model) handleHistory(msg tea.Msg) {
	p := &m.live.history
	switch msg := msg.(type) {
	case historyMsg:
		p.loading = false
		if msg.gen != p.gen {
			return
		}
		p.known, p.page, p.err = true, msg.page, msg.err
		if msg.err == nil {
			m.takeHistoryState(msg.page.State)
		}
	case historyChangedMsg:
		p.busy = false
		p.drop()
		switch {
		case msg.err == nil:
			p.form = nil
			p.page.State = msg.state
			m.takeHistoryState(msg.state)
		case p.form != nil:
			p.form.SetProblems([]kit.FormProblem{problemOf(msg.err)})
		default:
			m.fail(msg.err)
		}
	case historyDeletedMsg:
		p.busy = false
		p.drop()
		if msg.err != nil {
			m.fail(msg.err)
		} else {
			m.tell(kit.MessageResult, m.text.Lookup(textHistoryDeleted, msg.n))
		}
	}
	if err := m.rebuildHistory(); err != nil {
		m.fail(err)
	}
}

// takeHistoryState keeps the line about the history on the page current until the next look at the roles.
func (m *model) takeHistoryState(s server.HistoryState) {
	mode, _ := m.managedServer()
	for i := range m.infos {
		if m.infos[i].Role == state.RoleServer && m.infos[i].Mode == mode {
			m.infos[i].History = &s
		}
	}
}

// historyLine says on the page of the connections whether a history is kept, where the server answered that.
func (m *model) historyLine() string {
	mode, ok := m.managedServer()
	i := slices.IndexFunc(m.infos, func(i service.RoleInfo) bool { return i.Role == state.RoleServer && i.Mode == mode })
	if !ok || i < 0 || m.infos[i].History == nil {
		return ""
	}
	s := *m.infos[i].History
	line := m.text.Lookup(textHistoryLineOff)
	if s.Enabled {
		line = m.daysText(textHistoryLineOn, textHistoryLineOnDay, s.Days)
	}
	if s.Problem != "" {
		line += "\n" + m.text.Lookup(textHistoryProblem, s.Problem)
	}
	return "\n\n" + line
}

// daysText words a number of days, one of them in its own text.
func (m *model) daysText(many, one kit.TextID, days int) string {
	if days == 1 {
		return m.text.Lookup(one)
	}
	return m.text.Lookup(many, days)
}

// shownTime leaves out the year, so seven columns fit beside each other.
func shownTime(t time.Time) string { return t.Local().Format("01-02 15:04") }

// rebuildHistory builds the list again for the language in force and keeps the marked entry.
func (m *model) rebuildHistory() error {
	p := &m.live.history
	var items []kit.ListItem
	seen := map[string]int{}
	for _, e := range p.page.Entries {
		key := fmt.Sprint(e.Started.Unix(), e.Ended.Unix(), e.From.MachineCode, e.To.MachineCode, e.Service)
		seen[key]++
		ended := shownTime(e.Ended)
		if day := e.Started.Local().Format(time.DateOnly); day == e.Ended.Local().Format(time.DateOnly) {
			ended = e.Ended.Local().Format("15:04")
		}
		items = append(items, kit.ListItem{ID: kit.ItemID(key + " " + strconv.Itoa(seen[key])), Cells: []string{
			e.From.Person + "/" + e.From.Machine, e.To.Person + "/" + e.To.Machine, e.Service, shownTime(e.Started), ended,
			server.ShownBytes(e.SentBytes), server.ShownBytes(e.ReceivedBytes)}})
	}
	empty := textHistoryNone
	if p.filtered() {
		empty = textHistoryNoMatch
	}
	list, err := m.newList(p.list, empty, items, textLiveFrom, textLiveTo, textRightService, textHistoryStarted, textHistoryEnded,
		textLiveSent, textLiveReceived)
	if err != nil {
		return err
	}
	p.list = list
	return nil
}

func (p *historyPage) filtered() bool {
	return p.person != "" || !p.since.IsZero() || !p.until.IsZero()
}

// historyListed reports whether the view shows the list: a history that is off and empty needs one sentence only.
func (m *model) historyListed() bool {
	p := &m.live.history
	return p.known && p.err == nil && (p.page.State.Enabled || len(p.page.Entries) > 0 || p.filtered())
}

func (m *model) historyText() string {
	p := &m.live.history
	if _, ok := m.managedServer(); !ok {
		return m.noServerText(textLiveNoServer)
	}
	switch {
	case !p.known:
		return m.text.Lookup(textHistoryReading)
	case p.err != nil:
		return m.text.Lookup(textHistoryFailed, p.err.Error())
	}
	s := p.page.State
	text := m.text.Lookup(textHistoryOff)
	if s.Enabled {
		text = m.daysText(textHistoryOn, textHistoryOnDay, s.Days)
	} else if len(p.page.Entries) > 0 {
		text += " " + m.text.Lookup(textHistoryLeft)
	}
	if s.Problem != "" {
		text += "\n" + m.text.Lookup(textHistoryProblem, s.Problem)
	}
	if p.filtered() {
		var parts []string
		if p.person != "" {
			parts = append(parts, m.text.Lookup(textMemberPerson)+" "+p.person)
		}
		if !p.since.IsZero() {
			parts = append(parts, m.text.Lookup(textHistoryFrom)+" "+p.since.Format(time.DateOnly))
		}
		if !p.until.IsZero() {
			parts = append(parts, m.text.Lookup(textHistoryUntil)+" "+p.until.Format(time.DateOnly))
		}
		text += "\n" + m.text.Lookup(textHistoryFiltered, strings.Join(parts, ", "))
	}
	if p.page.More {
		text += "\n" + m.text.Lookup(textHistoryMore, len(p.page.Entries))
	}
	return text
}

// historyView is the sentence about the history and below it the past connections.
func (m *model) historyView(room kit.Rect) (string, []kit.Target) {
	p := &m.live.history
	text := m.wrapped(m.historyText(), room.Width)
	top := strings.Count(text, "\n") + 1
	free := room.Height - top - 2
	if _, ok := m.managedServer(); !ok || !m.historyListed() || free < 3 {
		return text, nil
	}
	text += "\n\n  " + m.text.Lookup(textHistoryList) + "\n"
	top += 2
	p.list.SetFocused(true)
	rows, inside := p.list.View(m.styles, room.Width-3, free) // its last column is for the scroll bar
	return text + "  " + strings.ReplaceAll(rows, "\n", "\n  "), kit.OffsetTargets(inside, room.X+2, room.Y+top)
}

func (m *model) historyHints() []kit.Hint {
	p := &m.live.history
	back := kit.Hint{Action: actBack, Label: textHistoryBack}
	reload := kit.Hint{Action: actReload, Label: kit.TextKeyReload}
	switch {
	case !p.known:
		return []kit.Hint{back}
	case p.err != nil:
		return []kit.Hint{back, reload}
	}
	toggle := textHistoryTurnOn
	if p.page.State.Enabled {
		toggle = textHistoryTurnOff
	}
	// Back comes first: a footer too narrow leaves out what stands last.
	hints := []kit.Hint{back, {Action: actHistorySwitch, Label: toggle}, {Action: actHistoryKeep, Label: textHistoryKeep},
		{Action: actFilter, Label: textHistoryFilter}}
	if m.historyListed() {
		hints = append(hints, kit.Hint{Action: actDelete, Label: textHistoryDelete})
	}
	return append(hints, reload)
}

// connectionsAction runs an action of the page of the connections.
func (m *model) connectionsAction(action kit.ActionID) tea.Cmd {
	p := &m.live.history
	_, ok := m.managedServer()
	switch {
	case !ok:
	case action == actHistory:
		p.show = true
		p.drop()
	case action == actReload && p.show:
		p.drop()
	case action == actReload:
		m.live.read = false
	case p.show && p.known && p.err == nil && !p.busy:
		return m.historyAction(action)
	}
	return nil
}

// historyAction changes the history or what the view shows of it.
func (m *model) historyAction(action kit.ActionID) tea.Cmd {
	on := m.live.history.page.State.Enabled
	switch {
	case action == actHistorySwitch && on:
		return m.changeHistory(server.HistoryChange{Enabled: new(false)})
	case action == actHistorySwitch:
		m.askHistory(winHistoryOn, textHistoryOnTitle, m.text.Lookup(textHistoryOnAsk), textHistoryOnEffect, textHistoryTurnOn, false)
	case action == actHistoryKeep:
		m.openHistoryKeep()
	case action == actFilter:
		m.openHistoryFilter()
	case action == actDelete && m.historyListed():
		m.askHistory(winHistoryDelete, textHistoryDelete, m.text.Lookup(textHistoryDeleteAsk), textHistoryDeleteEffect, textHistoryDelete, true)
	}
	return nil
}

func (m *model) changeHistory(c server.HistoryChange) tea.Cmd {
	p := &m.live.history
	mode, _ := m.managedServer()
	p.busy = true
	p.drop()
	src := p.src
	return func() tea.Msg {
		s, err := src.Set(context.Background(), mode, c)
		return historyChangedMsg{s, err}
	}
}

func (m *model) askHistory(id windowID, title kit.TextID, question string, effect, yes kit.TextID, irreversible bool) {
	ask, err := m.newDialog(id, kit.DialogSpec{
		Title: title, Question: question, Consequence: m.text.Lookup(effect), Irreversible: irreversible,
		Answers: []kit.Answer{{Action: actEnter, Label: yes}, {Action: actBack, Label: textCancel}},
		Default: actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.live.history.ask = ask
}

func (m *model) answerHistory(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actEnter && answer != actBack {
		return nil
	}
	p := &m.live.history
	id := p.ask.windowID
	p.ask = nil
	if answer == actBack || p.busy {
		return nil
	}
	switch id {
	case winHistoryOn:
		return m.changeHistory(server.HistoryChange{Enabled: new(true)})
	case winHistoryShorten:
		return m.changeHistory(server.HistoryChange{Days: new(p.days)})
	}
	mode, _ := m.managedServer()
	p.busy = true
	p.drop()
	src := p.src
	return func() tea.Msg {
		n, err := src.Delete(context.Background(), mode)
		return historyDeletedMsg{n, err}
	}
}

const (
	fieldDays  kit.FieldID = "days"
	fieldSince kit.FieldID = "since"
	fieldUntil kit.FieldID = "until"
)

func (m *model) openHistoryForm(id windowID, title, save kit.TextID, fields []kit.FormField) {
	form, err := m.newForm(id, kit.FormSpec{Title: title, Fields: fields, Keys: formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: save, Primary: true}, {Action: actBack, Label: textCancel}},
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.live.history.form = form
}

func (m *model) openHistoryKeep() {
	m.openHistoryForm(winHistoryKeep, textHistoryKeep, kit.TextKeySave, []kit.FormField{{ID: fieldDays, Kind: kit.FieldText,
		Label: textHistoryDays, Hint: textHistoryDaysHint, Value: kit.FormValue{Text: strconv.Itoa(m.live.history.page.State.Days)}}})
}

func (m *model) openHistoryFilter() {
	p := &m.live.history
	m.openHistoryForm(winHistoryFilter, textHistoryFilter, textHistoryApply, []kit.FormField{
		{ID: fieldPerson, Kind: kit.FieldText, Label: textMemberPerson, Hint: textHistoryPersonHint, Value: kit.FormValue{Text: p.person}},
		{ID: fieldSince, Kind: kit.FieldDate, Label: textHistoryFrom, Hint: textHistoryDateHint, Value: kit.FormValue{Time: p.since}},
		{ID: fieldUntil, Kind: kit.FieldDate, Label: textHistoryUntil, Hint: textHistoryDateHint, Value: kit.FormValue{Time: p.until}},
	})
}

func (m *model) answerHistoryForm(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.live.history
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action != actSave:
	case p.form.windowID == winHistoryFilter:
		values := p.form.Values()
		p.person = strings.TrimSpace(values[fieldPerson].Text)
		p.since, p.until = values[fieldSince].Time, values[fieldUntil].Time
		p.form = nil
		// The entries of the old filter must not stand under the new one.
		p.known = false
		p.drop()
	default:
		days, err := strconv.Atoi(strings.TrimSpace(p.form.Values()[fieldDays].Text))
		if err != nil || days < 1 || days > protocol.MaxHistoryDays {
			p.form.SetProblems([]kit.FormProblem{{Field: fieldDays, Cause: m.text.Lookup(textHistoryDaysBad, protocol.MaxHistoryDays)}})
			return nil
		}
		if days < p.page.State.Days {
			p.form, p.days = nil, days
			m.askHistory(winHistoryShorten, textHistoryKeep, m.daysText(textHistoryShortenAsk, textHistoryShortenAskDay, days),
				textHistoryShortenEffect, textHistoryShorten, true)
			return nil
		}
		return m.changeHistory(server.HistoryChange{Days: new(days)})
	}
	return nil
}

// modal returns the open question or form of the view, if there is one.
func (p *historyPage) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case p.form != nil:
		return p.form, p.form.Input(), m.answerHistoryForm
	case p.ask != nil:
		return p.ask, p.ask.Input(), m.answerHistory
	}
	return nil, kit.InputNavigation, nil
}
