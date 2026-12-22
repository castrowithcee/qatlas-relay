package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// The bounds of a limit other than none. Below MinSpeed not even the handshake of a connection gets through in time.
const (
	MinSpeed       = 1 << 10 // bytes per second
	MaxSpeed       = 1 << 40
	MaxConnections = 1 << 20
)

// Limits bound what one person does through the server, on all machines together. 0 is no limit.
type Limits struct {
	Speed       int64 `json:"speed"` // bytes per second, both directions together
	Connections int64 `json:"connections"`
}

// OwnLimits is where a member differs from what applies to everybody. nil follows that, 0 is no limit.
type OwnLimits struct {
	Speed       *int64 `json:"speed"`
	Connections *int64 `json:"connections"`
}

// LimitSetting is what one limit becomes: Value, where 0 is no limit, or with Default what applies to everybody.
type LimitSetting struct {
	Default bool  `json:"default,omitempty"`
	Value   int64 `json:"value,omitempty"`
}

// LimitChange changes the limits of the person with a name, or of everybody where Person is empty.
// A limit that is nil stays.
type LimitChange struct {
	Person      string        `json:"person,omitempty"`
	Speed       *LimitSetting `json:"speed,omitempty"`
	Connections *LimitSetting `json:"connections,omitempty"`
}

// Limited is what holds after a change. Person is empty for everybody.
type Limited struct {
	Person string    `json:"person"`
	Own    OwnLimits `json:"own"`
	Limits Limits    `json:"limits"`
}

// ParseLimitChange reads a change as a person writes it: an empty text keeps the limit, "none" lifts it, "default"
// returns a member to what applies to everybody. A speed is a number with B, KiB, MiB or GiB, each per second.
func ParseLimitChange(person, speed, connections string) (LimitChange, error) {
	c := LimitChange{Person: strings.TrimSpace(person)}
	var err error
	if c.Speed, err = parseLimit(speed, parseSpeed, "a speed such as 500KiB or 2MiB"); err != nil {
		return c, err
	}
	c.Connections, err = parseLimit(connections, func(s string) (int64, bool) {
		n, err := strconv.ParseInt(s, 10, 64)
		return n, err == nil && n > 0
	}, "a number of connections from 1")
	return c, err
}

func parseLimit(text string, number func(string) (int64, bool), want string) (*LimitSetting, error) {
	switch text = strings.ToLower(strings.TrimSpace(text)); text {
	case "":
		return nil, nil
	case "none":
		return &LimitSetting{}, nil
	case "default":
		return &LimitSetting{Default: true}, nil
	}
	n, ok := number(text)
	if !ok {
		return nil, badLimit(fmt.Sprintf("%q is not a limit", text), "Use none, default or "+want+".")
	}
	return &LimitSetting{Value: n}, nil
}

