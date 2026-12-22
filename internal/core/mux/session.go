// Package mux runs many streams over one link between a qrelay client and a server. Every stream has its own
// window, so a slow reader holds up its own stream and no other.
package mux

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Link carries whole frames in order. Read returns a frame that stays valid until the next Read. Read and Write
// are called from one goroutine each; Close unblocks both.
type Link interface {
	Read() ([]byte, error)
	Write(frame []byte) error
	Close() error
}

// Config sets the limits of one side. Zero values take the defaults.
type Config struct {
	Client       bool          // the side that opened the link
	MaxStreams   int           // streams the other side may have open at once
	Window       int           // bytes a stream buffers for a reader; at least protocol.InitialWindow
	PingInterval time.Duration // silence after which this side sends a sign of life
	Timeout      time.Duration // silence of the other side after which the link counts as dead; also the limit for one write
	Gate         Gate          // counts the streams to services, if it is not nil
	// Version is the protocol version of the link; zero means 1.
	Version protocol.Version
}

// Gate learns about every stream to a service. Enter may refuse one; Leave follows once for every other one.
// Neither may block.
type Gate interface {
	Enter() bool
	Leave()
}

// Defaults bound the buffers of one link to DefaultMaxStreams times DefaultWindow, 64 MiB.
const (
	DefaultMaxStreams   = 256
	DefaultWindow       = 256 << 10
	DefaultPingInterval = 20 * time.Second
	DefaultTimeout      = 60 * time.Second

	// closeGrace is how long Close tries to tell the other side why.
	closeGrace = 2 * time.Second
)

func (c Config) withDefaults() Config {
	if c.MaxStreams <= 0 {
		c.MaxStreams = DefaultMaxStreams
	}
	if c.Window <= 0 {
		c.Window = DefaultWindow
	}
	c.Window = max(c.Window, protocol.InitialWindow)
	if c.PingInterval <= 0 {
		c.PingInterval = DefaultPingInterval
	}
	if c.Timeout <= 0 {
		c.Timeout = DefaultTimeout
	}
	return c
}

// Error says why a stream or the whole session ended.
type Error struct {
	Code   protocol.Code
	Remote bool  // the other side ended it
	Link   bool  // the whole session ended, not only one stream
	Cause  error // set when the link itself failed
}

func (e *Error) Error() string {
	what, who := "stream", "this side"
	if e.Link {
		what = "connection"
	}
	if e.Remote {
		who = "the other side"
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s lost: %v", what, e.Cause)
	}
	return fmt.Sprintf("%s ended by %s: %s", what, who, e.Code)
}

func (e *Error) Unwrap() error { return e.Cause }

// ErrDraining is returned by Open once either side announced that the link takes no new streams.
var ErrDraining = errors.New("connection takes no new streams")

// Session is one side of a link.
type Session struct {
	link   Link
	cfg    Config
	accept chan *Stream
	data   chan []byte   // frames that keep the order of their stream; the writer takes them one by one
	wake   chan struct{} // tells the writer about urgent frames
	done   chan struct{}
	drain  chan struct{}

	opening sync.Mutex // keeps stream IDs ascending on the link

	mu        sync.Mutex
	streams   map[uint32]*Stream
	remote    int      // open streams of the other side
	urgent    [][]byte // frames that overtake data; bounded by maxUrgent
	pong      []byte   // latest answer to a ping
	nextID    uint32   // next stream of this side
	lastID    uint32   // highest stream the other side opened
	draining  bool     // either side sent FrameGoAway
	goAway    protocol.Code
	err       *Error
	closing   bool
	lastRead  time.Time
	lastWrite time.Time
	// writeSince is when the link took the frame it has not finished, zero in between.
	writeSince time.Time
}

// New starts a session on an authenticated link and takes ownership of it.
func New(link Link, cfg Config) *Session {
	cfg = cfg.withDefaults()
	now := time.Now()
	s := &Session{link: link, cfg: cfg, accept: make(chan *Stream, cfg.MaxStreams), data: make(chan []byte),
		wake: make(chan struct{}, 1), done: make(chan struct{}), drain: make(chan struct{}),
		streams: map[uint32]*Stream{}, nextID: 2, lastRead: now, lastWrite: now}
	if cfg.Client {
		s.nextID = 1
	}
	go s.readLoop()
	go s.writeLoop()
	go s.keepAlive()
	return s
}

