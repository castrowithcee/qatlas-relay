package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// statusInterval is the time between two looks at the roles of this machine.
const statusInterval = 5 * time.Second

// statusLoader reads the roles of this machine and their services.
type statusLoader func(context.Context) ([]service.RoleInfo, error)

type statusMsg struct {
	infos []service.RoleInfo
	autos map[state.Mode]update.Auto
	err   error
}

// nextStatus reads the status again after the interval.
func (m *model) nextStatus() tea.Cmd {
	load := m.load
	if load == nil {
		return nil
	}
	return tea.Tick(statusInterval, func(time.Time) tea.Msg { return m.loadStatus(load) })
}

// readStatus reads the status now, beside the regular look.
func (m *model) readStatus() tea.Cmd {
	load := m.load
	if load == nil {
		return nil
	}
	return func() tea.Msg { return freshMsg(m.loadStatus(load)) }
}

// freshMsg is a status between two regular ones.
type freshMsg statusMsg

func (m *model) loadStatus(load statusLoader) statusMsg {
	ctx, cancel := context.WithTimeout(context.Background(), statusInterval)
	defer cancel()
	infos, err := load(ctx)
	return statusMsg{infos: infos, autos: m.autosOf(infos), err: err}
}

// takeStatus keeps a status that was read and shows the pages of its roles.
func (m *model) takeStatus(msg statusMsg) {
	if msg.err != nil {
		return
	}
	m.infos, m.autos, m.shown = msg.infos, msg.autos, pagesOf(rolesOf(msg.infos))
	if !slices.Contains(pageIDs(m.shown), string(m.page)) {
		m.page = m.shown[0].id
	}
}

// rolesOf lists the roles in infos. A role whose state only its service may read counts as well.
func rolesOf(infos []service.RoleInfo) []state.Role {
	var roles []state.Role
	for _, i := range infos {
		if !slices.Contains(roles, i.Role) {
			roles = append(roles, i.Role)
		}
	}
	return roles
}

// serviceText tells about the system service on the page that shows how a role runs.
func (m *model) serviceText(p page) string {
	if p.id != "client-status" && p.id != "server-operation" {
		return ""
	}
	for _, i := range m.infos {
		if i.Role == p.role && i.Service != "" {
			text := "\n\n" + m.text.Lookup(textService, m.text.Lookup(conditionText(i.Service)))
			switch i.Access {
			case service.Manage:
				text += "\n" + m.text.Lookup(textManage)
			case service.Denied:
				text += "\n" + m.text.Lookup(textManageDenied, control.Group, control.JoinCommand)
			}
			return text
		}
	}
	return ""
}

func conditionText(c service.Condition) kit.TextID {
	switch c {
	case service.Running:
		return textServiceRunning
	case service.Starting:
		return textServiceStarting
	case service.Stopped:
		return textServiceStopped
	case service.Failed:
		return textServiceFailed
	case service.NotInstalled:
		return textServiceNotInstalled
	}
	return textServiceUnknown
}
