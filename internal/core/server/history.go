package server

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// The bounds of a history: how long it is kept unless the operator says otherwise, and how many entries one read
// returns. The most keeps the answer within a message of the local channel.
const (
	DefaultHistoryDays  = 30
	DefaultHistoryLimit = 100
	MaxHistoryLimit     = 1000
)

// HistoryState says whether the server keeps a history of connections.
type HistoryState struct {
	Enabled bool `json:"enabled"`
	Days    int  `json:"days"` // how long an entry is kept, also while the history is off
	// Problem says why entries are missing or were not deleted, and is empty while all is well.
	Problem string `json:"problem,omitempty"`
}

// HistoryChange says what changes about the history. A nil field stays.
type HistoryChange struct {
	Enabled *bool `json:"enabled,omitempty"`
	Days    *int  `json:"days,omitempty"`
}

// PastConnection is an ended connection. Sent went to the service and received came from it, both in encrypted bytes.
type PastConnection struct {
	From          Party     `json:"from"`
	To            Party     `json:"to"`
	Service       string    `json:"service"`
	Started       time.Time `json:"started"`
	Ended         time.Time `json:"ended"`
	SentBytes     int64     `json:"sent_bytes"`
	ReceivedBytes int64     `json:"received_bytes"`
}

// HistoryFilter narrows a read of the history. Its zero value reads the newest entries.
type HistoryFilter struct {
	// Person is the name or the security code of a person on either side, removed ones included.
	Person string `json:"person,omitempty"`
	// Since and Until keep the connections that were open at some time between them. A zero time is no bound.
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
	Limit int       `json:"limit,omitempty"` // 0 for DefaultHistoryLimit
}

// HistoryPage is what a read of the history returns, the connections that ended last first.
type HistoryPage struct {
	State   HistoryState     `json:"state"`
	Entries []PastConnection `json:"entries"`
	More    bool             `json:"more"` // older entries match as well
}

// ParseHistoryTime reads a bound of a filter: a day such as 2006-01-02 in local time, which as the end of a range
// includes that day, or a time in RFC 3339. An empty text is no bound.
func ParseHistoryTime(text string, end bool) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	if day, err := time.ParseInLocation(time.DateOnly, text, time.Local); err == nil {
		if end {
			day = day.AddDate(0, 0, 1).Add(-time.Second)
		}
		return day, nil
	}
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, &core.Error{Code: output.CodeUsage, Message: fmt.Sprintf("%q is no day and no time", text),
			NextStep: "Write it like 2006-01-02 or 2006-01-02T15:04:05Z."}
	}
	return t, nil
}

