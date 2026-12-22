package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// problemDuration is how long a warning or an error stands: longer than a success, since it names what to do.
	problemDuration = 30 * time.Second
	// toastInterval is how often the bar of a toast moves.
	toastInterval = 200 * time.Millisecond
)

type toastTickMsg struct{}

// tell shows what just happened as a toast, which replaces the one before.
func (m *model) tell(kind kit.MessageKind, text string) {
	m.toast = kit.Toast{Kind: kind, Text: text, Shown: m.clock()}
	if kind == kit.MessageWarning || kind == kit.MessageError {
		m.toast.Duration = problemDuration
	}
}

func (m *model) report(msg *kit.Message) { m.tell(msg.Kind, msg.Text) }

// tickToast asks for the next drawing while a toast stands.
func (m *model) tickToast() tea.Cmd {
	if m.ticking || !m.toast.Active(m.clock()) {
		return nil
	}
	m.ticking = true
	return tea.Tick(toastInterval, func(time.Time) tea.Msg { return toastTickMsg{} })
}

// standingLines are the line of what holds right now: it stays under the page as long as it holds, unlike a toast.
func (m *model) standingLines(width int) []string {
	msg := m.updateMessage()
	if msg == nil {
		msg = m.neededMessage()
	}
	if msg == nil {
		return nil
	}
	return strings.Split(m.styles.Message(msg.Kind, msg.Text, max(width, 1)), "\n")
}

// below puts lines under the first height rows of content.
func below(content string, height int, lines []string) string {
	if len(lines) == 0 {
		return content
	}
	rows := strings.Split(content, "\n")
	rows = append(rows, make([]string, max(height-len(rows), 0))...)
	return strings.Join(append(rows[:height], lines...), "\n")
}
