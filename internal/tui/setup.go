package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// setupSource sets the server up; tests answer it without changing a machine.
type setupSource interface {
	Check() error
	Prepare(ctx context.Context, r setup.Request) (setup.Plan, error)
	Apply(ctx context.Context, p setup.Plan, confirmed bool) (setup.Result, error)
}

// thisServer is the setup of the machine the interface runs on.
type thisServer struct{}

func (thisServer) Check() error { return setup.Check() }

func (thisServer) Prepare(ctx context.Context, r setup.Request) (setup.Plan, error) {
	return setup.Prepare(ctx, r)
}

func (thisServer) Apply(ctx context.Context, p setup.Plan, confirmed bool) (setup.Result, error) {
	return setup.Apply(ctx, p, confirmed)
}

type (
	planMsg struct {
		plan setup.Plan
		err  error
	}
	setupMsg struct {
		result setup.Result
		err    error
	}
)

// serverSetup is the state of the setup: first the domain is asked for, then which proxy to install where none runs,
// then the question about the plan.
type serverSetup struct {
	src     setupSource
	domain  *kit.Dialog
	choice  *kit.Dialog
	ask     *kit.Dialog
	request setup.Request
	plan    setup.Plan
	// working is set while the plan is made, applying while the machine changes; quit waits for the end of that.
	working, applying, quit bool
	// note is what came of the last attempt.
	note string
}

// dialog is the open question, or nil.
func (s *serverSetup) dialog() *kit.Dialog {
	if s.domain != nil {
		return s.domain
	}
	if s.choice != nil {
		return s.choice
	}
	return s.ask
}

// offersSetup reports whether the page tells about the server role, and so offers its setup.
func (m *model) offersSetup() bool {
	return m.setup.src != nil && (m.page == startPage || m.page == "client-status" || m.page == "server-operation") &&
		!m.setup.working && !m.setup.applying
}

// setupHints stays out of the footer of a client, where the key works as well; the help names it.
func (m *model) setupHints() []kit.Hint {
	if !m.offersSetup() || m.page == "client-status" {
		return nil
	}
	return []kit.Hint{{Action: actServer, Label: textKeyServer}}
}

func (m *model) startSetup() {
	if !m.offersSetup() {
		return
	}
	s := &m.setup
	s.note = ""
	if err := s.src.Check(); err != nil {
		s.note = explained(err)
		return
	}
	m.askDomain(m.config().Domain)
}

// config is the configuration of the system service of the server, if there is one.
func (m *model) config() server.Config {
	for _, i := range m.infos {
		if i.Role == state.RoleServer && i.Mode == state.ModeSystem && i.Server != nil {
			return *i.Server
		}
	}
	return server.Config{}
}

func dialogKeys() kit.DialogKeys {
	return kit.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown}
}

func (m *model) askDomain(value string) {
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textSetupTitle, Question: m.text.Lookup(textSetupDomain),
		Input:   &kit.DialogInput{Value: value},
		Answers: []kit.Answer{{Action: actEnter, Label: textSetupNext}, {Action: actBack, Label: textCancel}},
		Default: actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.setup.domain = ask
}

// askInstall lets the person choose the proxy to install.
func (m *model) askInstall() {
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textSetupTitle, Question: m.text.Lookup(textSetupNone), Consequence: m.text.Lookup(textSetupChoice),
		Answers:      []kit.Answer{{Action: actCaddy, Label: textKeyCaddy}, {Action: actTraefik, Label: textKeyTraefik}, {Action: actBack, Label: textCancel}},
		CloseOutside: actBack, Keys: dialogKeys(),
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.setup.choice = ask
}

