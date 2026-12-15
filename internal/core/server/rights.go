package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// maxKeptGrants bounds the grants the server keeps for one machine, those that ended included.
const maxKeptGrants = 16 * protocol.MaxGrants

// Who ended a grant, as the column ended has it.
const (
	endedByOwner    = "owner"
	endedByOperator = "operator"
)

// Right lets a person reach a service of a machine of another one.
type Right struct {
	ID      string `json:"id"`
	Service string `json:"service"`
	// Owner is the person whose machine OwnerMachine shares the service and gave the right.
	Owner        string `json:"owner"`
	OwnerMachine string `json:"owner_machine"`
	Person       string `json:"person"`
	// Machine is the only machine of Person that has the right; empty for all of them.
	Machine string    `json:"machine,omitempty"`
	Since   time.Time `json:"since"`
}

// Rights lists the rights in force by owner.
func (s *Server) Rights(ctx context.Context) ([]Right, error) {
	rows, err := s.store.SQL().QueryContext(ctx, `SELECT grants.id, grants.service, givers.name, owners.name, takers.name,
		coalesce(machines.name, ''), grants.created FROM grants
		JOIN machines AS owners ON owners.id = grants.owner JOIN members AS givers ON givers.id = owners.member
		JOIN members AS takers ON takers.id = grants.member LEFT JOIN machines ON machines.id = grants.machine
		WHERE grants.ended IS NULL ORDER BY givers.name, owners.name, grants.service, takers.name, grants.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Right{}
	for rows.Next() {
		var r Right
		var id []byte
		var created int64
		if err := rows.Scan(&id, &r.Service, &r.Owner, &r.OwnerMachine, &r.Person, &r.Machine, &created); err != nil {
			return nil, err
		}
		var grant protocol.GrantID
		copy(grant[:], id)
		r.ID, r.Since = grant.String(), time.Unix(created, 0)
		out = append(out, r)
	}
	return out, rows.Err()
}

// EndRight takes away the right that id names, which may be the beginning of its ID.
func (s *Server) EndRight(ctx context.Context, id string) error {
	var touched []protocol.MemberID
	err := s.store.Write(ctx, func(tx state.Tx) error {
		grants, err := loadGrants(ctx, tx, "ended IS NULL")
		if err != nil {
			return err
		}
		var found []grant
		for _, g := range grants {
			if g.id.Matches(id) {
				found = append(found, g)
			}
		}
		if len(found) != 1 {
			return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no single right has the ID %q", id),
				NextStep: "See the rights with: qrelay member rights"}
		}
		touched, err = sidesOf(ctx, tx, found[0])
		if err != nil {
			return err
		}
		return end(ctx, tx, found[0].id, endedByOperator)
	})
	if err == nil {
		s.announce(touched...)
	}
	return err
}

// grant is a right as the server keeps it.
type grant struct {
	id      protocol.GrantID
	owner   protocol.MachineID
	member  protocol.MemberID
	machine protocol.MachineID // empty for all machines of member
	signed  protocol.Signed
	ended   string
}

// loadGrants returns the grants that meet condition.
func loadGrants(ctx context.Context, db querier, condition string, args ...any) ([]grant, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, owner, member, machine, body, signature, coalesce(ended, '') FROM grants
		WHERE `+condition+` ORDER BY rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []grant
	for rows.Next() {
		var g grant
		var id, owner, member, machine []byte
		if err := rows.Scan(&id, &owner, &member, &machine, &g.signed.Body, &g.signed.Signature, &g.ended); err != nil {
			return nil, err
		}
		copy(g.id[:], id)
		copy(g.owner[:], owner)
		copy(g.member[:], member)
		copy(g.machine[:], machine)
		out = append(out, g)
	}
	return out, rows.Err()
}

func end(ctx context.Context, tx state.Tx, id protocol.GrantID, by string) error {
	_, err := tx.ExecContext(ctx, "UPDATE grants SET ended = ? WHERE id = ? AND ended IS NULL", by, id[:])
	return err
}

// sidesOf returns the person who gave g and the one who has it.
func sidesOf(ctx context.Context, tx state.Tx, g grant) ([]protocol.MemberID, error) {
	var b []byte
	var owner protocol.MemberID
	err := tx.QueryRowContext(ctx, "SELECT member FROM machines WHERE id = ?", g.owner[:]).Scan(&b)
	copy(owner[:], b)
	return []protocol.MemberID{owner, g.member}, err
}

// putGrant takes a grant that the machine sender signed and returns whom it is for. It refuses without saying why, so
// nobody finds out who is a member.
func putGrant(ctx context.Context, store *state.Store, sender protocol.MachineID, signed protocol.Signed) (protocol.MemberID, error) {
	var g protocol.Grant
	err := store.Write(ctx, func(tx state.Tx) error {
		p, err := loadPerson(ctx, tx, sender)
		if err != nil {
			return err
		}
		// Nobody could tell whose machine one is that still waits.
		own := p.machine(sender)
		if !own.confirmed {
			return errRefused
		}
		if g, err = protocol.OpenGrant(signed, own.key); err != nil {
			return errRefused
		}
		known, err := loadGrants(ctx, tx, "id = ?", g.ID[:])
		if err != nil {
			return err
		}
		if len(known) > 0 {
			if known[0].owner != sender || known[0].ended != "" {
				return errRefused
			}
			return nil
		}
		return addGrant(ctx, tx, g, signed)
	})
	return g.Member, err
}

func addGrant(ctx context.Context, tx state.Tx, g protocol.Grant, signed protocol.Signed) error {
	var machine []byte
	if g.Machine != (protocol.MachineID{}) {
		machine = g.Machine[:]
	}
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM machines WHERE member = ?1 AND links IS NOT NULL AND (?2 IS NULL OR id = ?2))
		AND (SELECT count(*) FROM grants WHERE owner = ?3) < ?4 AND (SELECT count(*) FROM grants WHERE owner = ?3 AND ended IS NULL) < ?5`,
		g.Member[:], machine, g.Owner[:], maxKeptGrants, protocol.MaxGrants).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return errRefused
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO grants (id, owner, service, member, machine, body, signature, created)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, g.ID[:], g.Owner[:], g.Service, g.Member[:], machine, signed.Body, signed.Signature, time.Now().Unix())
	return err
}

// revokeGrant ends a grant for the machine that gave it and returns whom it was for.
func revokeGrant(ctx context.Context, store *state.Store, sender protocol.MachineID, id protocol.GrantID) (member protocol.MemberID, err error) {
	err = store.Write(ctx, func(tx state.Tx) error {
		known, err := loadGrants(ctx, tx, "id = ? AND owner = ?", id[:], sender[:])
		if err != nil {
			return err
		}
		if len(known) == 0 {
			return errRefused
		}
		member = known[0].member
		return end(ctx, tx, id, endedByOwner)
	})
	return member, err
}

// othersOf returns the persons whom a grant, even one that ended, connects with member.
func othersOf(ctx context.Context, db querier, member protocol.MemberID) ([]protocol.MemberID, error) {
	rows, err := db.QueryContext(ctx, `SELECT grants.member FROM grants JOIN machines ON machines.id = grants.owner WHERE machines.member = ?1
		UNION SELECT machines.member FROM grants JOIN machines ON machines.id = grants.owner WHERE grants.member = ?1`, member[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.MemberID
	for rows.Next() {
		var b sql.RawBytes
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		var id protocol.MemberID
		if copy(id[:], b) != len(id) {
			return nil, errors.New("damaged ID of a member")
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
