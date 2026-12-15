package tui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// updater is what the page of the updates needs of update.Updater; tests answer it without a release server.
type updater interface {
	Installed() string
	List(ctx context.Context) ([]selfupdate.Entry, error)
	Find(ctx context.Context, tag string) (selfupdate.Target, error)
	Consequences(target selfupdate.Target) selfupdate.Consequences
	Install(ctx context.Context, target selfupdate.Target, report io.Writer) error
	Auto() (update.Auto, error)
	SetAuto(on bool) error
}

type (
	releasesMsg struct {
		entries []selfupdate.Entry
		err     error
	}
	targetMsg struct {
		target selfupdate.Target
		err    error
	}
	installedMsg struct{ err error }
)

// updates is the state behind the pages of the updates, which show the same for every role.
type updates struct {
	src     updater
	read    bool // the releases were asked for since the start or the last reload
	loading bool
	entries []selfupdate.Entry
	err     error
	list    *kit.List

	target     selfupdate.Target
	ask        *kit.Dialog
	installing bool
	cancel     context.CancelFunc
	quit       bool // quit once the installation has ended
	done       bool // a new program is in place; the running one is the old one
	doneErr    error
}

func showsUpdates(id kit.TabID) bool { return id == "client-updates" || id == "server-updates" }

// loadUpdates asks for the releases when an updates page opens for the first time.
func (m *model) loadUpdates() tea.Cmd {
	u := &m.updates
	if !showsUpdates(m.page) || u.read || u.src == nil {
		return nil
	}
	u.read, u.loading, u.err = true, true, nil
	src := u.src
	return func() tea.Msg {
		entries, err := src.List(context.Background())
		return releasesMsg{entries, err}
	}
}

// rebuildUpdates builds the list again for the language in force and keeps the marked release.
func (m *model) rebuildUpdates() error {
	list, err := kit.NewList(kit.ListSpec{
		Columns: []kit.Column{{Title: textUpdatesVersion}, {Title: textUpdatesNote, Flex: true}},
		Keys: kit.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack},
		Search: kit.SearchNone,
		Empty:  textUpdatesNone,
	}, m.keys, m.text)
	if err != nil {
		return err
	}
	u := &m.updates
	var items []kit.ListItem
	for _, e := range u.entries {
		items = append(items, kit.ListItem{ID: kit.ItemID(e.Version), Cells: []string{e.Version, m.releaseNote(e)}})
	}
	if err := list.SetItems(items); err != nil {
		return err
	}
	list.Select(kit.ItemID(u.suggested().Version))
	if u.list != nil {
		if id, ok := u.list.Selected(); ok {
			list.Select(id)
		}
	}
	list.SetFocused(true)
	u.list = list
	return nil
}

// suggested is the release to mark first: the newest stable one, or the installed one where none is newer.
func (u *updates) suggested() selfupdate.Entry {
	for _, e := range u.entries {
		if e.Current || !e.Older && !e.Prerelease {
			return e
		}
	}
	return selfupdate.Entry{}
}

func (m *model) releaseNote(e selfupdate.Entry) string {
	var notes []string
	switch {
	case e.Current:
		notes = append(notes, m.text.Lookup(textUpdatesInstalled))
	case e.Older:
		notes = append(notes, m.text.Lookup(textUpdatesOlder))
	default:
		notes = append(notes, m.text.Lookup(textUpdatesNewer))
	}
	if e.Prerelease {
		notes = append(notes, m.text.Lookup(textUpdatesCandidate))
	}
	return strings.Join(notes, ", ")
}

// handleUpdates takes the answers of the release source.
func (m *model) handleUpdates(msg tea.Msg) tea.Cmd {
	u := &m.updates
	switch msg := msg.(type) {
	case releasesMsg:
		u.loading, u.entries, u.err = false, msg.entries, msg.err
		if err := m.rebuildUpdates(); err != nil {
			m.fail(err)
		}
	case targetMsg:
		u.loading = false
		switch {
		case msg.err != nil:
			m.fail(msg.err)
		case !msg.target.Current && showsUpdates(m.page):
			m.askUpdate(msg.target)
		}
	case installedMsg:
		return m.updateEnded(msg.err)
	}
	return nil
}

func (m *model) updateEnded(err error) tea.Cmd {
	u := &m.updates
	u.cancel()
	u.installing = false
	_, unfinished := errors.AsType[*update.Unfinished](err)
	switch {
	case err == nil || unfinished:
		u.done, u.doneErr = true, err
	case !errors.Is(err, context.Canceled):
		m.fail(err)
	}
	if u.quit {
		return tea.Quit
	}
	return nil
}

// listActive reports whether the keys of the list act: an updates page shows releases to choose from.
func (m *model) listActive() bool {
	u := &m.updates
	return showsUpdates(m.page) && !u.loading && !u.installing && !u.done && u.err == nil && u.list != nil
}

// listKey gives a key press to the list. Left and right change the page instead, since the list has no groups.
func (m *model) listKey(msg tea.KeyPressMsg) (kit.ItemID, bool) {
	action, _ := m.keys.Match(msg, kit.InputNavigation)
	if !m.listActive() || action == actLeft || action == actRight {
		return "", false
	}
	return m.updates.list.Update(msg)
}

