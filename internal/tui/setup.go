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
	// Export writes the running server of mode to the new file at path, and Open reads such a file.
	Export(ctx context.Context, mode state.Mode, path, password string) error
	Open(ctx context.Context, path, password string) (*server.Backup, error)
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

// serverSetup is the state of the setup: first the domain is asked for, then who serves port 443 where that is open,
// then the question about the plan.
type serverSetup struct {
	src     setupSource
	domain  *dialogWindow
	choice  *dialogWindow
	ask     *dialogWindow
	request setup.Request
	plan    setup.Plan
	// working is set while the plan is made, applying while the machine changes; quit waits for the end of that.
	working, applying, quit bool
	move                    *formWindow // asks for an export or an import
	moving                  bool        // that is under way
	// note is what came of the last attempt.
	note string
}

// dialog is the open question, or nil.
func (s *serverSetup) dialog() *dialogWindow {
	if s.domain != nil {
		return s.domain
	}
	if s.choice != nil {
		return s.choice
	}
	return s.ask
}

// modal returns the form or the question that is open over the page.
func (s *serverSetup) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	if s.move != nil {
		return s.move, s.move.Input(), m.answerMove
	}
	if d := s.dialog(); d != nil {
		return d, d.Input(), m.answerSetup
	}
	return nil, kit.InputNavigation, nil
}

// offersSetup reports whether the page tells about the server role, and so offers its setup.
func (m *model) offersSetup() bool {
	return m.setup.src != nil && (m.page == startPage || m.page == "client-status" || m.page == pageOperation) &&
		!m.setup.working && !m.setup.applying
}

func (m *model) setupHints() []kit.Hint {
	if !m.offersSetup() {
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
	ask, err := m.newDialog(winSetupDomain, kit.DialogSpec{
		Title: textSetupTitle, Question: m.text.Lookup(textSetupDomain),
		Input:   &kit.DialogInput{Value: value},
		Answers: []kit.Answer{{Action: actEnter, Label: textSetupNext}, {Action: actBack, Label: textCancel}},
		Default: actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.setup.domain = ask
}

// askWay lets the person choose who serves port 443: for the first setup what to do without a proxy, later every way.
func (m *model) askWay(first bool) {
	spec := kit.DialogSpec{Title: textSetupTitle, Question: m.text.Lookup(textSetupNone), Consequence: m.text.Lookup(textSetupChoice),
		CloseOutside: actBack, Keys: dialogKeys()}
	if !first {
		spec.Question, spec.Consequence = m.text.Lookup(textSetupSwitch), m.text.Lookup(textSetupKeep)
		spec.Answers = []kit.Answer{{Action: actProxy, Label: textKeyProxy}}
	}
	spec.Answers = append(spec.Answers, kit.Answer{Action: actCaddy, Label: textKeyCaddy}, kit.Answer{Action: actTraefik, Label: textKeyTraefik},
		kit.Answer{Action: actDirect, Label: textKeyDirect}, kit.Answer{Action: actBack, Label: textCancel})
	ask, err := m.newDialog(winSetupWay, spec)
	if err != nil {
		m.fail(err)
		return
	}
	m.setup.choice = ask
}

// setupDetails lists every change of a plan.
func (m *model) setupDetails(plan setup.Plan) []kit.DialogLine {
	var details []kit.DialogLine
	say := func(id kit.TextID, args ...any) {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(id, args...)})
	}
	if plan.Stops != nil {
		say(textSetupStops, plan.Stops.String())
	}
	if plan.Starts != nil {
		say(textSetupStarts, plan.Starts.String())
	}
	if plan.Config.Direct {
		say(textSetupTerms)
	}
	if i := plan.Route.Install; i != nil {
		say(textSetupInstalls, i.String(), i.Source)
		if !i.Updated() {
			say(textSetupNoUpdates)
		}
		if i.Allows {
			say(textSetupPackageAllows, proxy.ConnectCommand(true))
		}
	}
	for _, c := range plan.Route.Changes {
		effect, text := c.Effect()
		say(effectText(effect), c.Path)
		for _, line := range strings.Split(text, "\n") {
			details = append(details, kit.DialogLine{Prefix: "  ", Text: strings.ReplaceAll(line, "\t", "  "), Style: kit.StyleHint})
		}
	}
	if len(details) == 0 {
		say(textSetupUnchanged)
	}
	if plan.Allows {
		say(textSetupAllows, plan.Way(), proxy.ConnectCommand(true))
	}
	if plan.Revokes {
		say(textSetupRevokes, proxy.ConnectCommand(false))
	}
	return details
}

// askSetup shows every change and asks for the confirmation.
func (m *model) askSetup(plan setup.Plan) {
	consequence := m.text.Lookup(textSetupConsequence, plan.Way())
	switch {
	case plan.Config.Direct:
		consequence = m.text.Lookup(textSetupDirect)
	case plan.Route.Install != nil:
		consequence = m.text.Lookup(textSetupInstall, plan.Way())
	}
	if plan.Replaces {
		consequence = m.text.Lookup(textMoveReplaces) + " " + consequence
	}
	if b := plan.Import; b != nil {
		consequence = m.text.Lookup(textMoveGoesOn, b.Relay, b.Created.Local().Format("2006-01-02 15:04")) + " " + consequence
	}
	ask, err := m.newDialog(winSetupPlan, kit.DialogSpec{
		Title:       textSetupTitle,
		Question:    m.text.Lookup(textSetupAsk, plan.Config.Domain),
		Consequence: consequence,
		Details:     m.setupDetails(plan),
		Answers:     []kit.Answer{{Action: actEnter, Label: textKeyServer}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	})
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
	if !ok || answer == "" {
		return nil
	}
	plan, src := s.plan, s.src
	if s.domain != nil {
		s.request = setup.Request{Domain: s.domain.Value()}
	}
	ways := map[kit.ActionID]setup.Request{actProxy: {Proxy: proxy.Any}, actCaddy: {Install: proxy.Caddy},
		actTraefik: {Install: proxy.Traefik}, actDirect: {Direct: true}}
	way := ways[answer]
	s.request.Proxy, s.request.Install, s.request.Direct = way.Proxy, way.Install, way.Direct
	asked := s.ask != nil
	// A server that is set up already can switch, so the person says what to do about port 443.
	named := s.domain != nil && m.config().Domain != ""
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
	if named {
		m.askWay(false)
		return nil
	}
	s.working = true
	return m.planSetup()
}

func (m *model) handleSetup(msg tea.Msg) tea.Cmd {
	s := &m.setup
	switch msg := msg.(type) {
	case planMsg:
		s.working = false
		var none *proxy.NoneError
		if errors.As(msg.err, &none) && !none.Taken {
			m.askWay(true)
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
	case m.page != startPage && m.page != "client-status" && m.page != pageOperation:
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
	if c.Domain != "" && c.Direct {
		return m.text.Lookup(textOperationAddress, "https://"+c.Domain) + "\n" + m.text.Lookup(textOperationDirect)
	}
	if c.Domain == "" || c.Route == nil {
		return m.text.Lookup(textOperationNone)
	}
	return m.text.Lookup(textOperationAddress, "https://"+c.Domain) + "\n" + m.text.Lookup(textOperationProxy, string(c.Route.Kind)) +
		"\n" + m.text.Lookup(textOperationListen, c.Listen)
}
