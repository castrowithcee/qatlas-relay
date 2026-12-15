package mux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

var errCut = errors.New("link cut")

// memLink is one end of an in-memory link without any buffer, the hardest case for a session.
type memLink struct {
	in, out chan []byte
	closed  chan struct{}
	once    *sync.Once
}

func linkPair() (*memLink, *memLink) {
	a, b, closed, once := make(chan []byte), make(chan []byte), make(chan struct{}), new(sync.Once)
	return &memLink{a, b, closed, once}, &memLink{b, a, closed, once}
}

func (l *memLink) Read() ([]byte, error) {
	select {
	case b := <-l.in:
		return b, nil
	case <-l.closed:
		return nil, errCut
	}
}

func (l *memLink) Write(b []byte) error {
	select {
	case l.out <- bytes.Clone(b):
		return nil
	case <-l.closed:
		return errCut
	}
}

func (l *memLink) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

// within runs f and fails the test when it does not return in time.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	testwait.Until(t, 10*time.Second, what, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

// pair connects two sessions and opens the control stream.
func pair(t *testing.T, client, server Config) (*Session, *Session) {
	t.Helper()
	a, b := linkPair()
	client.Client = true
	c, s := New(a, client), New(b, server)
	t.Cleanup(func() { _, _ = a.Close(), b.Close() })
	open(t, c, s, protocol.KindControl)
	return c, s
}

func open(t *testing.T, from, to *Session, kind protocol.StreamKind) (*Stream, *Stream) {
	t.Helper()
	st, err := from.Open(kind, []byte("body"))
	if err != nil {
		t.Fatal(err)
	}
	return st, accept(t, to)
}

func accept(t *testing.T, s *Session) *Stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Scaled(10*time.Second))
	defer cancel()
	st, err := s.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func wantCode(t *testing.T, err error, code protocol.Code, remote, link bool) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Code != code || e.Remote != remote || e.Link != link {
		t.Fatalf("got %v (%+v), want code %v, remote %v, link %v", err, e, code, remote, link)
	}
}

func echo(st *Stream) {
	_, _ = io.Copy(st, st)
	_ = st.CloseWrite()
}

func roundTrip(st *Stream, data []byte) error {
	go func() {
		_, _ = st.Write(data)
		_ = st.CloseWrite()
	}()
	got, err := io.ReadAll(st)
	if err != nil || !bytes.Equal(got, data) {
		return fmt.Errorf("%d of %d bytes came back, err %v", len(got), len(data), err)
	}
	return nil
}

func payload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(rand.IntN(256))
	}
	return b
}

func TestManyStreams(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	const each = 50
	for _, side := range []struct{ from, to *Session }{{c, s}, {s, c}} {
		go func() {
			for {
				st, err := side.to.Accept(context.Background())
				if err != nil {
					return
				}
				go echo(st)
			}
		}()
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2*each)
	for _, from := range []*Session{c, s} {
		for i := range each {
			wg.Go(func() {
				st, err := from.Open(protocol.KindTCP, nil)
				if err == nil {
					err = roundTrip(st, payload(i*7001+1))
				}
				errs <- err
			})
		}
	}
	within(t, "all streams", wg.Wait)
	for range 2 * each {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	testwait.Until(t, 10*time.Second, "finished streams to be forgotten", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return len(c.streams) == 1 && c.remote == 0
	})
}

func TestSlowStreamHoldsUpNoOther(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	slow, slowPeer := open(t, c, s, protocol.KindTCP)
	data := payload(4 * DefaultWindow)
	written := make(chan error, 1)
	go func() {
		_, err := slow.Write(data)
		written <- errors.Join(err, slow.CloseWrite())
	}()
	testwait.Until(t, 10*time.Second, "the window to fill", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slowPeer.buf.Len() == DefaultWindow && slowPeer.allowed == 0
	})
	// Nobody reads the slow stream, yet another one moves many windows of data.
	fast, fastPeer := open(t, c, s, protocol.KindTCP)
	go echo(fastPeer)
	within(t, "the other stream", func() {
		if err := roundTrip(fast, payload(8*DefaultWindow)); err != nil {
			t.Error(err)
		}
	})
	select {
	case err := <-written:
		t.Fatalf("write went past the window, err %v", err)
	default:
	}
	within(t, "the slow stream", func() {
		if got, err := io.ReadAll(slowPeer); err != nil || !bytes.Equal(got, data) {
			t.Errorf("%d of %d bytes, err %v", len(got), len(data), err)
		}
		if err := <-written; err != nil {
			t.Error(err)
		}
	})
}