// updatesPointer gives a click or the wheel to the open question, else to the list.
func (m *model) updatesPointer(res kit.MouseResult) tea.Cmd {
	u := &m.updates
	switch {
	case u.ask != nil && res.WheelSteps != 0:
		u.ask.Wheel(res.WheelSteps)
	case u.ask != nil:
		return m.answerUpdate(u.ask.Click(res))
	case res.WheelSteps != 0:
		u.list.Wheel(res.WheelSteps)
	default:
		open, _ := u.list.Click(res)
		return m.chooseRelease(open)
	}
	return nil
}

// updatesAction runs a footer action of the updates page.
func (m *model) updatesAction(action kit.ActionID) tea.Cmd {
	u := &m.updates
	if action == actReload {
		u.read = u.loading || u.installing || u.done // loadUpdates reads again once this is false
		return nil
	}
	if !m.listActive() {
		return nil
	}
	open, _ := u.list.Act(actEnter)
	return m.chooseRelease(open)
}

// chooseRelease reads the release a person opened in the list.
func (m *model) chooseRelease(id kit.ItemID) tea.Cmd {
	u := &m.updates
	i := slices.IndexFunc(u.entries, func(e selfupdate.Entry) bool { return e.Version == string(id) })
	if i < 0 || u.entries[i].Current {
		return nil
	}
	u.loading, m.message = true, nil
	src := u.src
	return func() tea.Msg {
		target, err := src.Find(context.Background(), string(id))
		return targetMsg{target, err}
	}
}

func (m *model) askUpdate(target selfupdate.Target) {
	u := &m.updates
	q := u.src.Consequences(target)
	var details []kit.DialogLine
	if q.Older {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textUpdatesAskOlder)})
	}
	if q.Prerelease {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textUpdatesAskCandidate)})
	}
	if q.OtherProcesses > 0 {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textUpdatesAskOthers, q.OtherProcesses)})
	}
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title:       textUpdatesAskTitle,
		Question:    m.text.Lookup(textUpdatesAsk, target.Version),
		Consequence: m.text.Lookup(textUpdatesAskReplaces, u.src.Installed()),
		Details:     details,
		Answers:     []kit.Answer{{Action: actEnter, Label: textUpdatesInstall}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack,
		Keys: kit.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	u.ask, u.target = ask, target
}

// answerUpdate closes the question on its answer and starts the installation on a yes.
func (m *model) answerUpdate(answer kit.ActionID, ok bool) tea.Cmd {
	u := &m.updates
	if !ok || answer != actEnter && answer != actBack {
		return nil
	}
	u.ask = nil
	if answer == actBack {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.installing, u.cancel = true, cancel
	src, target := u.src, u.target
	return func() tea.Msg { return installedMsg{src.Install(ctx, target, io.Discard)} }
}

// quitNow ends the interface. A running installation is never cut off: its download stops at once, a replacement
// that has begun runs to its end first, and so does a setup of the server.
func (m *model) quitNow() tea.Cmd {
	if m.setup.applying {
		m.setup.quit = true
		return nil
	}
	if u := &m.updates; u.installing {
		u.quit = true
		u.cancel()
		return nil
	}
	return tea.Quit
}

// updatesHints are the keys of the updates page for the footer.
func (m *model) updatesHints() []kit.Hint {
	u := &m.updates
	if !showsUpdates(m.page) || u.loading || u.installing || u.done {
		return nil
	}
	hints := []kit.Hint{{Action: actReload, Label: kit.TextKeyReload}, {Action: actAuto, Label: textKeyAuto}}
	if m.listActive() {
		hints = append([]kit.Hint{{Action: actEnter, Label: textUpdatesInstall}}, hints...)
	}
	return hints
}

// updatesText is the sentence above the list, or instead of it.
func (m *model) updatesText() string {
	u := &m.updates
	installed := m.text.Lookup(textUpdatesRunning, u.src.Installed()) + "\n" + m.autoLine() + "\n"
	switch {
	case u.installing:
		return installed + m.text.Lookup(textUpdatesInstalling, u.target.Version)
	case u.done && u.doneErr != nil:
		return m.text.Lookup(textUpdatesDone, u.target.Version) + "\n" + m.text.Lookup(textUpdatesUnfinished, u.doneErr.Error())
	case u.done:
		return m.text.Lookup(textUpdatesDone, u.target.Version)
	case u.loading:
		return installed + m.text.Lookup(textUpdatesLoading)
	case errors.Is(u.err, selfupdate.ErrDevelopmentBuild):
		return installed + m.text.Lookup(textUpdatesDevelopment)
	case u.err != nil:
		return installed + m.text.Lookup(textUpdatesFailed, u.err.Error())
	}
	if e := u.suggested(); e.Version != "" && !e.Current {
		return installed + m.text.Lookup(textUpdatesAvailable, e.Version)
	}
	return installed + m.text.Lookup(textUpdatesNewest)
}

// updatesPage draws the page into room and returns the click targets of the list.
func (m *model) updatesPage(room kit.Rect) (string, []kit.Target) {
	text := m.wrapped(m.updatesText(), room.Width)
	top := strings.Count(text, "\n") + 2
	if !m.listActive() || room.Height-top < 3 {
		return text, nil
	}
	rows, targets := m.updates.list.View(m.styles, room.Width-4, room.Height-top)
	rows = "  " + strings.ReplaceAll(rows, "\n", "\n  ")
	return text + "\n\n" + rows, kit.OffsetTargets(targets, room.X+2, room.Y+top)
}
