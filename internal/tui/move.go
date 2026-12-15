package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func (thisServer) Export(ctx context.Context, mode state.Mode, path, password string) error {
	export, err := control.Export(ctx, service.DialServer(mode), password)
	if err != nil {
		return err
	}
	return server.WriteExport(path, export)
}

func (thisServer) Open(ctx context.Context, path, password string) (*server.Backup, error) {
	b, err := server.ReadExport(ctx, path, password)
	return &b, err
}

type (
	exportedMsg struct {
		path string
		err  error
	}
	openedMsg struct {
		backup *server.Backup
		err    error
	}
)

const (
	fieldWhat     kit.FieldID = "what"
	fieldFile     kit.FieldID = "file"
	fieldPassword kit.FieldID = "password"
	fieldAgain    kit.FieldID = "again"

	whatExport kit.ChoiceID = "export"
	whatImport kit.ChoiceID = "import"
)

// moveHints stays out of the footer of a client, like the setup.
func (m *model) moveHints() []kit.Hint {
	if len(m.setupHints()) == 0 {
		return nil
	}
	return []kit.Hint{{Action: actMove, Label: textKeyMove}}
}

// openMoveForm asks for the file that the server goes to or comes from.
func (m *model) openMoveForm() {
	if !m.offersSetup() {
		return
	}
	m.setup.note = ""
	what := kit.FormField{ID: fieldWhat, Kind: kit.FieldChoice, Label: textMoveWhat, Hint: textMoveWhatHint, Value: kit.FormValue{Choice: whatImport},
		Choices: []kit.Choice{{ID: whatImport, Label: textMoveImport}}}
	fields := []kit.FormField{what,
		{ID: fieldFile, Kind: kit.FieldText, Label: textMoveFile, Hint: textMoveFileHint},
		{ID: fieldPassword, Kind: kit.FieldMasked, Label: textMovePassword, Hint: textMovePasswordHint}}
	if _, ok := m.managedServer(); ok {
		fields[0].Value.Choice = whatExport
		fields[0].Choices = append([]kit.Choice{{ID: whatExport, Label: textMoveExport}}, what.Choices...)
		fields = append(fields, kit.FormField{ID: fieldAgain, Kind: kit.FieldMasked, Label: textMoveAgain, Hint: textMoveAgainHint})
	}
	form, err := kit.NewForm(kit.FormSpec{Title: textMoveTitle, Fields: fields, Keys: formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textSetupNext, Primary: true}, {Action: actBack, Label: textCancel}}}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.setup.move = form
}

func (m *model) answerMove(action kit.ActionID, _ bool) tea.Cmd {
	s := &m.setup
	switch {
	case s.moving:
	case action == actBack:
		s.move = nil
	case action == actSave:
		values := s.move.Values()
		path, password := strings.TrimSpace(values[fieldFile].Text), values[fieldPassword].Text
		export := values[fieldWhat].Choice == whatExport
		if problem := m.moveProblem(export, path, password, values[fieldAgain].Text); problem.Cause != "" {
			s.move.SetProblems([]kit.FormProblem{problem})
			return nil
		}
		src := s.src
		if export {
			s.moving = true
			mode, _ := m.managedServer()
			return func() tea.Msg { return exportedMsg{path, src.Export(context.Background(), mode, path, password)} }
		}
		if err := src.Check(); err != nil {
			s.move.SetProblems([]kit.FormProblem{problemOf(err)})
			return nil
		}
		s.moving = true
		return func() tea.Msg {
			backup, err := src.Open(context.Background(), path, password)
			return openedMsg{backup, err}
		}
	}
	return nil
}

func (m *model) moveProblem(export bool, path, password, again string) kit.FormProblem {
	switch {
	case path == "":
		return kit.FormProblem{Field: fieldFile, Cause: m.text.Lookup(textMoveNoFile)}
	case password == "":
		return kit.FormProblem{Field: fieldPassword, Cause: m.text.Lookup(textMoveNoPassword)}
	case export && server.CheckPassword(password) != nil:
		return kit.FormProblem{Field: fieldPassword, Cause: m.text.Lookup(textMoveShort, server.MinPassword)}
	case export && again != password:
		return kit.FormProblem{Field: fieldAgain, Cause: m.text.Lookup(textMoveDiffers)}
	}
	return kit.FormProblem{}
}

// handleMove takes the outcome of the form: a file, or a server that is set up like any other from there on.
func (m *model) handleMove(msg tea.Msg) tea.Cmd {
	s := &m.setup
	s.moving = false
	var err error
	switch msg := msg.(type) {
	case exportedMsg:
		if err = msg.err; err == nil {
			s.move, s.note = nil, m.text.Lookup(textMoveExported, msg.path)
		}
	case openedMsg:
		if err = msg.err; err == nil {
			s.move, s.working = nil, true
			// The question about the plan says what it replaces.
			s.request = setup.Request{Import: msg.backup, Replace: true}
			return m.planSetup()
		}
	}
	if err != nil && s.move != nil {
		s.move.SetProblems([]kit.FormProblem{problemOf(err)})
	}
	return nil
}

func (m *model) planSetup() tea.Cmd {
	src, request := m.setup.src, m.setup.request
	return func() tea.Msg {
		plan, err := src.Prepare(context.Background(), request)
		return planMsg{plan, err}
	}
}
