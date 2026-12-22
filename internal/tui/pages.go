package tui

import (
	"slices"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// page is one screen of a role. Its ID is unique among the pages of all roles.
type page struct {
	id    kit.TabID
	role  state.Role // empty for the start page, which shows while no role is set up, and for the settings
	title kit.TextID
	text  kit.TextID // what the page shows as long as it has no content; empty for a page that has
}

const (
	startPage     kit.TabID = "start"
	pageOperation kit.TabID = "server-operation"

	pageClientUpdates kit.TabID = "client-updates"
	pageServerUpdates kit.TabID = "server-updates"
)

// pages is the register of all pages, in the order they show. The pages of a role stand together.
var pages = []page{
	{startPage, "", textPageStart, textStart},

	{pageStatus, state.RoleClient, textPageClientStatus, textClientStatus},
	{pageShares, state.RoleClient, textPageClientShares, textClientShares},
	{pageRights, state.RoleClient, textPageClientRights, textClientRights},
	{pageRequests, state.RoleClient, textPageClientRequests, textClientRequests},
	{pagePorts, state.RoleClient, textPageClientPorts, textClientPorts},
	{pageClientUpdates, state.RoleClient, textPageUpdates, ""},

	{pageMembers, state.RoleServer, textPageServerMembers, textServerMembers},
	{pageInvites, state.RoleServer, textPageServerInvites, textServerInvites},
	{pageGroups, state.RoleServer, textPageServerGroups, textServerGroups},
	{pageConnections, state.RoleServer, textPageServerConnections, textServerConnections},
	{pageOperation, state.RoleServer, textPageServerOperation, textServerOperation},
	{pageServerUpdates, state.RoleServer, textPageUpdates, ""},

	{pageSettings, "", kit.TextSettingsTitle, textSettingsLead},
}

// pagesOf returns the pages of the roles set up, or the start page without any, and the settings.
func pagesOf(roles []state.Role) []page {
	var out []page
	for _, p := range pages {
		if p.id == pageSettings || p.id == startPage && len(roles) == 0 || slices.Contains(roles, p.role) {
			out = append(out, p)
		}
	}
	return out
}

// areasOf groups pages by role: each role is an area and its pages are the tabs. A page without a role is an area
// without tabs.
func areasOf(shown []page) []kit.Area {
	var areas []kit.Area
	for _, p := range shown {
		id, title := areaOf(p)
		if len(areas) == 0 || areas[len(areas)-1].ID != id {
			icons := map[kit.AreaID]kit.IconName{kit.AreaID(state.RoleClient): iconClient, kit.AreaID(state.RoleServer): iconServer,
				kit.AreaID(pageSettings): iconSettings}
			areas = append(areas, kit.Area{ID: id, Title: title, IconName: icons[id]})
		}
		if p.role == "" {
			continue
		}
		last := &areas[len(areas)-1]
		last.Tabs = append(last.Tabs, kit.Tab{ID: p.id, Title: p.title})
	}
	return areas
}

func areaOf(p page) (kit.AreaID, kit.TextID) {
	switch p.role {
	case state.RoleClient:
		return kit.AreaID(p.role), textAreaClient
	case state.RoleServer:
		return kit.AreaID(p.role), textAreaServer
	}
	return kit.AreaID(p.id), p.title
}

// pageName names p with its area, since both roles have pages with the same title.
func (m *model) pageName(p page) string {
	if p.role == "" {
		return m.text.Lookup(p.title)
	}
	_, area := areaOf(p)
	return m.text.Lookup(area) + " › " + m.text.Lookup(p.title)
}

// firstPage is the page an area opens on.
func firstPage(a kit.Area) kit.TabID {
	if len(a.Tabs) == 0 {
		return kit.TabID(a.ID)
	}
	return a.Tabs[0].ID
}

func pageIDs(ps []page) []string {
	ids := make([]string, len(ps))
	for i, p := range ps {
		ids[i] = string(p.id)
	}
	return ids
}

func (m *model) open(id kit.TabID) {
	if id != m.page {
		m.shares.read, m.members.read, m.rights.read, m.ports.read = false, false, false, false
		m.requests.read = false
		m.live.read, m.live.known = false, false
		m.live.history.close()
		m.members.showRights = false
		m.settings.focused = false
	}
	m.page = id
	if id == pageSettings {
		m.offerStartPages()
	}
}

// step opens the page that many places on, across the roles and with wrap-around.
func (m *model) step(by int) {
	n := len(m.shown)
	m.open(m.shown[(m.index()+by+n)%n].id)
}

// index is the place of the open page among the pages shown.
func (m *model) index() int {
	return max(0, slices.IndexFunc(m.shown, func(p page) bool { return p.id == m.page }))
}
