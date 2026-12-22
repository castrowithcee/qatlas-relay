package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

// serviceCheck is the check of one entry: under way until done.
type serviceCheck struct {
	seq    int
	done   bool
	at     time.Time
	result core.Check
	reason shares.Reason // for an own share that does not answer
	detail string
}

// serviceChecks holds the checks of a page under a key that says all about the entry, so a result never shows at
// another one or at a changed one.
type serviceChecks struct {
	by  map[string]serviceCheck
	seq int
}

// start notes a check of key as under way, unless one already is.
func (c *serviceChecks) start(key string) (seq int, ok bool) {
	if old, found := c.by[key]; found && !old.done {
		return 0, false
	}
	if c.by == nil {
		c.by = map[string]serviceCheck{}
	}
	c.seq++
	c.by[key] = serviceCheck{seq: c.seq}
	return c.seq, true
}

// keep forgets the checks of entries that are gone or have changed.
func (c *serviceChecks) keep(keys []string) {
	for key := range c.by {
		if !slices.Contains(keys, key) {
			delete(c.by, key)
		}
	}
}

type serviceCheckedMsg struct {
	page   kit.TabID
	key    string
	seq    int
	health shares.Health // the reason and message are only those of an own share
	err    error
}

func checkKey(parts ...string) string { return strings.Join(parts, "\x00") }

func shareKey(s shares.Share) string { return checkKey(s.Name, s.Target) }

func rightKey(r client.Right) string {
	machine := ""
	if r.Machine != nil {
		machine = r.Machine.Code
	}
	return checkKey(r.ID, r.Service, r.Person.Code, machine, strconv.FormatBool(r.Unknown))
}

func portKey(p ports.Port) string {
	return checkKey(strconv.Itoa(p.Number), p.Service, p.PersonCode, p.MachineCode, p.User, strconv.FormatBool(p.Open))
}

// checkTarget is the marked entry of the open page that can be checked, with what asks about it.
type checkTarget struct {
	checks  *serviceChecks
	key     string
	service string
	ask     func(context.Context) (shares.Health, error)
}

func (m *model) checkTarget() (checkTarget, bool) {
	switch {
	case m.sharesActive():
		id, _ := m.shares.list.Selected()
		s, ok := m.shareAt(id)
		mode, _ := m.managedClient()
		src := m.shares.src
		return checkTarget{&m.shares.checks, shareKey(s), s.Name, func(ctx context.Context) (shares.Health, error) {
			return src.Check(ctx, mode, s.Name)
		}}, ok
	case m.rightsActive():
		id, _ := m.rights.list.Selected()
		r, given, ok := m.rightAt(id)
		if !ok || given || r.Machine == nil {
			return checkTarget{}, false
		}
		mode, _ := m.managedClient()
		src := m.rights.src
		d := client.Destination{Service: r.Service, Person: r.Person.Code, Machine: r.Machine.Code}
		return checkTarget{&m.rights.checks, rightKey(r), r.Service, func(ctx context.Context) (shares.Health, error) {
			check, err := src.Check(ctx, mode, d)
			return shares.Health{Check: check}, err
		}}, true
	case m.portsActive():
		p, ok := m.markedPort()
		mode, _, _ := m.portsClient()
		src := m.ports.src
		return checkTarget{&m.ports.checks, portKey(p), p.Service, func(ctx context.Context) (shares.Health, error) {
			check, err := src.Check(ctx, mode, p.Number)
			return shares.Health{Check: check}, err
		}}, ok
	}
	return checkTarget{}, false
}

// checkMarked asks about the marked entry, only ever when the person wants it.
func (m *model) checkMarked() tea.Cmd {
	t, ok := m.checkTarget()
	if !ok {
		return nil
	}
	seq, ok := t.checks.start(t.key)
	if !ok {
		return nil
	}
	page := m.page
	return func() tea.Msg {
		health, err := t.ask(context.Background())
		return serviceCheckedMsg{page, t.key, seq, health, err}
	}
}

func (m *model) handleChecked(msg serviceCheckedMsg) {
	checks := &m.ports.checks
	switch msg.page {
	case pageShares:
		checks = &m.shares.checks
	case pageRights:
		checks = &m.rights.checks
	}
	if c, ok := checks.by[msg.key]; !ok || c.seq != msg.seq {
		return // the entry is gone or has changed
	}
	if msg.err != nil {
		delete(checks.by, msg.key)
		m.fail(msg.err)
		return
	}
	checks.by[msg.key] = serviceCheck{seq: msg.seq, done: true, at: m.now(), result: msg.health.Check,
		reason: msg.health.Reason, detail: msg.health.Message}
}

// checkText is what the page says below its lead about the check of the marked entry, or nothing.
func (m *model) checkText() string {
	t, ok := m.checkTarget()
	if !ok {
		return ""
	}
	c, ok := t.checks.by[t.key]
	switch {
	case !ok:
		return ""
	case !c.done:
		return "\n\n" + m.text.Lookup(textCheckRunning, t.service)
	}
	var text kit.TextID
	switch {
	case c.result.State == core.Reachable:
		text = textCheckReachable
	case c.result.State == core.NoAnswer:
		text = textCheckNoAnswer
	case c.result.State == core.MachineOffline:
		text = textCheckMachineOffline
	case c.result.State == core.ClientOffline:
		text = textCheckClientOffline
	case c.result.Update == core.UpdateServer:
		text = textCheckUpdateServer
	default:
		text = textCheckUpdatePeer
	}
	out := "\n\n" + m.text.Lookup(textCheckedAt, c.at.Format("15:04:05")) + " " + m.text.Lookup(text, t.service)
	if c.reason == shares.Unanswered {
		return out // that is all there is to it, for a TCP target too
	}
	if p, known := shareProblems[c.reason]; known {
		return out + " " + m.text.Lookup(p.cause)
	}
	if c.detail != "" {
		out += " " + c.detail
	}
	return out
}

// checkHint is the key of the footer for the marked entry, if it can be checked.
func (m *model) checkHint() []kit.Hint {
	if _, ok := m.checkTarget(); !ok {
		return nil
	}
	return []kit.Hint{{Action: actTest, Label: textKeyService}}
}