// Open starts a stream. The first stream of a client is the control stream, and it is the only one. Open does
// not wait for the other side: a refusal shows as *Error on the stream.
func (s *Session) Open(kind protocol.StreamKind, body []byte) (*Stream, error) {
	s.opening.Lock()
	defer s.opening.Unlock()
	st, err := s.newLocal(kind)
	if err != nil {
		return nil, err
	}
	frame, err := protocol.AppendFrame(nil, protocol.Frame{Type: protocol.FrameOpen, Stream: st.id, Kind: kind, Payload: body})
	if err == nil {
		err = s.send(frame)
	}
	if err != nil {
		s.mu.Lock()
		s.remove(st)
		s.mu.Unlock()
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.widen(st)
	return st, nil
}

func (s *Session) newLocal(kind protocol.StreamKind) (*Stream, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.err != nil:
		return nil, s.err
	case s.draining || s.nextID > 1<<32-3:
		return nil, ErrDraining
	case !s.knows(kind):
		return nil, &Error{Code: protocol.CodeUnsupported}
	case (kind == protocol.KindControl) != (s.nextID == controlID):
		return nil, fmt.Errorf("the control stream comes first and only once")
	case !s.enter(kind):
		return nil, &Error{Code: protocol.CodeShutdown}
	}
	st := newStream(s, s.nextID, kind, nil)
	s.nextID += 2
	s.streams[st.id] = st
	return st, nil
}

// Accept returns the next stream the other side opened.
func (s *Session) Accept(ctx context.Context) (*Stream, error) {
	for {
		select {
		case st := <-s.accept:
			s.mu.Lock()
			gone := st.err != nil
			s.mu.Unlock()
			if gone {
				continue
			}
			return st, nil
		case <-s.done:
			return nil, s.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Done is closed when the session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// Draining is closed when either side announced that the link takes no new streams. Open streams go on.
func (s *Session) Draining() <-chan struct{} { return s.drain }

// Err returns why the session ended, or nil while it runs.
func (s *Session) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		return nil
	}
	return s.err
}

// GoAway announces that this side takes no new streams. Open streams go on until they end or Close is called.
func (s *Session) GoAway(code protocol.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.sendGoAway(code)
		s.startDrain()
	}
}

// Close ends the session and all streams and tells the other side why.
func (s *Session) Close(code protocol.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end(&Error{Code: code, Link: true})
}

func (s *Session) sendGoAway(code protocol.Code) {
	s.push(protocol.Frame{Type: protocol.FrameGoAway, Code: code, Last: s.lastID})
}

func (s *Session) startDrain() {
	if !s.draining {
		s.draining = true
		close(s.drain)
	}
}

// end stops everything once. A reason of this side goes out first, which the writer does before it closes the
// link; a link that does not take it any more is closed after closeGrace. The caller holds mu.
func (s *Session) end(e *Error) {
	if s.err != nil {
		return
	}
	if !e.Remote && e.Cause == nil {
		s.urgent = nil
		s.sendGoAway(e.Code)
		time.AfterFunc(closeGrace, func() { _ = s.link.Close() })
	} else {
		_ = s.link.Close()
	}
	s.err, s.closing = e, true
	s.startDrain()
	for _, st := range s.streams {
		st.fail(e)
		s.leave(st)
	}
	s.streams = map[uint32]*Stream{}
	close(s.done)
}

func (s *Session) lost(cause error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.goAway != 0 {
		s.end(&Error{Code: s.goAway, Remote: true, Link: true})
		return
	}
	s.end(&Error{Code: protocol.CodeInternal, Link: true, Cause: cause})
}

// remove forgets a stream. The caller holds mu.
func (s *Session) remove(st *Stream) {
	if s.streams[st.id] != st {
		return
	}
	delete(s.streams, st.id)
	s.leave(st)
	if !s.local(st.id) {
		s.remote--
	}
	if st.id != controlID {
		return
	}
	e := &Error{Code: protocol.CodeShutdown, Link: true}
	if s.goAway != 0 {
		e.Code, e.Remote = s.goAway, true
	}
	s.end(e)
}

// knows reports whether the link has streams of kind.
func (s *Session) knows(kind protocol.StreamKind) bool {
	return kind == protocol.KindControl || kind == protocol.KindTCP ||
		kind == protocol.KindCheck && s.cfg.Version >= protocol.CheckVersion
}

// enter asks the gate about a new stream of kind.
func (s *Session) enter(kind protocol.StreamKind) bool {
	return s.cfg.Gate == nil || kind == protocol.KindControl || s.cfg.Gate.Enter()
}

// leave tells the gate that the session forgets st.
func (s *Session) leave(st *Stream) {
	if s.cfg.Gate != nil && st.kind != protocol.KindControl {
		s.cfg.Gate.Leave()
	}
}

// local reports whether this side numbers the stream.
func (s *Session) local(id uint32) bool { return (id%2 == 1) == s.cfg.Client }
