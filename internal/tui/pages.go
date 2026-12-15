package tui

import (
	"slices"
	"strconv"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// page is one screen of a role. Its ID is unique among the pages of all roles.
type page struct {
	id    kit.TabID
	role  state.Role // empty for the start page, which shows while no role is set up
	title kit.TextID
	text  kit.TextID // what the page shows as long as it has no content; empty for a page that has
}

const startPage kit.TabID = "start"

// pages is the register of all pages, in the order they show. The pages of a role stand together.
var pages = []page{
	{startPage, "", textPageStart, textStart},

	{pageStatus, state.RoleClient, textPageClientStatus, textClientStatus},
	{pageShares, state.RoleClient, textPageClientShares, textClientShares},
	{pageRights, state.RoleClient, textPageClientRights, textClientRights},
	{pagePorts, state.RoleClient, textPageClientPorts, textClientPorts},
	{"client-updates", state.RoleClient, textPageUpdates, ""},

	{pageMembers, state.RoleServer, textPageServerMembers, textServerMembers},
	{pageInvites, state.RoleServer, textPageServerInvites, textServerInvites},
	{pageGroups, state.RoleServer, textPageServerGroups, textServerGroups},
	{"server-connections", state.RoleServer, textPageServerConnections, textServerConnections},
	{"server-operation", state.RoleServer, textPageServerOperation, textServerOperation},
	{"server-updates", state.RoleServer, textPageUpdates, ""},
}

// pagesOf returns the pages of the roles set up, or the start page without any.
func pagesOf(roles []state.Role) []page {
	if len(roles) == 0 {
		roles = []state.Role{""}
	}
	var out []page
	for _, p := range pages {
		if slices.Contains(roles, p.role) {
			out = append(out, p)
		}
	}
	return out
}

// areasOf groups pages by role: each role is an area and its pages are the tabs.
func areasOf(shown []page) []kit.Area {
	var areas []kit.Area
	for _, p := range shown {
		id, title := areaOf(p)
		if len(areas) == 0 || areas[len(areas)-1].ID != id {
			areas = append(areas, kit.Area{ID: id, Title: title})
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

func pageIDs(ps []page) []string {
	ids := make([]string, len(ps))
	for i, p := range ps {
		ids[i] = string(p.id)
	}
	return ids
}

// openNumber opens the page with the number on a key, where 0 is the tenth.
func (m *model) openNumber(key string) {
	if n, err := strconv.Atoi(key); err == nil && (n+9)%10 < len(m.shown) {
		m.open(m.shown[(n+9)%10].id)
	}
}

func (m *model) open(id kit.TabID) {
	if id != m.page {
		m.shares.read, m.members.read, m.rights.read, m.ports.read = false, false, false, false
		m.members.showRights = false
	}
	m.page = id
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
