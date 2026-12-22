package server

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

const (
	// parts is into how many steps a second is cut: no wait is longer, so a changed speed holds soon and every
	// waiting stream moves on in small steps.
	parts = 20
	// catchUp is how far behind the schedule may fall and still be made up, so late timers cost no speed.
	catchUp = time.Second / parts
)

// meter holds what one person has running, and lets their bytes through at their speed.
type meter struct {
	speed   atomic.Int64  // 0 is no limit
	running int           // connections; guarded by Server.mu
	turn    chan struct{} // held by the one stream that waits for the schedule; the others queue in order
	next    time.Time     // when what went through is paid for; guarded by turn
	now     func() time.Time
	after   func(time.Duration) <-chan time.Time
}

func newMeter(now func() time.Time, after func(time.Duration) <-chan time.Time) *meter {
	return &meter{turn: make(chan struct{}, 1), now: now, after: after}
}

// Wait blocks until some of n bytes may go on and returns how many, or 0 when one of the two streams was cut.
func (m *meter) Wait(n int, one, other <-chan struct{}) int {
	if m.speed.Load() == 0 {
		return n
	}
	select {
	case m.turn <- struct{}{}:
	case <-one:
		return 0
	case <-other:
		return 0
	}
	defer func() { <-m.turn }()
	for {
		speed, now := m.speed.Load(), m.now()
		if speed == 0 {
			return n
		}
		if wait := m.next.Sub(now); wait > 0 {
			select {
			// A lower speed may have left a long way to go, a higher one a shorter one.
			case <-m.after(min(wait, time.Second/parts)):
				continue
			case <-one:
				return 0
			case <-other:
				return 0
			}
		}
		n = int(min(int64(n), max(speed/parts, 1)))
		if earliest := now.Add(-catchUp); m.next.Before(earliest) {
			m.next = earliest
		}
		m.next = m.next.Add(time.Duration(n) * time.Second / time.Duration(speed))
		return n
	}
}

// admit takes one of the connections of a person, with the meter that paces it, or says why not. The returned
// function gives the connection back.
func (s *Server) admit(ctx context.Context, member protocol.MemberID) (*meter, func(), protocol.Code) {
	// Without this a change could come between reading the limits and using them.
	s.limiting.Lock()
	defer s.limiting.Unlock()
	_, limits, err := s.limitsOf(ctx, member)
	if err != nil {
		return nil, nil, protocol.CodeInternal
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.meters[member]
	if m == nil {
		m = newMeter(s.now, s.after)
	}
	if limits.Connections > 0 && int64(m.running) >= limits.Connections {
		return nil, nil, protocol.CodeTooManyStreams
	}
	m.speed.Store(limits.Speed)
	m.running++
	s.meters[member] = m
	return m, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if m.running--; m.running == 0 {
			delete(s.meters, member)
		}
	}, 0
}

// repace gives the meters in use the speed that holds now. The caller holds s.limiting.
func (s *Server) repace(ctx context.Context) error {
	s.mu.Lock()
	meters := make(map[protocol.MemberID]*meter, len(s.meters))
	for id, m := range s.meters {
		meters[id] = m
	}
	s.mu.Unlock()
	for id, m := range meters {
		_, limits, err := s.limitsOf(ctx, id)
		if err != nil {
			return err
		}
		m.speed.Store(limits.Speed)
	}
	return nil
}
