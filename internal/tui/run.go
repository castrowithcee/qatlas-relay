package tui

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// Run opens the interface on out and returns when the person quits. The caller makes sure input and output are a
// terminal.
func Run(out io.Writer, environ []string) error {
	dir, err := state.UserDir()
	if err != nil {
		return err
	}
	infos, err := service.Status(context.Background())
	if err != nil {
		return err
	}
	host, err := update.ThisHost()
	if err != nil {
		return err
	}
	m, err := newModel(dir, infos, kit.DetectColorProfile(out, environ), kit.DetectCharsetMode(environ))
	if err != nil {
		return err
	}
	m.readAuto = update.AutoOf
	m.autos = m.autosOf(infos)
	m.load, m.updates.src, m.shares.src = service.Status, update.New(host), clientShares{}
	m.setup.src, m.members.src, m.join.src, m.rights.src, m.ports.src, m.own.src = thisServer{}, serverMembers{}, thisClient{}, clientRights{}, clientPorts{}, ownClient{}
	m.live.src, m.live.history.src = serverLive{}, serverHistory{}
	m.requests.src = clientRequests{}
	m.mode.run = switchClient
	filter := kit.NewInputFilter(nil)
	program := tea.NewProgram(m, tea.WithFilter(filter.Filter), tea.WithOutput(out), tea.WithEnvironment(environ))
	filter.Attach(program.Send)
	_, err = program.Run()
	return err
}
