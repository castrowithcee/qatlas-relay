package mux

import (
	"bytes"
	"errors"
	"io"
	"sync"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// controlID is the stream that carries the control messages. The link ends with it.
const controlID = 1

// Stream is one byte stream of a session. Read and Write may run at the same time.
type Stream struct {
	session *Session
	id      uint32
	kind    protocol.StreamKind
	body    []byte

	writing sync.Mutex // keeps concurrent writes whole and the end behind them

	// Guarded by session.mu; changed is signalled with it.
	changed   *sync.Cond
	buf       bytes.Buffer
	allowed   int // bytes the other side may still send
	held      int // bytes taken whose room is not free yet
	consumed  int // bytes whose room is free and that the other side does not know about
	credit    int // bytes this side may still send
	ended     bool
	otherDone bool
	err       *Error
	cut       chan struct{} // closed with err
}

func newStream(s *Session, id uint32, kind protocol.StreamKind, body []byte) *Stream {
	return &Stream{session: s, id: id, kind: kind, body: body, changed: sync.NewCond(&s.mu),
		allowed: protocol.InitialWindow, credit: protocol.InitialWindow, cut: make(chan struct{})}
}

// Kind says what the stream carries.
func (st *Stream) Kind() protocol.StreamKind { return st.kind }

// Body is what the other side sent along when it opened the stream.
func (st *Stream) Body() []byte { return st.body }

// Read returns io.EOF after the other side ended its direction, and *Error when the stream was cut.
func (st *Stream) Read(p []byte) (int, error) {
	n, err := st.take(p)
	st.giveBack(n)
	return n, err
}

// take reads like Read, but the bytes count against the window until giveBack.
func (st *Stream) take(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	s := st.session
	s.mu.Lock()
	defer s.mu.Unlock()
	for st.err == nil && st.buf.Len() == 0 && !st.otherDone {
		st.changed.Wait()
	}
	if st.err != nil {
		return 0, st.err
	}
	if st.buf.Len() == 0 {
		return 0, io.EOF
	}
	n, _ := st.buf.Read(p)
	st.held += n
	return n, nil
}

// giveBack frees the room of n bytes that take returned.
func (st *Stream) giveBack(n int) {
	s := st.session
	s.mu.Lock()
	defer s.mu.Unlock()
	st.held -= n
	st.consumed += n
	if !st.otherDone && st.consumed >= s.cfg.Window/2 {
		s.widen(st)
	}
}

// widen gives the other side everything the window has room for. The caller holds mu.
func (s *Session) widen(st *Stream) {
	more := s.cfg.Window - st.allowed - st.buf.Len() - st.held
	if more <= 0 || st.err != nil || st.otherDone {
		return
	}
	st.consumed = 0
	st.allowed += more
	s.push(protocol.Frame{Type: protocol.FrameWindow, Stream: st.id, Credit: uint32(more)})
}

// Write blocks while the other side has no room. It returns *Error when the stream was cut.
func (st *Stream) Write(p []byte) (int, error) {
	st.writing.Lock()
	defer st.writing.Unlock()
	sent := 0
	for sent < len(p) {
		n, err := st.reserve(len(p) - sent)
		if err != nil {
			return sent, err
		}
		frame, err := protocol.AppendFrame(make([]byte, 0, protocol.FrameHeader+n),
			protocol.Frame{Type: protocol.FrameData, Stream: st.id, Payload: p[sent : sent+n]})
		if err != nil {
			return sent, err
		}
		if err := st.session.send(frame); err != nil {
			return sent, err
		}
		sent += n
	}
	return sent, nil
}

// reserve waits for credit and takes up to want bytes of it, at most one frame.
func (st *Stream) reserve(want int) (int, error) {
	s := st.session
	s.mu.Lock()
	defer s.mu.Unlock()
	for st.err == nil && !st.ended && st.credit == 0 {
		st.changed.Wait()
	}
	if st.err != nil {
		return 0, st.err
	}
	if st.ended {
		return 0, io.ErrClosedPipe
	}
	n := min(want, st.credit, protocol.MaxFramePayload)
	st.credit -= n
	return n, nil
}

// CloseWrite ends this direction. The other one goes on.
func (st *Stream) CloseWrite() error {
	st.writing.Lock()
	defer st.writing.Unlock()
	s := st.session
	s.mu.Lock()
	err, ended := st.err, st.ended
	st.ended = true
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if ended {
		return nil
	}
	frame, frameErr := protocol.AppendFrame(nil, protocol.Frame{Type: protocol.FrameFin, Stream: st.id})
	if err := errors.Join(frameErr, s.send(frame)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st.finish()
	return nil
}

// finish forgets the stream once both directions ended. The caller holds mu.
func (st *Stream) finish() {
	if st.ended && st.otherDone && st.err == nil {
		st.session.remove(st)
	}
}

// Reset cuts the stream in both directions and tells the other side why. It does nothing on a finished stream.
func (st *Stream) Reset(code protocol.Code) {
	s := st.session
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams[st.id] != st {
		return
	}
	st.fail(&Error{Code: code})
	s.push(protocol.Frame{Type: protocol.FrameReset, Stream: st.id, Code: code})
	s.remove(st)
}

// Close cuts the stream unless both directions already ended.
func (st *Stream) Close() error {
	st.Reset(protocol.CodeCanceled)
	return nil
}

// fail ends the stream for local callers and drops what they did not read. The caller holds mu.
func (st *Stream) fail(e *Error) {
	if st.err == nil {
		st.err = e
		close(st.cut)
		st.buf = bytes.Buffer{}
		st.changed.Broadcast()
	}
}
