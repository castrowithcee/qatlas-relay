package handshake

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// memConn is one end of an in-memory connection. change may replace the n-th message this end sends.
type memConn struct {
	in, out chan []byte
	sent    int
	change  func(n int, b []byte) []byte
}

func (c *memConn) ReadMessage() ([]byte, error) {
	b, ok := <-c.in
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return b, nil
}

func (c *memConn) WriteMessage(b []byte) error {
	b = bytes.Clone(b)
	if c.change != nil {
		b = c.change(c.sent, b)
	}
	c.sent++
	c.out <- b
	return nil
}

func newKey(t *testing.T) protocol.PrivateKey {
	t.Helper()
	k, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

type outcome struct {
	i, r       *Result
	iErr, rErr error
}

type tamper func(n int, b []byte) []byte

// shake runs both sides. A side that fails closes its direction, so the other one never hangs.
func shake(i, r Config, fromI, fromR tamper) outcome {
	a, b := make(chan []byte, 8), make(chan []byte, 8)
	var o outcome
	done := make(chan struct{})
	go func() {
		defer close(done)
		o.r, o.rErr = Respond(&memConn{in: a, out: b, change: fromR}, r)
		close(b)
	}()
	o.i, o.iErr = Initiate(&memConn{in: b, out: a, change: fromI}, i)
	close(a)
	<-done
	return o
}

func TestBothSidesAgree(t *testing.T) {
	client, server := newKey(t), newKey(t)
	for _, purpose := range []Purpose{Link, Stream} {
		o := shake(Config{Purpose: purpose, Prologue: []byte("p"), Key: client, Intent: protocol.IntentLogin, Release: "0.1.0"},
			Config{Purpose: purpose, Prologue: []byte("p"), Key: server}, nil, nil)
		if err := errors.Join(o.iErr, o.rErr); err != nil {
			t.Fatal(err)
		}
		if o.i.Peer.Key != server.Public() || o.r.Peer.Key != client.Public() || o.r.Peer.Intent != protocol.IntentLogin ||
			o.r.Peer.Release != "0.1.0" || o.i.Version != protocol.Supported.Max || o.r.Version != protocol.Supported.Max {
			t.Errorf("initiator %+v, responder %+v", o.i, o.r)
		}
		for _, way := range []struct{ from, to *Cipher }{{o.i.Send, o.r.Receive}, {o.r.Send, o.i.Receive}} {
			for _, want := range []string{"one", "two"} {
				record, err := way.from.Seal(nil, []byte(want))
				if err != nil {
					t.Fatal(err)
				}
				if got, err := way.to.Open(nil, record); err != nil || string(got) != want {
					t.Errorf("%q, %v", got, err)
				}
			}
		}
	}
}

// TestEveryChangeIsNoticed flips one bit in each message. The side that gets it must not finish.
func TestEveryChangeIsNoticed(t *testing.T) {
	for n := range 2 {
		for _, at := range []int{1, 60, -1} { // type, inside, end
			flip := func(i int, b []byte) []byte {
				if i == n {
					b[(at+len(b))%len(b)] ^= 1
				}
				return b
			}
			cfg := func() Config { return Config{Purpose: Link, Key: newKey(t)} }
			if o := shake(cfg(), cfg(), flip, nil); o.rErr == nil {
				t.Errorf("responder took changed message %d of the initiator", n)
			}
			if o := shake(cfg(), cfg(), nil, flip); o.iErr == nil || o.rErr == nil {
				t.Errorf("changed message %d of the responder: initiator %v, responder %v", n, o.iErr, o.rErr)
			}
		}
	}
}

func TestDifferentContextFails(t *testing.T) {
	base := Config{Purpose: Stream, Prologue: []byte("ssh"), Key: newKey(t)}
	for name, other := range map[string]Config{
		"prologue": {Purpose: Stream, Prologue: []byte("web"), Key: newKey(t)},
		"purpose":  {Purpose: Link, Prologue: []byte("ssh"), Key: newKey(t)},
	} {
		if o := shake(base, other, nil, nil); o.iErr == nil || o.rErr == nil {
			t.Errorf("%s: initiator %v, responder %v", name, o.iErr, o.rErr)
		}
	}
}

// TestWrongPeerLearnsNothing covers someone in between who answers with an own key.
func TestWrongPeerLearnsNothing(t *testing.T) {
	want := newKey(t).Public()
	cfg := Config{Purpose: Link, Key: newKey(t), CheckPeer: func(id protocol.Identity) error {
		if id.Key != want {
			return protocol.ErrUntrusted
		}
		return nil
	}}
	o := shake(cfg, Config{Purpose: Link, Key: newKey(t)}, nil, nil)
	var rejected *RejectedError
	if !errors.Is(o.iErr, protocol.ErrUntrusted) || !errors.As(o.rErr, &rejected) || rejected.Code != protocol.CodeUntrusted {
		t.Errorf("initiator %v, responder %v", o.iErr, o.rErr)
	}
}

func TestVersions(t *testing.T) {
	cfg := func(v protocol.Range) Config { return Config{Purpose: Link, Key: newKey(t), Versions: v} }
	o := shake(cfg(protocol.Range{Min: 1, Max: 3}), cfg(protocol.Range{Min: 2, Max: 5}), nil, nil)
	if o.iErr != nil || o.rErr != nil || o.i.Version != 3 || o.r.Version != 3 {
		t.Errorf("%+v", o)
	}
	o = shake(cfg(protocol.Range{Min: 3, Max: 4}), cfg(protocol.Range{Min: 1, Max: 1}), nil, nil)
	var rejected *RejectedError
	var version *protocol.VersionError
	if !errors.As(o.iErr, &rejected) || rejected.Code != protocol.CodeVersion || rejected.Versions.Max != 1 ||
		!errors.As(o.rErr, &version) {
		t.Errorf("initiator %v, responder %v", o.iErr, o.rErr)
	}
	// Someone in between lowers the range of the initiator; both sides speak the lower version, yet notice.
	lower := edit(func(m *protocol.Hello) { m.Versions.Max = 1 })
	o = shake(cfg(protocol.Range{Min: 1, Max: 2}), cfg(protocol.Range{Min: 1, Max: 2}), lower, nil)
	if o.iErr == nil || o.rErr == nil {
		t.Errorf("downgrade went through: %+v", o)
	}
}

// edit changes the first message of the initiator.
func edit(f func(*protocol.Hello)) tamper {
	return func(n int, b []byte) []byte {
		if n != 0 {
			return b
		}
		m, err := protocol.Decode(b)
		if err != nil {
			panic(err)
		}
		f(m.(*protocol.Hello))
		if b, err = protocol.Encode(m); err != nil {
			panic(err)
		}
		return b
	}
}

func TestBadHello(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*protocol.Hello)
		code   protocol.Code
	}{
		"unknown suite":  {func(m *protocol.Hello) { m.Suites = []protocol.Suite{77} }, protocol.CodeUnsupported},
		"no X25519 key":  {func(m *protocol.Hello) { m.X25519 = [32]byte{} }, protocol.CodeProtocol},
		"weak X25519":    {func(m *protocol.Hello) { m.X25519 = [32]byte{1} }, protocol.CodeProtocol},
		"no ML-KEM key":  {func(m *protocol.Hello) { m.MLKEM = nil }, protocol.CodeProtocol},
		"bad ML-KEM key": {func(m *protocol.Hello) { m.MLKEM = bytes.Repeat([]byte{255}, len(m.MLKEM)) }, protocol.CodeProtocol},
	} {
		cfg := func() Config { return Config{Purpose: Link, Key: newKey(t)} }
		o := shake(cfg(), cfg(), edit(c.change), nil)
		var rejected *RejectedError
		if o.rErr == nil || !errors.As(o.iErr, &rejected) || rejected.Code != c.code {
			t.Errorf("%s: initiator %v, responder %v", name, o.iErr, o.rErr)
		}
	}
}

