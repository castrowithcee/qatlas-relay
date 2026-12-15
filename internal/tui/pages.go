package tui

import (
	"slices"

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
	{"client-rights", state.RoleClient, textPageClientRights, textClientRights},
	{"client-updates", state.RoleClient, textPageUpdates, ""},

	{pageMembers, state.RoleServer, textPageServerMembers, textServerMembers},
	{pageInvites, state.RoleServer, textPageServerInvites, textServerInvites},
	{"server-groups", state.RoleServer, textPageServerGroups, textServerGroups},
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
