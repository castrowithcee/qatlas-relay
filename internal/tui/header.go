package tui

import (
	"slices"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// The targets of the states in the header. They open the page where the person deals with the state and have no key.
const (
	actShowClient   kit.ActionID = "show.client"
	actShowServer   kit.ActionID = "show.server"
	actShowRestart  kit.ActionID = "show.restart"
	actShowRequests kit.ActionID = "show.requests"
)

// statePage is the page that a state in the header leads to.
func (m *model) statePage(action kit.ActionID) kit.TabID {
	switch action {
	case actShowClient:
		return pageStatus
	case actShowServer:
		return pageOperation
	case actShowRequests:
		return pageRequests
	}
	if i := slices.IndexFunc(m.shown, func(p page) bool { return showsUpdates(p.id) }); i >= 0 && !showsUpdates(m.page) {
		return m.shown[i].id
	} else if i < 0 {
		return startPage
	}
	return m.page
}

// marks are the right side of the header: the states that wait for the person, a newer release and, last, the running
// version.
func (m *model) marks() []kit.StatusMark {
	var marks []kit.StatusMark
	state := func(on bool, kind kit.StatusKind, text, short kit.TextID, action kit.ActionID) {
		if !on {
			return
		}
		mark := kit.StatusMark{Kind: kind, Text: m.text.Lookup(text), Short: []string{m.text.Lookup(short)}, Rank: kit.MarkBeforeNormal}
		if m.statePage(action) != m.page {
			mark.Action = action
		}
		marks = append(marks, mark)
	}
	state(slices.ContainsFunc(m.infos, removedClient), kit.StatusFail, textHeaderRemoved, textHeaderRemovedShort, actShowClient)
	state(slices.ContainsFunc(m.infos, lostClient), kit.StatusFail, textHeaderOffline, textHeaderOfflineShort, actShowClient)
	state(slices.ContainsFunc(m.infos, asksAboutMachine), kit.StatusWarn, textHeaderMachine, textHeaderMachineShort, actShowClient)
	state(slices.ContainsFunc(m.infos, askedForAccess), kit.StatusWarn, textHeaderRequests, textHeaderRequestsShort, actShowRequests)
	state(slices.ContainsFunc(m.infos, stoppedServer), kit.StatusFail, textHeaderServer, textHeaderServerShort, actShowServer)
	state(m.updates.outdated(), kit.StatusWarn, textHeaderRestart, textHeaderRestartShort, actShowRestart)
	u := &m.updates
	if u.newest != "" && !u.outdated() {
		marks = append(marks, kit.StatusMark{Text: m.text.Lookup(textHeaderNewer, u.newest), Short: []string{m.text.Lookup(textHeaderNewerShort, u.newest)},
			Rank: kit.MarkBeforeNormal, Action: actUpdate})
	}
	if u.src != nil {
		marks = append(marks, kit.StatusMark{Text: u.src.Installed(), Rank: kit.MarkAlways})
	}
	return marks
}

func removedClient(i service.RoleInfo) bool {
	return i.Connection != nil && i.Connection.Phase == client.Removed
}

// lostClient reports a client that should be connected and is not. One that connects for the first time is on its way,
// and one that the person starts by hand may rest.
func lostClient(i service.RoleInfo) bool {
	if i.Role != state.RoleClient {
		return false
	}
	if c := i.Connection; c != nil {
		return c.Phase == client.Waiting || c.Phase == client.Connecting && c.Problem != nil
	}
	return i.Start != service.ByHand && (i.Service == service.Stopped || i.Service == service.Failed)
}

func asksAboutMachine(i service.RoleInfo) bool {
	return i.Access == service.Manage && i.Connection != nil &&
		slices.ContainsFunc(i.Connection.Machines, func(o client.Machine) bool { return o.Waiting })
}

func askedForAccess(i service.RoleInfo) bool {
	return i.Access == service.Manage && i.Connection != nil && i.Connection.WaitingRequests > 0
}

func stoppedServer(i service.RoleInfo) bool {
	return i.Role == state.RoleServer && i.Mode == state.ModeSystem && (i.Service == service.Stopped || i.Service == service.Failed)
}
