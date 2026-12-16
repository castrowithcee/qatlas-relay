package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// checkEvery is the least time between two checks for a newer release.
const checkEvery = 24 * time.Hour

type (
	// checkedMsg answers the check in the background, foundMsg the search that a person asked for.
	checkedMsg targetMsg
	foundMsg   targetMsg
)

func newerThanRunning(e selfupdate.Entry) string {
	if e.Current {
		return ""
	}
	return e.Version
}

// checkRelease looks for a newer release in the background, where the settings allow it and it is time again. Only the
// header tells what came of it, and nothing tells of a failure.
func (m *model) checkRelease() tea.Cmd {
	u := &m.updates
	if !m.prefs.ReleaseCheck || u.src == nil || u.outdated() || !u.checked.IsZero() && time.Since(u.checked) < checkEvery {
		return nil
	}
	u.checked = time.Now()
	src := u.src
	return func() tea.Msg {
		target, err := src.Find(context.Background(), "")
		return checkedMsg{target, err}
	}
}

// findUpdate looks for a newer release on any page, to ask whether to install it.
func (m *model) findUpdate() tea.Cmd {
	u := &m.updates
	switch {
	case u.src == nil:
		return nil
	case u.outdated():
		m.message = m.restartMessage()
		return nil
	case u.finding || u.installing:
		return nil // the message tells
	}
	u.finding = true
	src := u.src
	return func() tea.Msg {
		target, err := src.Find(context.Background(), "")
		return foundMsg{target, err}
	}
}

// offerUpdate asks about the release that was found. A part that is open keeps the keys: a question that comes up
// while somebody types would take the next enter for its answer.
func (m *model) offerUpdate(msg foundMsg) {
	u := &m.updates
	u.finding = false
	part, _, _ := m.modal()
	tell := func(kind kit.MessageKind, id kit.TextID, args ...any) {
		m.message = &kit.Message{Kind: kind, Text: m.text.Lookup(id, args...)}
	}
	switch {
	case errors.Is(msg.err, selfupdate.ErrDevelopmentBuild):
		tell(kit.MessageWarning, textUpdatesDevelopment)
		return
	case msg.err != nil:
		tell(kit.MessageError, textUpdatesNotFound, msg.err.Error())
		return
	}
	u.newest = newerThanRunning(msg.target.Entry)
	switch {
	case u.newest == "":
		tell(kit.MessageResult, textUpdatesNewest)
	case u.installing || u.outdated():
	case part != nil:
		tell(kit.MessageStatus, textUpdatesAvailable, u.newest)
	default:
		m.askUpdate(msg.target)
	}
}

// restartText tells about a program that is installed and does not run yet, or is empty.
func (m *model) restartText() string {
	u := &m.updates
	switch {
	case u.done && u.doneErr != nil:
		return m.text.Lookup(textUpdatesDone, u.target.Version) + "\n" + m.text.Lookup(textUpdatesUnfinished, u.doneErr.Error())
	case u.done:
		return m.text.Lookup(textUpdatesDone, u.target.Version)
	case u.replaced:
		return m.text.Lookup(textUpdatesReplaced)
	}
	return ""
}

func (m *model) restartMessage() *kit.Message {
	kind := kit.MessageResult
	if m.updates.doneErr != nil {
		kind = kit.MessageWarning
	}
	return &kit.Message{Kind: kind, Text: strings.ReplaceAll(m.restartText(), "\n", " ")}
}

// updateMessage tells outside the pages of the updates what an update is doing.
func (m *model) updateMessage() *kit.Message {
	u := &m.updates
	switch {
	case u.finding:
		return &kit.Message{Kind: kit.MessageStatus, Text: m.text.Lookup(textUpdatesLoading)}
	case u.installing && !showsUpdates(m.page):
		return &kit.Message{Kind: kit.MessageStatus, Text: m.text.Lookup(textUpdatesInstalling, u.target.Version)}
	}
	return nil
}

// restartNote is restartText behind the text of the start page: without a role there is no page of the updates.
func (m *model) restartNote() string {
	if text := m.restartText(); m.page == startPage && text != "" {
		return "\n\n" + text
	}
	return ""
}