func parseSpeed(s string) (int64, bool) {
	s = strings.TrimSuffix(s, "/s")
	unit := int64(1)
	for _, u := range []struct {
		suffix string
		size   int64
	}{{"kib", 1 << 10}, {"mib", 1 << 20}, {"gib", 1 << 30}, {"b", 1}} {
		if rest, ok := strings.CutSuffix(s, u.suffix); ok {
			s, unit = strings.TrimSpace(rest), u.size
			break
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	// Also turns away NaN, and what an integer cannot hold.
	if err != nil || !(n > 0 && n*float64(unit) <= 1<<62) {
		return 0, false
	}
	return int64(n * float64(unit)), true
}

// ShownSpeed writes a speed limit for a person.
func ShownSpeed(n int64) string {
	if n == 0 {
		return "none"
	}
	return ShownBytes(n) + "/s"
}

// ShownConnections writes a limit of connections for a person.
func ShownConnections(n int64) string {
	if n == 0 {
		return "none"
	}
	return strconv.FormatInt(n, 10)
}

func badLimit(message, next string) error {
	return &core.Error{Code: output.CodeUsage, Message: message, NextStep: next}
}

func (c LimitChange) check() error {
	if c.Speed == nil && c.Connections == nil {
		return badLimit("there is no limit to change", "Name a speed, a number of connections or both.")
	}
	for _, s := range []*LimitSetting{c.Speed, c.Connections} {
		if s != nil && s.Default && c.Person == "" {
			return badLimit("what applies to everybody has no default", "Use none to lift the limit.")
		}
	}
	if !c.Speed.within(MinSpeed, MaxSpeed) {
		return badLimit("a speed limit is at least 1 KiB/s and at most 1 TiB/s", "Choose a speed in this range, or none.")
	}
	if !c.Connections.within(1, MaxConnections) {
		return badLimit(fmt.Sprintf("a limit of connections is from 1 to %d", MaxConnections), "Choose a number in this range, or none.")
	}
	return nil
}

// within reports whether l sets no number of its own, none or one from least to most.
func (l *LimitSetting) within(least, most int64) bool {
	return l == nil || l.Default || l.Value == 0 || l.Value >= least && l.Value <= most
}

// apply changes the limit in column of the rows of table that match where.
func (l *LimitSetting) apply(ctx context.Context, tx state.Tx, table, column, where string, args ...any) error {
	if l == nil {
		return nil
	}
	var value any = l.Value
	if l.Default {
		value = nil
	}
	_, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+column+" = ?"+where, append([]any{value}, args...)...)
	return err
}

// DefaultLimits returns what applies to everybody.
func (s *Server) DefaultLimits(ctx context.Context) (Limits, error) {
	var l Limits
	err := s.store.SQL().QueryRowContext(ctx, "SELECT speed_limit, connection_limit FROM server").Scan(&l.Speed, &l.Connections)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return l, err
}

// limitsOf returns where the member differs and what holds for them.
func (s *Server) limitsOf(ctx context.Context, member protocol.MemberID) (own OwnLimits, holds Limits, err error) {
	if holds, err = s.DefaultLimits(ctx); err != nil {
		return own, holds, err
	}
	err = s.store.SQL().QueryRowContext(ctx, "SELECT speed_limit, connection_limit FROM members WHERE id = ?", member[:]).
		Scan(&own.Speed, &own.Connections)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if own.Speed != nil {
		holds.Speed = *own.Speed
	}
	if own.Connections != nil {
		holds.Connections = *own.Connections
	}
	return own, holds, err
}

// SetLimits changes limits. A speed holds at once for the running connections too; a smaller number of connections
// ends none of them and only turns new ones away.
func (s *Server) SetLimits(ctx context.Context, c LimitChange) (Limited, error) {
	if err := c.check(); err != nil {
		return Limited{}, err
	}
	s.limiting.Lock()
	defer s.limiting.Unlock()
	var member protocol.MemberID
	out := Limited{}
	err := s.store.Write(ctx, func(tx state.Tx) error {
		table, where, args := "server", "", []any(nil)
		if c.Person != "" {
			id, err := findPerson(ctx, tx, c.Person)
			if err != nil {
				return err
			}
			copy(member[:], id)
			table, where, args = "members", " WHERE id = ?", []any{id}
			if err := tx.QueryRowContext(ctx, "SELECT name FROM members WHERE id = ?", id).Scan(&out.Person); err != nil {
				return err
			}
		}
		if err := c.Speed.apply(ctx, tx, table, "speed_limit", where, args...); err != nil {
			return err
		}
		return c.Connections.apply(ctx, tx, table, "connection_limit", where, args...)
	})
	if err != nil {
		return Limited{}, err
	}
	if err := s.repace(ctx); err != nil {
		return Limited{}, err
	}
	// The zero member of a change for everybody has no row, so it gets what applies to everybody.
	out.Own, out.Limits, err = s.limitsOf(ctx, member)
	return out, err
}
