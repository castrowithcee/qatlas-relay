package tui

import (
	"context"
	"runtime"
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
	// replaced says that another program than the running one is installed.
	replaced bool
	err      error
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
	src := m.updates.src
	return statusMsg{infos: infos, autos: m.autosOf(infos), replaced: src != nil && src.Replaced(), err: err}
}

// takeStatus keeps a status that was read and shows the pages of its roles.
func (m *model) takeStatus(msg statusMsg) {
	m.updates.replaced = msg.replaced && !m.updates.installing
	if msg.err != nil {
		return
	}
	m.infos, m.autos, m.shown = msg.infos, msg.autos, pagesOf(rolesOf(msg.infos))
	m.members.read, m.rights.read, m.ports.read = false, false, false
	m.live.read, m.live.history.read, m.requests.read = false, false, false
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

// serviceText tells about the service on the page that shows how a role runs.
func (m *model) serviceText(p page) string {
	if p.id != "client-status" && p.id != pageOperation {
		return ""
	}
	for _, i := range m.infos {
		if i.Role == state.RoleClient && i.Role == p.role && i.Mode == state.ModeUser && i.Service != "" {
			return m.userClientText(i)
		}
		if i.Role == p.role && i.Service != "" {
			text := "\n\n" + m.text.Lookup(textService, m.text.Lookup(conditionText(i.Service)))
			switch i.Access {
			case service.Manage:
				text += "\n" + m.text.Lookup(manageText(i.Role))
			case service.Denied:
				text += "\n" + m.deniedText(i.Role)
			}
			return text
		}
	}
	return ""
}

func manageText(role state.Role) kit.TextID {
	if role == state.RoleServer {
		return textManageServer
	}
	return textManage
}

// deniedText says who may manage a service and how to become one of them.
func (m *model) deniedText(role state.Role) string {
	id := textManageDenied
	switch {
	case role == state.RoleServer:
		id = textManageServerDenied
	case runtime.GOOS == "windows":
		id = textManageDeniedWindows
	}
	group, command := control.Access(role)
	return m.text.Lookup(id, group, command)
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