func TestHalfClose(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	a, b := open(t, c, s, protocol.KindTCP)
	if a.Kind() != protocol.KindTCP || b.Kind() != protocol.KindTCP || string(b.Body()) != "body" {
		t.Fatalf("kind %d, body %q", b.Kind(), b.Body())
	}
	within(t, "both directions", func() {
		_, _ = a.Write([]byte("question"))
		if err := errors.Join(a.CloseWrite(), a.CloseWrite()); err != nil {
			t.Error(err)
		}
		if got, err := io.ReadAll(b); err != nil || string(got) != "question" {
			t.Errorf("%q, %v", got, err)
		}
		if _, err := a.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("write after the end: %v", err)
		}
		_, _ = b.Write([]byte("answer"))
		_ = b.CloseWrite()
		_ = b.Close() // both directions ended, so this cuts nothing
		if got, err := io.ReadAll(a); err != nil || string(got) != "answer" {
			t.Errorf("%q, %v", got, err)
		}
	})
}

func TestResetEndsOneStream(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	cut, cutPeer := open(t, c, s, protocol.KindTCP)
	other, otherPeer := open(t, c, s, protocol.KindTCP)
	blocked := make(chan error, 1)
	go func() {
		_, err := cut.Write(payload(2 * DefaultWindow)) // fills the window and waits
		blocked <- err
	}()
	_, _ = io.ReadFull(cutPeer, make([]byte, 10))
	cutPeer.Reset(protocol.CodeUnreachable)
	within(t, "the writer to notice", func() { wantCode(t, <-blocked, protocol.CodeUnreachable, true, false) })
	_, err := cut.Read(make([]byte, 1))
	wantCode(t, err, protocol.CodeUnreachable, true, false)
	_, err = cutPeer.Read(make([]byte, 1))
	wantCode(t, err, protocol.CodeUnreachable, false, false)

	go echo(otherPeer)
	within(t, "the other stream", func() {
		if err := roundTrip(other, payload(DefaultWindow)); err != nil {
			t.Error(err)
		}
	})
	a, b := open(t, s, c, protocol.KindTCP)
	_ = a.Close()
	within(t, "the cancel", func() {
		_, err := b.Read(make([]byte, 1))
		wantCode(t, err, protocol.CodeCanceled, true, false)
	})
}

func TestStreamLimit(t *testing.T) {
	c, s := pair(t, Config{}, Config{MaxStreams: 3}) // the control stream is the first of them
	first, _ := open(t, c, s, protocol.KindTCP)
	open(t, c, s, protocol.KindTCP)
	over, err := c.Open(protocol.KindTCP, nil)
	if err != nil {
		t.Fatal(err)
	}
	within(t, "the refusal", func() {
		_, err := over.Read(make([]byte, 1))
		wantCode(t, err, protocol.CodeTooManyStreams, true, false)
	})
	_ = first.Close()
	testwait.Until(t, 10*time.Second, "the place to be free", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.remote == 2
	})
	a, b := open(t, c, s, protocol.KindTCP)
	go echo(b)
	within(t, "the stream in the free place", func() {
		if err := roundTrip(a, []byte("again")); err != nil {
			t.Error(err)
		}
	})
}

func TestOpenRules(t *testing.T) {
	c, _ := pair(t, Config{}, Config{})
	if _, err := c.Open(protocol.KindControl, nil); err == nil {
		t.Error("second control stream opened")
	}
	_, err := c.Open(protocol.KindUDP, nil)
	wantCode(t, err, protocol.CodeUnsupported, false, false)
}

// raw talks to a server session frame by frame.
func raw(t *testing.T, cfg Config) (*memLink, *Session) {
	t.Helper()
	a, b := linkPair()
	s := New(b, cfg)
	t.Cleanup(func() { _ = a.Close() })
	return a, s
}

func sendRaw(t *testing.T, l *memLink, frames ...protocol.Frame) {
	t.Helper()
	for _, f := range frames {
		b, err := protocol.AppendFrame(nil, f)
		if err != nil {
			t.Error(err)
			return
		}
		if l.Write(b) != nil {
			return // the session already gave up on the link
		}
	}
}

