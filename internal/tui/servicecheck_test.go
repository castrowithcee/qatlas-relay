package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

func TestCheckASharedService(t *testing.T) {
	src := twoShares()
	src.check, src.reason = core.Check{State: core.NoAnswer}, shares.Unanswered
	m := sharesModel(t, src)
	if src.checkErr != nil || len(m.shares.checks.by) != 0 {
		t.Fatal("opening the page checked a service")
	}
	wantScreen(t, m, "t check")
	settle(m, press(m, "t"))
	wantScreen(t, m, "Checked at", "ssh does not answer.")
	if strings.Contains(ansi.Strip(m.view), "socket") {
		t.Fatal("a TCP target is called a socket")
	}

	// A changed share is another one, and its old result goes.
	src.items[0].Target = "127.0.0.1:2222"
	m.shares.read = false
	settle(m, m.loadPage())
	m.refresh()
	if strings.Contains(ansi.Strip(m.view), "Checked at") {
		t.Fatal("the old result shows")
	}
	if len(m.shares.checks.by) != 0 {
		t.Fatal("the old result is kept")
	}

	src.checkErr = &core.Error{Code: output.CodeNotFound, Message: "no service is shared"}
	settle(m, press(m, "t"))
	wantScreen(t, m, "no service is shared")
}

func TestLateCheckStaysWithItsEntry(t *testing.T) {
	src := twoShares()
	src.check = core.Check{State: core.Reachable}
	m := sharesModel(t, src)
	cmd := press(m, "t") // the answer comes after the cursor moved on
	wantScreen(t, m, "Checking ssh ...")
	if again := press(m, "t"); again != nil && len(m.shares.checks.by) != 1 {
		t.Fatal("a second check started")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	settle(m, cmd)
	if strings.Contains(ansi.Strip(m.view), "takes connections") {
		t.Fatal("the result shows at another entry")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	wantScreen(t, m, "ssh takes connections.")
}

func TestCheckAReceivedRightAndAPort(t *testing.T) {
	rights := someRights()
	rights.check = core.Check{State: core.NotCheckable, Update: core.UpdatePeer}
	m := rightsModel(t, rights)
	settle(m, press(m, "t")) // the first right is a given one
	if len(rights.checked) != 0 {
		t.Fatal("a given right was checked")
	}
	for range len(rights.rights.Given) {
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	settle(m, press(m, "t"))
	wantScreen(t, m, "web cannot be checked until qrelay")

	ports := somePorts()
	ports.check = core.Check{State: core.MachineOffline}
	p := portsModel(t, ports, service.Manage)
	p.prefs.Language = uiprefs.LanguageGerman
	if err := p.rebuildText(); err != nil {
		t.Fatal(err)
	}
	settle(p, press(p, "t"))
	wantScreen(t, p, "Der Rechner von database ist nicht")
}