func TestCipherNoticesOrderAndStaysBroken(t *testing.T) {
	pair := func() (*Cipher, *Cipher) {
		a, err1 := newCipher(make([]byte, secretSize))
		b, err2 := newCipher(make([]byte, secretSize))
		if err := errors.Join(err1, err2); err != nil {
			t.Fatal(err)
		}
		return a, b
	}
	seal := func(c *Cipher) []byte {
		r, err := c.Seal(nil, []byte("x"))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	send, receive := pair()
	first, second := seal(send), seal(send)
	if _, err := receive.Open(nil, second); !errors.Is(err, ErrDecrypt) {
		t.Errorf("skipped record: %v", err)
	}
	if _, err := receive.Open(nil, first); !errors.Is(err, ErrDecrypt) {
		t.Errorf("record after a failure: %v", err)
	}
	send, receive = pair()
	first = seal(send)
	if _, err := receive.Open(nil, first); err != nil {
		t.Error(err)
	}
	if _, err := receive.Open(nil, first); !errors.Is(err, ErrDecrypt) {
		t.Errorf("repeated record: %v", err)
	}
}

// TestKeySchedule pins the derivation to values computed apart from this code.
func TestKeySchedule(t *testing.T) {
	s := newState(nil, Config{Purpose: Stream, Prologue: []byte("prologue")}, initiator)
	s.add([]byte("hello"))
	s.add([]byte("reply"))
	if err := s.agree(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)); err != nil {
		t.Fatal(err)
	}
	check := func(name string, got []byte, want string) {
		t.Helper()
		if hex.EncodeToString(got) != want {
			t.Errorf("%s is %x, want %s", name, got, want)
		}
	}
	open := func(name string, c *Cipher, record, want string) {
		t.Helper()
		b, err := hex.DecodeString(record)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := c.Open(nil, b); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	check("finished key", s.finished[initiator], "5f94625f6f628b764236cd3b1b7746e9d387dd5e12eb646ac3803164676c7ee5")
	open("first record of the responder", s.receive, "0bed185aad52e489912c69838a2d24dd27f6c61e", "auth")
	for _, part := range []string{"identity r", "signature r", "finished r", "identity i", "signature i", "finished i"} {
		s.add([]byte(part))
	}
	if err := s.ciphers("data"); err != nil {
		t.Fatal(err)
	}
	receive := *s.send
	seal := func() []byte {
		r, err := s.send.Seal(nil, []byte("data"))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := seal()
	check("second data record", seal(), "8c473c85d3d7bd880fe9f629fdc523b0d37cb477")
	if got, err := receive.Open(nil, first); err != nil || string(got) != "data" {
		t.Errorf("%q, %v", got, err)
	}
	s.send.counter, receive.counter = recordsPerKey-1, recordsPerKey-1
	last, next := seal(), seal()
	check("first record under the next key", next, "79d270a19889ac73abe28b3b45a8dec0587884f1")
	for _, r := range [][]byte{last, next} {
		if got, err := receive.Open(nil, r); err != nil || string(got) != "data" {
			t.Errorf("across the change of keys: %q, %v", got, err)
		}
	}
}