// expect reads frames until one of the wanted type comes.
func expect(t *testing.T, l *memLink, typ protocol.FrameType) protocol.Frame {
	t.Helper()
	var f protocol.Frame
	within(t, fmt.Sprintf("frame type %d", typ), func() {
		for f.Type != typ {
			b, err := l.Read()
			if err != nil {
				t.Error(err)
				return
			}
			f, _ = protocol.ParseFrame(b)
		}
	})
	return f
}

func TestBrokenPeerLosesTheLink(t *testing.T) {
	control := protocol.Frame{Type: protocol.FrameOpen, Stream: 1, Kind: protocol.KindControl}
	tcp := protocol.Frame{Type: protocol.FrameOpen, Stream: 3, Kind: protocol.KindTCP}
	data := func(id uint32, n int) protocol.Frame {
		return protocol.Frame{Type: protocol.FrameData, Stream: id, Payload: make([]byte, n)}
	}
	fin := protocol.Frame{Type: protocol.FrameFin, Stream: 3}
	overrun := []protocol.Frame{control, tcp}
	for range DefaultWindow/protocol.MaxFramePayload + 1 {
		overrun = append(overrun, data(3, protocol.MaxFramePayload))
	}
	window := protocol.Frame{Type: protocol.FrameWindow, Stream: 3, Credit: maxCredit}
	cases := map[string]struct {
		code   protocol.Code
		frames []protocol.Frame
	}{
		"service before control": {protocol.CodeProtocol, []protocol.Frame{{Type: protocol.FrameOpen, Stream: 1, Kind: protocol.KindTCP}}},
		"control twice":          {protocol.CodeProtocol, []protocol.Frame{control, {Type: protocol.FrameOpen, Stream: 3, Kind: protocol.KindControl}}},
		"number used twice":      {protocol.CodeProtocol, []protocol.Frame{control, tcp, tcp}},
		"number of this side":    {protocol.CodeProtocol, []protocol.Frame{control, {Type: protocol.FrameOpen, Stream: 2, Kind: protocol.KindTCP}}},
		"never opened":           {protocol.CodeProtocol, []protocol.Frame{control, data(9, 1)}},
		"never opened here":      {protocol.CodeProtocol, []protocol.Frame{control, data(2, 1)}},
		"data after the end":     {protocol.CodeProtocol, []protocol.Frame{control, tcp, fin, data(3, 1)}},
		"packet on a TCP stream": {protocol.CodeProtocol, []protocol.Frame{control, tcp, {Type: protocol.FrameDatagram, Stream: 3, Payload: []byte{1}}}},
		"more than the window":   {protocol.CodeFlowControl, overrun},
		"endless credit":         {protocol.CodeFlowControl, []protocol.Frame{control, tcp, window}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			l, s := raw(t, Config{})
			go sendRaw(t, l, c.frames...)
			if f := expect(t, l, protocol.FrameGoAway); f.Code != c.code {
				t.Errorf("told %v, want %v", f.Code, c.code)
			}
			wantCode(t, s.Err(), c.code, false, true)
		})
	}
	t.Run("garbage", func(t *testing.T) {
		l, _ := raw(t, Config{})
		go func() { _ = l.Write([]byte{99}) }()
		if f := expect(t, l, protocol.FrameGoAway); f.Code != protocol.CodeProtocol {
			t.Errorf("told %v", f.Code)
		}
	})
}

func TestUDPIsRefusedAndLateFramesAreIgnored(t *testing.T) {
	l, s := raw(t, Config{})
	go sendRaw(t, l, protocol.Frame{Type: protocol.FrameOpen, Stream: 1, Kind: protocol.KindControl},
		protocol.Frame{Type: protocol.FrameOpen, Stream: 3, Kind: protocol.KindUDP})
	if f := expect(t, l, protocol.FrameReset); f.Stream != 3 || f.Code != protocol.CodeUnsupported {
		t.Fatalf("%+v", f)
	}
	go sendRaw(t, l, protocol.Frame{Type: protocol.FrameDatagram, Stream: 3, Payload: []byte{1}},
		protocol.Frame{Type: protocol.FramePing, Token: 7})
	if f := expect(t, l, protocol.FramePong); f.Token != 7 || s.Err() != nil {
		t.Errorf("token %d, err %v", f.Token, s.Err())
	}
}

