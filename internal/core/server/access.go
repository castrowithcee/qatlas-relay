package server

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	accessLifetime = 30 * 24 * time.Hour // of an open access request
	accessKept     = 30 * 24 * time.Hour // how long one stays after its end
	// maxAccess bounds the access requests kept for one asking person, those that ended included.
	maxAccess = 128
	// accessSweep is how often connected clients learn of what only time changed.
	accessSweep = time.Hour
)

// accessVersion is the first protocol version with access requests.
var accessVersion = protocol.Since(protocol.TypeAccessSeen)

var (
	errUnsupported = errors.New("the protocol version of the connection does not have this")
	errTooOften    = errors.New("too many access requests")
	errOpenAlready = errors.New("the same access request is open")
)

// askAccess keeps the access request that the machine of p makes.
func (s *Server) askAccess(ctx context.Context, p *peer, m *protocol.AccessAsk) error {
	if p.version < accessVersion {
		return errUnsupported
	}
	return s.store.Write(ctx, func(tx state.Tx) error {
		own, err := loadPerson(ctx, tx, p.id)
		if err != nil {
			return err
		}
		if !own.machine(p.id).confirmed {
			return errRefused
		}
		// The brake counts before anything about other persons is looked at, so it tells nothing about them.
		if s.brake.asksTooOften(p.member) {
			return errTooOften
		}
		// A refusal that says more comes only after this one, because it would tell that the person exists.
		allowed, err := mayAsk(ctx, tx, p, m)
		if err != nil {
			return err
		}
		if !allowed {
			return errRefused
		}
		return addAccess(ctx, tx, p.member, m, s.Now())
	})
}

// mayAsk reports whether p sees the asked person and the one who would get the right. Being connected by an access
// request alone does not count, or each one could keep the persons visible with another.
func mayAsk(ctx context.Context, db querier, p *peer, m *protocol.AccessAsk) (bool, error) {
	partners, err := loadPartners(ctx, db, p)
	if err != nil {
		return false, err
	}
	seen, err := loadSeen(ctx, db, p.member)
	if err != nil {
		return false, err
	}
	sees := func(id protocol.MemberID) bool {
		return slices.ContainsFunc(slices.Concat(partners, seen), func(o person) bool { return o.root.Member() == id })
	}
	return m.Asked != p.member && m.Asked != m.For && sees(m.Asked) && (m.For == p.member || sees(m.For)), nil
}

