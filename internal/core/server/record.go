package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// tendInterval is how often expired entries are deleted and a failed write is tried again.
	tendInterval = time.Minute
	// maxUnwritten bounds the ended connections that wait for a database that fails.
	maxUnwritten = 10000
)

// historian records the ended connections. They wait in memory, so no connection waits for the database.
type historian struct {
	write sync.Mutex // held by whoever changes the history or its setting
	now   func() time.Time
	wake  chan struct{} // holds an entry while something waits

	// Guarded by Server.mu.
	on                       bool
	days                     int
	pending                  []PastConnection
	lost                     int // connections that no longer wait, because too many did
	writeFailed, purgeFailed error
}

func newHistorian() historian {
	return historian{now: time.Now, wake: make(chan struct{}, 1), days: DefaultHistoryDays}
}

// HistoryState says whether the history is on and what is wrong with it.
func (s *Server) HistoryState() HistoryState {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := &s.history
	out := HistoryState{Enabled: h.on, Days: h.days}
	switch {
	case h.writeFailed != nil:
		out.Problem = fmt.Sprintf("the history of connections cannot be written: %v", h.writeFailed)
	case h.lost > 0:
		out.Problem = fmt.Sprintf("%d connections are missing from the history, because it could not be written", h.lost)
	case h.purgeFailed != nil:
		out.Problem = fmt.Sprintf("expired entries of the history cannot be deleted: %v", h.purgeFailed)
	}
	return out
}

// announcedHistory is what the clients are told: the days an entry is kept, or 0 while the history is off.
func (s *Server) announcedHistory() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.history.on {
		return 0
	}
	return uint32(s.history.days)
}

// expiry is the time of the oldest end that an entry may have, in seconds since 1970.
func (s *Server) expiry(days int) int64 {
	return s.history.now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
}

// applyHistory takes over a setting. The connections that run when the history comes on count from then, and those
// that run when it goes off are not recorded.
func (s *Server) applyHistory(on bool, days int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.history.on
	s.history.on, s.history.days = on, days
	for f := range s.flows {
		switch {
		case !on:
			f.recorded = mark{}
		case !was:
			f.recorded = mark{at: s.history.now(), sent: f.count.Sent.Load(), received: f.count.Received.Load()}
		}
	}
}

// begun notes where the record of a new connection starts. s.mu is held.
func (s *Server) begun(f *flow) {
	if s.history.on {
		f.recorded = mark{at: s.history.now()}
	}
}

// ended queues the record of a connection that is over. s.mu is held.
func (s *Server) ended(f *flow) {
	from := f.recorded
	if from.at.IsZero() {
		return
	}
	s.history.pending = append(s.history.pending, PastConnection{From: f.from, To: f.to, Service: f.service,
		Started: from.at, Ended: s.history.now(),
		SentBytes: f.count.Sent.Load() - from.sent, ReceivedBytes: f.count.Received.Load() - from.received})
	s.boundPending()
	select {
	case s.history.wake <- struct{}{}:
	default:
	}
}

// boundPending drops the oldest records beyond maxUnwritten. s.mu is held.
func (s *Server) boundPending() {
	if over := len(s.history.pending) - maxUnwritten; over > 0 {
		s.history.pending, s.history.lost = s.history.pending[over:], s.history.lost+over
	}
}

func (s *Server) takePending() []PastConnection {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.history.pending
	s.history.pending = nil
	return out
}

// flushHistory writes the records that wait. After a failure they wait for the next try.
func (s *Server) flushHistory(ctx context.Context) {
	s.history.write.Lock()
	defer s.history.write.Unlock()
	batch := s.takePending()
	if len(batch) == 0 {
		return
	}
	// A caller that gives up must not cost the records.
	ctx = context.WithoutCancel(ctx)
	err := s.store.Write(ctx, func(tx state.Tx) error {
		for _, e := range batch {
			_, err := tx.ExecContext(ctx, `INSERT INTO history (from_person, from_person_name, from_machine, from_machine_name,
				to_person, to_person_name, to_machine, to_machine_name, service, started, ended, sent, received)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				e.From.PersonID[:], e.From.Person, e.From.MachineID[:], e.From.Machine,
				e.To.PersonID[:], e.To.Person, e.To.MachineID[:], e.To.Machine,
				e.Service, e.Started.Unix(), e.Ended.Unix(), e.SentBytes, e.ReceivedBytes)
			if err != nil {
				return err
			}
		}
		return nil
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.writeFailed = err
	if err != nil {
		s.history.pending = append(batch, s.history.pending...)
		s.boundPending()
	}
}

// purgeHistory deletes the expired entries, also while the history is off.
func (s *Server) purgeHistory(ctx context.Context) {
	s.history.write.Lock()
	defer s.history.write.Unlock()
	err := s.store.Write(ctx, func(tx state.Tx) error {
		var days int
		err := tx.QueryRowContext(ctx, "SELECT history_days FROM server").Scan(&days)
		if err == nil {
			_, err = tx.ExecContext(ctx, "DELETE FROM history WHERE ended < ?", s.expiry(days))
		}
		return err
	})
	if errors.Is(err, context.Canceled) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.purgeFailed = err
}

// loadHistory takes over the setting in the database.
func (s *Server) loadHistory(ctx context.Context) error {
	s.history.write.Lock()
	defer s.history.write.Unlock()
	var on bool
	var days int
	err := s.store.SQL().QueryRowContext(ctx, "SELECT history, history_days FROM server").Scan(&on, &days)
	if err == nil {
		s.applyHistory(on, days)
	}
	return err
}

// keepHistory records and expires until ctx ends. The returned function waits for that and writes what still waits.
func (s *Server) keepHistory(ctx context.Context) (func(), error) {
	if err := s.loadHistory(context.WithoutCancel(ctx)); err != nil {
		return nil, fmt.Errorf("read the setting of the history: %w", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(tendInterval)
		defer tick.Stop()
		s.purgeHistory(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.history.wake:
			case <-tick.C:
				s.purgeHistory(ctx)
			}
			s.flushHistory(ctx)
		}
	}()
	return func() {
		<-done
		s.flushHistory(ctx)
	}, nil
}