// TestPeerThatNeverReads floods a session with work while it takes no answer. The session must give up instead
// of collecting answers without end.
func TestPeerThatNeverReads(t *testing.T) {
	l, s := raw(t, Config{MaxStreams: 2})
	sendRaw(t, l, protocol.Frame{Type: protocol.FrameOpen, Stream: 1, Kind: protocol.KindControl})
	go func() {
		for id := uint32(3); s.Err() == nil; id += 2 {
			sendRaw(t, l, protocol.Frame{Type: protocol.FrameOpen, Stream: id, Kind: protocol.KindTCP},
				protocol.Frame{Type: protocol.FrameReset, Stream: id, Code: protocol.CodeCanceled},
				protocol.Frame{Type: protocol.FramePing})
		}
	}()
	within(t, "the session to give up", func() { <-s.Done() })
	wantCode(t, s.Err(), protocol.CodeProtocol, false, true)
	if n := len(s.accept); n > 2 {
		t.Errorf("%d streams wait", n)
	}
}

func TestGoAwayLetsStreamsFinish(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	a, b := open(t, c, s, protocol.KindTCP)
	s.GoAway(protocol.CodeShutdown)
	within(t, "the announcement", func() { <-c.Draining() })
	for _, side := range []*Session{c, s} {
		if _, err := side.Open(protocol.KindTCP, nil); !errors.Is(err, ErrDraining) {
			t.Errorf("open: %v", err)
		}
	}
	go echo(b)
	within(t, "the running stream", func() {
		if err := roundTrip(a, payload(2*DefaultWindow)); err != nil {
			t.Error(err)
		}
	})
	if c.Err() != nil || s.Err() != nil {
		t.Errorf("client %v, server %v", c.Err(), s.Err())
	}
}

func TestGoAwayEndsStreamsItDidNotTake(t *testing.T) {
	a, b := linkPair()
	c := New(a, Config{Client: true})
	t.Cleanup(func() { _ = b.Close() })
	opened := make(chan *Stream, 3)
	go func() {
		for _, kind := range []protocol.StreamKind{protocol.KindControl, protocol.KindTCP, protocol.KindTCP} {
			st, _ := c.Open(kind, nil)
			opened <- st
		}
	}()
	for range 3 {
		expect(t, b, protocol.FrameOpen)
	}
	go func() {
		sendRaw(t, b, protocol.Frame{Type: protocol.FrameGoAway, Code: protocol.CodeShutdown, Last: 3})
		for {
			if _, err := b.Read(); err != nil {
				return
			}
		}
	}()
	<-opened
	taken, missed := <-opened, <-opened
	within(t, "the missed stream to end", func() {
		_, err := missed.Read(make([]byte, 1))
		wantCode(t, err, protocol.CodeShutdown, true, false)
	})
	if _, err := taken.Write([]byte("x")); err != nil {
		t.Errorf("stream the other side took: %v", err)
	}
}

// brokenWriter fails every write while reads still deliver what the other side sent before it left.
type brokenWriter struct{ *memLink }

func (brokenWriter) Write([]byte) error { return errCut }

func TestFailedWriteDoesNotHideTheReason(t *testing.T) {
	a, b := linkPair()
	c := New(brokenWriter{a}, Config{Client: true})
	go func() { _, _ = c.Open(protocol.KindControl, nil) }()
	time.Sleep(testwait.Scaled(20 * time.Millisecond)) // lets the write fail first
	sendRaw(t, b, protocol.Frame{Type: protocol.FrameGoAway, Code: protocol.CodeRemoved})
	_ = b.Close()
	within(t, "the session to end", func() { <-c.Done() })
	wantCode(t, c.Err(), protocol.CodeRemoved, true, true)
}

// TestPeerThatOnlySends keeps the link alive with pings but never takes a frame.
func TestPeerThatOnlySends(t *testing.T) {
	ping := testwait.Scaled(50 * time.Millisecond)
	l, s := raw(t, Config{PingInterval: ping, Timeout: 4 * ping})
	go func() {
		for s.Err() == nil {
			sendRaw(t, l, protocol.Frame{Type: protocol.FramePing})
			time.Sleep(ping / 5)
		}
	}()
	within(t, "the stuck write to end the session", func() { <-s.Done() })
	wantCode(t, s.Err(), protocol.CodeTimeout, false, true)
}