func addAccess(ctx context.Context, tx state.Tx, asker protocol.MemberID, m *protocol.AccessAsk, now time.Time) error {
	if err := dropOldAccess(ctx, tx, now); err != nil {
		return err
	}
	var open, taken, full bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM access_requests WHERE asker = ?1 AND asked = ?2 AND receiver = ?3
			AND service = ?4 AND outcome IS NULL AND expires > ?5),
		EXISTS (SELECT 1 FROM access_requests WHERE id = ?6), (SELECT count(*) FROM access_requests WHERE asker = ?1) >= ?7`,
		asker[:], m.Asked[:], m.For[:], m.Service, now.Unix(), m.Access[:], maxAccess).Scan(&open, &taken, &full); err != nil {
		return err
	}
	switch {
	case open:
		return errOpenAlready
	case taken:
		return errRefused
	case full:
		return errTooOften
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO access_requests (id, asker, asked, receiver, service, reason, created, expires)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, m.Access[:], asker[:], m.Asked[:], m.For[:], m.Service, m.Reason, now.Unix(), now.Add(accessLifetime).Unix())
	return err
}

// endAccess ends an open access request for the machine of p and returns the other person in it. The person of p decides
// whether p may: only the asked one answers, only who asked withdraws.
func (s *Server) endAccess(ctx context.Context, p *peer, m *protocol.AccessEnd) (other protocol.MemberID, err error) {
	if p.version < accessVersion {
		return other, errUnsupported
	}
	side, across := "asked", "asker"
	if m.State == protocol.AccessWithdrawn {
		side, across = across, side
	}
	now := s.Now().Unix()
	err = s.store.Write(ctx, func(tx state.Tx) error {
		var b []byte
		err := tx.QueryRowContext(ctx, `UPDATE access_requests SET outcome = ?1, ended = ?2
			WHERE id = ?3 AND outcome IS NULL AND expires > ?2
				AND `+side+` = (SELECT member FROM machines WHERE id = ?4 AND links IS NOT NULL) RETURNING `+across,
			m.State, now, m.Access[:], p.id[:]).Scan(&b)
		if errors.Is(err, sql.ErrNoRows) {
			return errRefused
		}
		copy(other[:], b)
		return err
	})
	return other, err
}

// dropOldAccess removes the access requests that ended long ago.
func dropOldAccess(ctx context.Context, tx state.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM access_requests WHERE coalesce(ended, expires) <= ?", now.Add(-accessKept).Unix())
	return err
}

// sweepAccess refreshes the access requests until ctx ends.
func (s *Server) sweepAccess(ctx context.Context) {
	tick := time.NewTicker(accessSweep)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		_ = s.refreshAccess(ctx) // the next round tries again
	}
}

// refreshAccess removes old access requests and lets the connected clients learn what expired.
func (s *Server) refreshAccess(ctx context.Context) error {
	defer s.announceAll()
	return s.store.Write(ctx, func(tx state.Tx) error { return dropOldAccess(ctx, tx, s.Now()) })
}

// accessFor returns the persons and the news that access requests add for p. A client whose protocol version has none
// does not see the persons either: it could not tell why somebody appears, and would take the MemberGone after the end
// for the word that the person left the relay.
func (s *Server) accessFor(ctx context.Context, p *peer) (persons []person, out []news, err error) {
	if p.version < accessVersion {
		return nil, nil, nil
	}
	now := s.Now()
	if persons, err = loadAsking(ctx, s.store.SQL(), p.member, now); err != nil {
		return nil, nil, err
	}
	out, err = accessNews(ctx, s.store.SQL(), p.member, now)
	return persons, out, err
}

// loadAsking returns the persons that open access requests let member see, without their machines: both sides each other,
// and the asked one also who would get the right.
func loadAsking(ctx context.Context, db querier, member protocol.MemberID, now time.Time) ([]person, error) {
	return loadNames(ctx, db, `WITH open AS (SELECT * FROM access_requests WHERE outcome IS NULL AND expires > ?2)
		SELECT root, name FROM members WHERE id IN (SELECT asked FROM open WHERE asker = ?1
			UNION SELECT asker FROM open WHERE asked = ?1 UNION SELECT receiver FROM open WHERE asked = ?1)`, member[:], now.Unix())
}

// accessNews are the access requests that member made or got.
func accessNews(ctx context.Context, db querier, member protocol.MemberID, now time.Time) ([]news, error) {
	rows, err := db.QueryContext(ctx, `SELECT r.id, asker.id, asker.name, asked.id, asked.name, receiver.id, receiver.name,
		r.service, r.reason, r.created, r.expires, coalesce(r.outcome, ?1), coalesce(r.ended, 0)
		FROM access_requests AS r JOIN members AS asker ON asker.id = r.asker JOIN members AS asked ON asked.id = r.asked
		JOIN members AS receiver ON receiver.id = r.receiver
		WHERE (r.asker = ?2 OR r.asked = ?2) AND coalesce(r.ended, r.expires) > ?3 ORDER BY r.rowid`,
		protocol.AccessOpen, member[:], now.Add(-accessKept).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []news
	for rows.Next() {
		var id, asker, asked, receiver []byte
		m := &protocol.AccessSeen{}
		if err := rows.Scan(&id, &asker, &m.Asker.Name, &asked, &m.Asked.Name, &receiver, &m.For.Name,
			&m.Service, &m.Reason, &m.Created, &m.Expires, &m.State, &m.Ended); err != nil {
			return nil, err
		}
		copy(m.Access[:], id)
		copy(m.Asker.Member[:], asker)
		copy(m.Asked.Member[:], asked)
		copy(m.For.Member[:], receiver)
		if m.State == protocol.AccessOpen && m.Expires <= uint64(now.Unix()) {
			m.State, m.Ended = protocol.AccessExpired, m.Expires
		}
		out = append(out, news{shortSubject(anAccess, m.Access), m})
	}
	return out, rows.Err()
}
