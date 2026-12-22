package protocol

import (
	"errors"
	"testing"
)

// oldWelcome has the fields of Welcome that clients knew before the history.
type oldWelcome struct{ Welcome }

func (m *oldWelcome) fields(c *codec) {
	c.text(1, &m.Relay, true)
	c.text(2, &m.Operator, true)
	c.text(3, &m.Release, true)
	c.array(4, m.Member[:], true)
	c.text(5, &m.MemberName, true)
	c.text(6, &m.MachineName, true)
	c.uint32(7, &m.MaxStreams, true)
	c.array(8, m.OperatorMember[:], false)
	c.text(optionalTag, &m.NeededRelease, false)
}

func TestWelcomeWithAHistory(t *testing.T) {
	sent := samples(t)["welcome-history"].(*Welcome)
	b := must[[]byte](t)(encodeFields(sent))
	var old oldWelcome
	if err := decodeFields(&old, b); err != nil {
		t.Fatal(err)
	}
	if old.Relay != sent.Relay || old.MaxStreams != sent.MaxStreams || old.HistoryDays != 0 {
		t.Errorf("got %+v", old.Welcome)
	}
	sent.HistoryDays = MaxHistoryDays + 1
	if _, err := encodeFields(sent); !errors.Is(err, ErrMalformed) {
		t.Errorf("got %v", err)
	}
}
