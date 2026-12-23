package tui

import (
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// statusText is what the page of a role shows: how the running client is connected or the server reached, or what
// will be here.
func (m *model) statusText(p page) string {
	for _, i := range m.infos {
		switch {
		case i.Role != p.role:
		case p.id == "client-status" && i.Connection != nil:
			return m.connectionText(*i.Connection)
		case p.id == pageStatus && i.Mode == state.ModeUser:
			return m.text.Lookup(textClientStopped)
		case p.id == pageOperation && i.Server != nil:
			return m.operationText(i)
		}
	}
	return m.text.Lookup(p.text)
}

func (m *model) connectionText(s client.Status) string {
	text := m.text.Lookup(textConnectionUnset)
	switch s.Phase {
	case client.Connected:
		text = m.text.Lookup(textConnectionConnected, s.Relay) + "\n" + m.text.Lookup(textConnectionAddress, s.Address) + m.personText(s)
		if s.HistoryDays > 0 {
			text += "\n\n" + m.daysText(textMemberHistory, textMemberHistoryDay, int(s.HistoryDays))
		}
		return text
	case client.Connecting:
		text = m.text.Lookup(textConnectionConnecting, s.Address)
	case client.Waiting, client.Removed:
		text = m.text.Lookup(textConnectionLost, s.Address)
	}
	if s.Problem != nil {
		text += "\n\n" + m.problemText(*s.Problem)
	}
	if s.Retry != nil {
		text += "\n" + m.text.Lookup(textConnectionRetry, s.Retry.Local().Format("15:04:05"))
	}
	return text
}

func (m *model) problemText(p client.Problem) string {
	switch p.Reason {
	case client.Unreachable:
		return m.text.Lookup(textProblemUnreachable, p.Detail)
	case client.WrongServer:
		return m.text.Lookup(textProblemWrongServer)
	case client.NotAdmitted:
		return m.text.Lookup(textProblemNotAdmitted)
	case client.TooMany:
		return m.text.Lookup(textProblemTooMany)
	case client.ClientTooOld:
		return m.neededRelease(textProblemClientTooOld, p)
	case client.ServerTooOld:
		return m.neededRelease(textProblemServerTooOld, p)
	case client.Replaced:
		return m.text.Lookup(textProblemReplaced)
	case client.Gone:
		return m.text.Lookup(textProblemRemoved)
	case client.Stopping:
		return m.text.Lookup(textProblemStopping)
	}
	return m.text.Lookup(textProblemOther, p.Detail)
}

func (m *model) neededRelease(id kit.TextID, p client.Problem) string {
	text := m.text.Lookup(id)
	if p.Release != "" {
		text += "\n" + m.text.Lookup(textNeededRelease, p.Release)
	}
	return text
}

// wrapped is the text of a page, wrapped with a margin.
func (m *model) wrapped(text string, width int) string {
	lines := []string{""}
	for _, par := range strings.Split(text, "\n") {
		for _, line := range kit.Wrap(par, width-4) {
			lines = append(lines, "  "+line)
		}
	}
	return strings.Join(lines, "\n")
}