// TestRefusedBeforeTheControlStream covers a server that turns a client away before it saw any stream.
func TestRefusedBeforeTheControlStream(t *testing.T) {
	a, b := linkPair()
	c := New(a, Config{Client: true})
	t.Cleanup(func() { _ = b.Close() })
	go func() { _, _ = c.Open(protocol.KindControl, nil) }()
	expect(t, b, protocol.FrameOpen)
	go sendRaw(t, b, protocol.Frame{Type: protocol.FrameGoAway, Code: protocol.CodeNotAdmitted})
	within(t, "the client to stop", func() { <-c.Done() })
	wantCode(t, c.Err(), protocol.CodeNotAdmitted, true, true)
}

func TestCloseTellsWhy(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	_, b := open(t, c, s, protocol.KindTCP)
	c.Close(protocol.CodeRemoved)
	within(t, "both sides to end", func() { <-c.Done(); <-s.Done() })
	wantCode(t, c.Err(), protocol.CodeRemoved, false, true)
	wantCode(t, s.Err(), protocol.CodeRemoved, true, true)
	_, err := b.Read(make([]byte, 1))
	wantCode(t, err, protocol.CodeRemoved, true, true)
	_, err = s.Accept(context.Background())
	wantCode(t, err, protocol.CodeRemoved, true, true)
	_, err = c.Open(protocol.KindTCP, nil)
	wantCode(t, err, protocol.CodeRemoved, false, true)
}

func TestControlStreamEndsTheLink(t *testing.T) {
	a, b := linkPair()
	c, s := New(a, Config{Client: true}), New(b, Config{})
	st, _ := open(t, c, s, protocol.KindControl)
	_ = st.Close()
	within(t, "both sides to end", func() { <-c.Done(); <-s.Done() })
}

func TestLostLinkCutsStreams(t *testing.T) {
	c, s := pair(t, Config{}, Config{})
	a, _ := open(t, c, s, protocol.KindTCP)
	_ = c.link.Close()
	within(t, "the reader to notice", func() {
		if _, err := a.Read(make([]byte, 1)); !errors.Is(err, errCut) {
			t.Errorf("%v", err)
		}
	})
}

func TestKeepAlive(t *testing.T) {
	ping := testwait.Scaled(50 * time.Millisecond)
	c, s := pair(t, Config{PingInterval: ping, Timeout: 20 * ping}, Config{PingInterval: ping, Timeout: 20 * ping})
	time.Sleep(30 * ping)
	if c.Err() != nil || s.Err() != nil {
		t.Errorf("idle link ended: client %v, server %v", c.Err(), s.Err())
	}
	l, silent := raw(t, Config{PingInterval: ping, Timeout: 4 * ping})
	expect(t, l, protocol.FramePing)
	within(t, "the silent side to count as dead", func() { <-silent.Done() })
	wantCode(t, silent.Err(), protocol.CodeTimeout, false, true)
}

// counter is a gate that counts the streams it let in and refuses them while closed.
type counter struct {
	mu     sync.Mutex
	open   int
	closed bool
}

func (c *counter) Enter() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.open++
	}
	return !c.closed
}

func (c *counter) Leave() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open--
}

func (c *counter) set(closed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = closed
}

func (c *counter) wait(t *testing.T, want int) {
	t.Helper()
	testwait.Until(t, 10*time.Second, fmt.Sprintf("%d open streams", want), func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.open == want
	})
}

func TestGateCountsTheStreamsToServices(t *testing.T) {
	here, there := &counter{}, &counter{}
	c, s := pair(t, Config{Gate: here}, Config{Gate: there})
	here.wait(t, 0) // the control stream does not count
	a, b := open(t, c, s, protocol.KindTCP)
	open(t, s, c, protocol.KindTCP)
	here.wait(t, 2)
	there.wait(t, 2)
	if err := errors.Join(a.CloseWrite(), b.CloseWrite()); err != nil {
		t.Fatal(err)
	}
	here.wait(t, 1)
	there.wait(t, 1)

	there.set(true)
	refused, err := c.Open(protocol.KindTCP, nil)
	if err != nil {
		t.Fatal(err)
	}
	var e *Error
	if _, err := refused.Read(make([]byte, 1)); !errors.As(err, &e) || e.Code != protocol.CodeShutdown {
		t.Fatalf("got %v, want the refusal of the gate", err)
	}
	if _, err := s.Open(protocol.KindTCP, nil); !errors.As(err, &e) || e.Code != protocol.CodeShutdown {
		t.Fatalf("got %v, want the refusal of the own gate", err)
	}
	here.wait(t, 1)
	there.wait(t, 1)

	c.Close(protocol.CodeShutdown)
	here.wait(t, 0)
	there.wait(t, 0)
}
