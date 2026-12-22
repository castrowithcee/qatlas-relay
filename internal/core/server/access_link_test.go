package server

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

const wait = 20 * time.Second

// caller is a client on a real connection that keeps every message it gets.
type caller struct {
	*link.Control
	t       *testing.T
	stream  *mux.Stream
	session *mux.Session

	mu  sync.Mutex
	got []protocol.Message
	err error
}

// serve makes c reachable and returns its address.
func (c *circle) serve() string {
	srv := httptest.NewServer(c.Server)
	c.t.Cleanup(srv.Close)
	return srv.URL
}

// call logs in with key and returns once the server has told everything.
func (c *circle) call(address string, key protocol.PrivateKey, versions protocol.Range) *caller {
	c.t.Helper()
	conn, res, err := link.Dial(c.t.Context(), address, http.DefaultTransport,
		handshake.Config{Key: key, Intent: protocol.IntentLogin, Release: "v0.1.0", Versions: versions})
	if err != nil {
		c.t.Fatal(err)
	}
	session := mux.New(conn, mux.Config{Client: true})
	c.t.Cleanup(func() { session.Close(protocol.CodeShutdown); <-conn.Closed() })
	stream, err := session.Open(protocol.KindControl, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	out := &caller{Control: link.NewControl(stream), t: c.t, stream: stream, session: session}
	out.Version = res.Version
	go func() {
		for {
			m, err := out.Read()
			out.mu.Lock()
			if err != nil {
				out.err = err
				out.mu.Unlock()
				return
			}
			out.got = append(out.got, m)
			out.mu.Unlock()
		}
	}()
	out.gets("the whole state", func(m protocol.Message) bool { return m.Type() == protocol.TypeSynced })
	return out
}

func (c *caller) has(match func(protocol.Message) bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.ContainsFunc(c.got, match)
}

func (c *caller) gets(what string, match func(protocol.Message) bool) {
	c.t.Helper()
	testwait.Until(c.t, wait, what, func() bool { return c.has(match) })
}

// sends sends a request with the number 1 and waits for its answer, 0 for yes. It forgets what came before.
func (c *caller) sends(m protocol.Message) (code protocol.Code) {
	c.t.Helper()
	c.mu.Lock()
	c.got = nil
	c.mu.Unlock()
	if err := c.Write(m); err != nil {
		c.t.Fatal(err)
	}
	c.gets("an answer", func(m protocol.Message) bool {
		switch m := m.(type) {
		case *protocol.OK:
			return true
		case *protocol.Failed:
			code = m.Code
			return true
		}
		return false
	})
	return code
}

func inState(id protocol.AccessID, want protocol.AccessState) func(protocol.Message) bool {
	return func(m protocol.Message) bool {
		seen, ok := m.(*protocol.AccessSeen)
		return ok && seen.Access == id && seen.State == want
	}
}

func is(want protocol.Message) func(protocol.Message) bool {
	return func(m protocol.Message) bool {
		a, _ := protocol.Encode(m)
		b, _ := protocol.Encode(want)
		return bytes.Equal(a, b)
	}
}

// An access request reaches every machine of both sides at once, and those that connect later as well.
func TestAccessRequestReachesEveryMachine(t *testing.T) {
	c := newCircle(t)
	address, both := c.serve(), protocol.Supported
	ada, adaToo := c.call(address, c.ada, both), c.call(address, c.another(c.ada, true), both)
	bob := c.call(address, c.bob, both)
	m := newAsk(c.bob.Public().Member(), c.ada.Public().Member(), "ssh")
	if code := ada.sends(m); code != 0 {
		t.Fatal(code)
	}
	open := inState(m.Access, protocol.AccessOpen)
	for _, p := range []*caller{ada, adaToo, bob} {
		p.gets("the open request", open)
	}
	bob.session.Close(protocol.CodeShutdown)
	bobLater := c.call(address, c.bob, both)
	bobToo := c.call(address, c.another(c.bob, true), both)
	if !bobLater.has(open) || !bobToo.has(open) {
		t.Fatal("a later connection does not show the open request")
	}

	c.apart()
	if code := bobToo.sends(&protocol.AccessEnd{Request: 1, Access: m.Access, State: protocol.AccessDeclined}); code != 0 {
		t.Fatal(code)
	}
	declined := inState(m.Access, protocol.AccessDeclined)
	for _, p := range []*caller{ada, adaToo, bobLater, bobToo} {
		p.gets("the answer", declined)
	}
	ada.gets("Bob to go", is(&protocol.MemberGone{Member: c.bob.Public().Member()}))
	bobLater.gets("Ada to go", is(&protocol.MemberGone{Member: c.ada.Public().Member()}))
	if later := c.call(address, c.ada, both); !later.has(declined) {
		t.Error("a later connection does not show the result")
	}
	c.remove("Bob")
	adaToo.gets("the request to go", is(&protocol.AccessGone{Access: m.Access}))
}

// What only time changes reaches connected clients too.
func TestConnectedClientsLearnOfTheExpiry(t *testing.T) {
	c := newCircle(t)
	id := c.mustAsk(c.ada, c.bob, c.ada)
	ada := c.call(c.serve(), c.ada, protocol.Supported)
	c.pass(accessLifetime)
	if err := c.refreshAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
	ada.gets("the expiry", inState(id, protocol.AccessExpired))
	c.pass(accessKept)
	if err := c.refreshAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
	ada.gets("the request to go", is(&protocol.AccessGone{Access: id}))
}

// Releases with and without access requests work together, and only two that both have them use them.
func TestAccessNeedsVersion2OnBothSides(t *testing.T) {
	for _, r := range []struct {
		server, client protocol.Range
		want           protocol.Version
	}{
		{protocol.Range{Min: 1, Max: 1}, protocol.Range{Min: 1, Max: 2}, 1},
		{protocol.Range{Min: 1, Max: 2}, protocol.Range{Min: 1, Max: 1}, 1},
		{protocol.Range{Min: 1, Max: 2}, protocol.Range{Min: 1, Max: 2}, 2},
	} {
		c := newCircle(t)
		c.Versions = r.server
		id := c.mustAsk(c.ada, c.bob, c.ada)
		bob := c.call(c.serve(), c.bob, r.client)
		if bob.Version != r.want || bob.has(inState(id, protocol.AccessOpen)) != (r.want == 2) {
			t.Errorf("server %v, client %v: version %d, got %+v", r.server, r.client, bob.Version, bob.got)
		}
		end := &protocol.AccessEnd{Request: 1, Access: id, State: protocol.AccessDeclined}
		if r.want == 2 {
			if code := bob.sends(end); code != 0 {
				t.Errorf("got %v", code)
			}
			continue
		}
		if err := bob.Write(end); err == nil {
			t.Error("version 1 carries an access request")
		}
		// A client that sends it nevertheless is refused and stays connected.
		bob.Version = 2
		if code := bob.sends(end); code != protocol.CodeUnsupported {
			t.Errorf("got %v", code)
		}
		if code := bob.sends(&protocol.Services{Request: 1}); code != 0 {
			t.Errorf("another request afterwards: %v", code)
		}
	}
}

// The server passes on no text that could do something to a terminal.
func TestServerRefusesUnprintableAccessText(t *testing.T) {
	c := newCircle(t)
	address := c.serve()
	for _, text := range []string{"Backups", "ssh"} {
		ada := c.call(address, c.ada, protocol.Supported)
		b, err := protocol.Encode(newAsk(c.bob.Public().Member(), c.ada.Public().Member(), "ssh"))
		if err != nil {
			t.Fatal(err)
		}
		at := bytes.LastIndex(b, []byte(text))
		b[at] = 0x1b
		if _, err := ada.stream.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)); err != nil {
			t.Fatal(err)
		}
		<-ada.session.Done()
		var ended *mux.Error
		if err := ada.session.Err(); !errors.As(err, &ended) || ended.Code != protocol.CodeProtocol {
			t.Errorf("%s: %v", text, err)
		}
	}
	if n := c.count("access_requests"); n != 0 {
		t.Errorf("%d requests are kept", n)
	}
}