// askSetup shows every change and asks for the confirmation.
func (m *model) askSetup(plan setup.Plan) {
	var details []kit.DialogLine
	consequence := textSetupConsequence
	if i := plan.Route.Install; i != nil {
		consequence = textSetupInstall
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textSetupInstalls, i.String(), i.Source)})
		if !i.Updated() {
			details = append(details, kit.DialogLine{Text: m.text.Lookup(textSetupNoUpdates)})
		}
	}
	for _, c := range plan.Route.Changes {
		effect, text := c.Effect()
		details = append(details, kit.DialogLine{Text: m.text.Lookup(effectText(effect), c.Path)})
		for _, line := range strings.Split(text, "\n") {
			details = append(details, kit.DialogLine{Prefix: "  ", Text: strings.ReplaceAll(line, "\t", "  "), Style: kit.StyleHint})
		}
	}
	if len(details) == 0 {
		details = []kit.DialogLine{{Text: m.text.Lookup(textSetupUnchanged)}}
	}
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title:       textSetupTitle,
		Question:    m.text.Lookup(textSetupAsk, plan.Config.Domain),
		Consequence: m.text.Lookup(consequence, plan.Route.Proxy.String()),
		Details:     details,
		Answers:     []kit.Answer{{Action: actEnter, Label: textKeyServer}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.setup.ask, m.setup.plan = ask, plan
}

func effectText(e proxy.Effect) kit.TextID {
	switch e {
	case proxy.Creates:
		return textSetupCreates
	case proxy.Appends:
		return textSetupAppends
	}
	return textSetupReplaces
}

// answerSetup takes the answer of the open question.
func (m *model) answerSetup(answer kit.ActionID, ok bool) tea.Cmd {
	s := &m.setup
	installs := map[kit.ActionID]proxy.Kind{actCaddy: proxy.Caddy, actTraefik: proxy.Traefik}
	if !ok || answer == "" {
		return nil
	}
	plan, src := s.plan, s.src
	if s.domain != nil {
		s.request = setup.Request{Domain: s.domain.Value()}
	}
	s.request.Install = installs[answer]
	asked := s.ask != nil
	s.domain, s.choice, s.ask = nil, nil, nil
	if answer == actBack {
		return nil
	}
	if asked {
		s.applying = true
		return func() tea.Msg {
			result, err := src.Apply(context.Background(), plan, true)
			return setupMsg{result, err}
		}
	}
	s.working = true
	request := s.request
	return func() tea.Msg {
		plan, err := src.Prepare(context.Background(), request)
		return planMsg{plan, err}
	}
}

// setupPointer gives a click or the wheel to the open question.
func (m *model) setupPointer(res kit.MouseResult) tea.Cmd {
	d := m.setup.dialog()
	if res.WheelSteps != 0 {
		d.Wheel(res.WheelSteps)
		return nil
	}
	return m.answerSetup(d.Click(res))
}

func (m *model) handleSetup(msg tea.Msg) tea.Cmd {
	s := &m.setup
	switch msg := msg.(type) {
	case planMsg:
		s.working = false
		var none *proxy.NoneError
		if errors.As(msg.err, &none) {
			m.askInstall()
			return nil
		}
		if msg.err != nil {
			s.note = explained(msg.err)
			return nil
		}
		m.askSetup(msg.plan)
	case setupMsg:
		s.applying = false
		s.note = m.text.Lookup(textSetupDone, msg.result.Address)
		if msg.result.Warning != "" {
			s.note += "\n" + msg.result.Warning
		}
		if msg.err != nil {
			s.note = explained(msg.err)
		}
		if s.quit {
			return tea.Quit
		}
		return m.readStatus()
	}
	return nil
}

// explained is an error with what the person can do about it.
func explained(err error) string {
	var e *core.Error
	if errors.As(err, &e) && e.NextStep != "" {
		return e.Message + "\n" + e.NextStep
	}
	return err.Error()
}

// setupText is the progress or the outcome of the setup, behind the text of a page that offers it.
func (m *model) setupText() string {
	s := &m.setup
	text := s.note
	switch {
	case m.page != startPage && m.page != "client-status" && m.page != "server-operation":
		return ""
	case s.working:
		text = m.text.Lookup(textSetupWorking)
	case s.applying:
		text = m.text.Lookup(textSetupApplying)
	}
	if text == "" {
		return ""
	}
	return "\n\n" + text
}

// operationText tells how the server is reached.
func (m *model) operationText(i service.RoleInfo) string {
	c := i.Server
	if c.Domain == "" || c.Route == nil {
		return m.text.Lookup(textOperationNone)
	}
	return m.text.Lookup(textOperationAddress, "https://"+c.Domain) + "\n" + m.text.Lookup(textOperationProxy, string(c.Route.Kind)) +
		"\n" + m.text.Lookup(textOperationListen, c.Listen)
}
