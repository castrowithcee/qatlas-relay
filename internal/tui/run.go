package tui

import (
	"context"
	"io"
	"slices"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Run opens the interface on out and returns when the person quits. The caller makes sure input and output are a
// terminal.
func Run(out io.Writer, environ []string) error {
	dir, err := state.UserDir()
	if err != nil {
		return err
	}
	roles, err := rolesSetUp()
	if err != nil {
		return err
	}
	m, err := newModel(dir, roles, kit.DetectColorProfile(out, environ), kit.DetectCharsetMode(environ))
	if err != nil {
		return err
	}
	filter := kit.NewInputFilter(nil)
	program := tea.NewProgram(m, tea.WithFilter(filter.Filter), tea.WithOutput(out), tea.WithEnvironment(environ))
	filter.Attach(program.Send)
	_, err = program.Run()
	return err
}

// rolesSetUp lists the roles of this machine. A role whose state only its service may read counts as well.
func rolesSetUp() ([]state.Role, error) {
	infos, err := state.Status(context.Background())
	if err != nil {
		return nil, err
	}
	var roles []state.Role
	for _, i := range infos {
		if !slices.Contains(roles, i.Role) {
			roles = append(roles, i.Role)
		}
	}
	return roles, nil
}