// History reads the entries that match the filter and have not expired.
func (s *Server) History(ctx context.Context, f HistoryFilter) (HistoryPage, error) {
	s.flushHistory(ctx)
	page := HistoryPage{State: s.HistoryState(), Entries: []PastConnection{}}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	limit = min(limit, MaxHistoryLimit)
	where, args := "ended >= ?", []any{s.expiry(page.State.Days)}
	if !f.Since.IsZero() {
		where, args = where+" AND ended >= ?", append(args, f.Since.Unix())
	}
	if !f.Until.IsZero() {
		where, args = where+" AND started <= ?", append(args, f.Until.Unix())
	}
	if f.Person != "" {
		ids, err := s.personsInHistory(ctx, f.Person)
		if err != nil || len(ids) == 0 {
			return page, err
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		where += " AND (from_person IN (" + marks + ") OR to_person IN (" + marks + "))"
		args = append(append(args, ids...), ids...)
	}
	rows, err := s.store.SQL().QueryContext(ctx, `SELECT from_person, from_person_name, from_machine, from_machine_name,
		to_person, to_person_name, to_machine, to_machine_name, service, started, ended, sent, received FROM history
		WHERE `+where+` ORDER BY ended DESC, rowid DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scanPast(rows)
		if err != nil {
			return page, err
		}
		page.Entries = append(page.Entries, e)
	}
	if len(page.Entries) > limit {
		page.Entries, page.More = page.Entries[:limit], true
	}
	return page, rows.Err()
}

func scanPast(rows *sql.Rows) (PastConnection, error) {
	var e PastConnection
	var fromPerson, fromMachine, toPerson, toMachine []byte
	var started, ended int64
	err := rows.Scan(&fromPerson, &e.From.Person, &fromMachine, &e.From.Machine, &toPerson, &e.To.Person, &toMachine,
		&e.To.Machine, &e.Service, &started, &ended, &e.SentBytes, &e.ReceivedBytes)
	for _, p := range []struct {
		party           *Party
		person, machine []byte
	}{{&e.From, fromPerson, fromMachine}, {&e.To, toPerson, toMachine}} {
		copy(p.party.PersonID[:], p.person)
		copy(p.party.MachineID[:], p.machine)
		p.party.PersonCode, p.party.MachineCode = p.party.PersonID.SecurityCode(), p.party.MachineID.SecurityCode()
	}
	e.Started, e.Ended = time.Unix(started, 0).UTC(), time.Unix(ended, 0).UTC()
	return e, err
}

// personsInHistory returns the IDs of the persons that are or were known as name, or have it as their security code.
func (s *Server) personsInHistory(ctx context.Context, name string) ([]any, error) {
	rows, err := s.store.SQL().QueryContext(ctx, `SELECT from_person, from_person_name FROM history
		UNION SELECT to_person, to_person_name FROM history UNION SELECT id, name FROM members`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []any
	seen := map[protocol.MemberID]bool{}
	for rows.Next() {
		var b []byte
		var known string
		if err := rows.Scan(&b, &known); err != nil {
			return nil, err
		}
		var id protocol.MemberID
		copy(id[:], b)
		if !seen[id] && (known == name || protocol.SameCode(id.SecurityCode(), name)) {
			seen[id] = true
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

// SetHistory switches the history on or off and sets how long it is kept. What that makes expire is deleted at once,
// and every connected client learns about the change.
func (s *Server) SetHistory(ctx context.Context, c HistoryChange) (HistoryState, error) {
	if c.Days != nil && (*c.Days < 1 || *c.Days > protocol.MaxHistoryDays) {
		return HistoryState{}, &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("a history is kept for 1 to %d days", protocol.MaxHistoryDays),
			NextStep: "Use a number of days in this range."}
	}
	s.history.write.Lock()
	defer s.history.write.Unlock()
	var on bool
	var days int
	err := s.store.Write(ctx, func(tx state.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT history, history_days FROM server").Scan(&on, &days); err != nil {
			return err
		}
		if c.Enabled != nil {
			on = *c.Enabled
		}
		if c.Days != nil {
			days = *c.Days
		}
		if _, err := tx.ExecContext(ctx, "UPDATE server SET history = ?, history_days = ?", on, days); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM history WHERE ended < ?", s.expiry(days))
		return err
	})
	if err != nil {
		return HistoryState{}, err
	}
	s.applyHistory(on, days)
	s.announceAll()
	return s.HistoryState(), nil
}

// DeleteHistory deletes every entry and returns how many there were. Connections that still run are recorded when
// they end, if the history is on then.
func (s *Server) DeleteHistory(ctx context.Context) (int64, error) {
	s.history.write.Lock()
	defer s.history.write.Unlock()
	waiting := s.takePending()
	var n int64
	err := s.store.Write(ctx, func(tx state.Tx) error {
		result, err := tx.ExecContext(ctx, "DELETE FROM history")
		if err == nil {
			n, err = result.RowsAffected()
		}
		return err
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.history.pending = append(waiting, s.history.pending...)
		return 0, err
	}
	s.history.lost, s.history.writeFailed = 0, nil
	return n + int64(len(waiting)), nil
}
