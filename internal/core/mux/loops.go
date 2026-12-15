package mux

import (
	"bytes"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// maxCredit bounds what the other side can allow, so adding it up never overflows.
const maxCredit = 1 << 30

// maxUrgent bounds the frames that wait for a side that sends but does not read.
func (s *Session) maxUrgent() int { return 64 + 4*s.cfg.MaxStreams }

// push queues a frame that overtakes data. It never blocks, because the read loop uses it. The caller holds mu.
func (s *Session) push(f protocol.Frame) {
	if s.closing {
		return
	}
	if f.Code == 0 && (f.Type == protocol.FrameReset || f.Type == protocol.FrameGoAway) {
		f.Code = protocol.CodeInternal
	}
	frame, err := protocol.AppendFrame(nil, f)
	if err != nil {
		s.end(&Error{Code: protocol.CodeInternal, Link: true, Cause: err})
		return
	}
	if f.Type == protocol.FramePong {
		s.pong = frame
	} else {
		s.urgent = append(s.urgent, frame)
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	if len(s.urgent) > s.maxUrgent() {
		s.end(&Error{Code: protocol.CodeProtocol, Link: true})
	}
}

// send hands a frame to the writer in the order of its stream.
func (s *Session) send(frame []byte) error {
	select {
	case s.data <- frame:
		return nil
	case <-s.done:
		return s.Err()
	}
}

// takeUrgent returns the frames that go first and whether the session is over after them.
func (s *Session) takeUrgent() (frames [][]byte, last bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	frames, s.urgent = s.urgent, nil
	if s.pong != nil {
		frames, s.pong = append(frames, s.pong), nil
	}
	return frames, s.closing
}

func (s *Session) writeLoop() {
	for {
		frames, last := s.takeUrgent()
		for _, f := range frames {
			if !s.write(f) {
				return
			}
		}
		if last {
			_ = s.link.Close()
			return
		}
		select {
		case f := <-s.data:
			if !s.write(f) {
				return
			}
		case <-s.wake:
		case <-s.done:
		}
	}
}

func (s *Session) write(frame []byte) bool {
	s.mu.Lock()
	s.writeSince = time.Now()
	s.mu.Unlock()
	err := s.link.Write(frame)
	s.mu.Lock()
	s.writeSince, s.lastWrite = time.Time{}, time.Now()
	s.mu.Unlock()
	if err != nil {
		// The other side may have said why it left; the read loop gets the time to find that out.
		time.AfterFunc(closeGrace, func() { s.lost(err) })
		return false
	}
	return true
}

func (s *Session) keepAlive() {
	tick := time.NewTicker(min(s.cfg.PingInterval, s.cfg.Timeout) / 4)
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return
		case now := <-tick.C:
			s.mu.Lock()
			stuck := !s.writeSince.IsZero() && now.Sub(s.writeSince) > s.cfg.Timeout
			if stuck || now.Sub(s.lastRead) > s.cfg.Timeout {
				s.end(&Error{Code: protocol.CodeTimeout, Link: true})
			} else if now.Sub(s.lastWrite) > s.cfg.PingInterval {
				s.lastWrite = now
				s.push(protocol.Frame{Type: protocol.FramePing})
			}
			s.mu.Unlock()
		}
	}
}

func (s *Session) readLoop() {
	for {
		data, err := s.link.Read()
		if err != nil {
			s.lost(err)
			return
		}
		f, err := protocol.ParseFrame(data)
		s.mu.Lock()
		s.lastRead = time.Now()
		code := protocol.CodeProtocol
		if err == nil {
			code = s.handle(f)
		}
		if code != 0 {
			s.end(&Error{Code: code, Link: true})
		}
		over := s.err != nil
		s.mu.Unlock()
		if over {
			return
		}
	}
}

// handle applies one frame and returns a code when the other side broke the contract. It never blocks, so no
// stream holds up another. The caller holds mu.
func (s *Session) handle(f protocol.Frame) protocol.Code {
	switch f.Type {
	case protocol.FramePing:
		s.push(protocol.Frame{Type: protocol.FramePong, Token: f.Token})
		return 0
	case protocol.FramePong:
		return 0
	case protocol.FrameGoAway:
		s.handleGoAway(f)
		return 0
	case protocol.FrameOpen:
		return s.handleOpen(f)
	}
	st := s.streams[f.Stream]
	if st == nil {
		if s.local(f.Stream) && f.Stream >= s.nextID || !s.local(f.Stream) && f.Stream > s.lastID {
			return protocol.CodeProtocol // never opened
		}
		return 0 // already over; the frame was on its way
	}
	return st.handle(f)
}

func (st *Stream) handle(f protocol.Frame) protocol.Code {
	switch f.Type {
	case protocol.FrameData:
		if st.otherDone {
			return protocol.CodeProtocol
		}
		if len(f.Payload) > st.allowed {
			return protocol.CodeFlowControl
		}
		st.allowed -= len(f.Payload)
		st.buf.Write(f.Payload)
	case protocol.FrameWindow:
		if uint64(st.credit)+uint64(f.Credit) > maxCredit {
			return protocol.CodeFlowControl
		}
		st.credit += int(f.Credit)
	case protocol.FrameFin:
		if st.otherDone {
			return protocol.CodeProtocol
		}
		st.otherDone = true
		st.finish()
	case protocol.FrameReset:
		st.fail(&Error{Code: f.Code, Remote: true})
		st.session.remove(st)
	default:
		return protocol.CodeProtocol // datagrams need a stream kind that is not switched on
	}
	st.changed.Broadcast()
	return 0
}

func (s *Session) handleOpen(f protocol.Frame) protocol.Code {
	if s.local(f.Stream) || f.Stream <= s.lastID || (f.Kind == protocol.KindControl) != (f.Stream == controlID) {
		return protocol.CodeProtocol
	}
	s.lastID = f.Stream
	refuse := protocol.Code(0)
	switch {
	case f.Kind != protocol.KindControl && f.Kind != protocol.KindTCP:
		refuse = protocol.CodeUnsupported
	case s.draining:
		refuse = protocol.CodeShutdown
	case s.remote >= s.cfg.MaxStreams || len(s.accept) == cap(s.accept):
		refuse = protocol.CodeTooManyStreams
	case !s.enter(f.Kind):
		refuse = protocol.CodeShutdown
	}
	if refuse != 0 {
		s.push(protocol.Frame{Type: protocol.FrameReset, Stream: f.Stream, Code: refuse})
		return 0
	}
	st := newStream(s, f.Stream, f.Kind, bytes.Clone(f.Payload))
	s.streams[st.id] = st
	s.remote++
	s.accept <- st // has room: only this goroutine fills it
	s.widen(st)
	return 0
}

func (s *Session) handleGoAway(f protocol.Frame) {
	s.goAway = f.Code
	s.startDrain()
	for id, st := range s.streams {
		if s.local(id) && id > f.Last {
			st.fail(&Error{Code: f.Code, Remote: true})
			s.remove(st)
		}
	}
}
