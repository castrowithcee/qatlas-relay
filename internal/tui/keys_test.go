package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

// Every page of the key table is a page of the interface or the one of the questions, so no key is tied to nothing.
func TestKeyTableNamesOnlyPagesThatExist(t *testing.T) {
	known := append(pageIDs(pages), dialogPage)
	table := keyTable()
	for id, on := range actionPages() {
		if !slices.ContainsFunc(table, func(a kit.Action) bool { return a.ID == id }) {
			t.Errorf("%s has pages and no key", id)
		}
		for _, p := range on {
			if !slices.Contains(known, p) {
				t.Errorf("%s names the page %q", id, p)
			}
		}
	}
}

func TestOwnKeysActOnTheirPagesOnly(t *testing.T) {
	m := newTestModel(t)
	role := []string{string(startPage), string(pageStatus), string(pageOperation)}
	want := map[string]map[string]kit.ActionID{} // page, then key
	add := func(id kit.ActionID, key string, on ...string) {
		for _, p := range on {
			if want[p] == nil {
				want[p] = map[string]kit.ActionID{}
			}
			want[p][key] = id
		}
	}
	add(actTest, "t", string(pageShares), string(pageRights), string(pagePorts))
	add(actStart, "s", string(pageStatus))
	add(actStop, "S", string(pageStatus))
	add(actBoot, "a", string(pageStatus))
	add(actSwitch, "w", string(pageStatus))
	add(actLeave, "L", string(pageStatus))
	add(actCheck, "N", string(pageStatus))
	add(actServer, "u", role...)
	add(actJoin, "j", role...)
	add(actMove, "M", role...)
	add(actOperator, "o", string(pageMembers))
	add(actLimit, "l", string(pageMembers))
	add(actLimitAll, "L", string(pageMembers))
	add(actAuto, "a", string(pageClientUpdates), string(pageServerUpdates))
	add(actHistory, "h", string(pageConnections))
	add(actHistorySwitch, "w", string(pageConnections))
	for key, id := range map[string]kit.ActionID{"a": actCaddy, "t": actTraefik, "p": actProxy, "P": actDirect, "x": actReject,
		"y": actConfirm, "w": actCopyWindows} {
		add(id, key, dialogPage)
	}
	for _, p := range append(pageIDs(pages), dialogPage) {
		for _, key := range []string{"a", "b", "g", "h", "j", "L", "l", "M", "N", "o", "P", "p", "S", "s", "t", "u", "v", "w", "x", "y", "z"} {
			msg, err := tuitest.KeyPress(key)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := m.keys.Page(p).Match(msg, kit.InputNavigation); got != want[p][key] {
				t.Errorf("%s: %s runs %q, want %q", p, key, got, want[p][key])
			}
		}
	}
}

// In a narrow terminal the answers of a question stand in the footer instead of a box.
func TestAnswersStandInANarrowTerminal(t *testing.T) {
	m := newTestModel(t)
	m.askWay(false)
	m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	seen := map[kit.ActionID]bool{}
	for y := range minHeight {
		for x := range minWidth {
			seen[m.mouse.Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}).Action] = true
		}
	}
	for _, id := range []kit.ActionID{actProxy, actCaddy, actTraefik, actDirect, actBack} {
		if !seen[id] {
			t.Errorf("%s takes no click:\n%s", id, m.view)
		}
	}
}
