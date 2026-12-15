package server

import (
	"context"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Removal names whom the operator removes from the relay.
type Removal struct {
	Person string `json:"person"` // name or security code
	// Machine is the name or the security code of the only machine to remove; empty for the person with all of them.
	Machine string `json:"machine,omitempty"`
}

// Removed is what a removal took out of the relay.
type Removed struct {
	Person string `json:"person"`
	// Whole says that the person is not in the relay any more.
	Whole    bool     `json:"whole"`
	Machines []string `json:"machines"`
}

// Remove takes a machine or a person with all machines out of the relay. Their keys never come in again, what runs over
// their connections ends, and so do the rights they gave and had.
func (s *Server) Remove(ctx context.Context, r Removal) (Removed, error) {
	return s.remove(ctx, func(db querier) (person, *ownMachine, error) {
		persons, err := loadPersons(ctx, db, selectPersons+" ORDER BY members.name, machines.rowid")
		if err != nil {
			return person{}, nil, err
		}
		i := slices.IndexFunc(persons, func(p person) bool { return p.name == r.Person })
		if i < 0 {
			i = slices.IndexFunc(persons, func(p person) bool { return protocol.SameCode(p.root.Member().SecurityCode(), r.Person) })
		}
		if i < 0 {
			return person{}, nil, &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no member has the name or code %q", r.Person),
				NextStep: "See the members with: qrelay member list"}
		}
		if r.Machine == "" {
			return persons[i], nil, nil
		}
		var found []*ownMachine
		for j := range persons[i].machines {
			m := &persons[i].machines[j]
			if protocol.SameCode(m.key.Machine().SecurityCode(), r.Machine) {
				return persons[i], m, nil
			}
			if m.name == r.Machine {
				found = append(found, m)
			}
		}
		if len(found) != 1 {
			return person{}, nil, &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no single machine of %s has the name or code %q", persons[i].name, r.Machine),
				NextStep: "Use the code of the machine. See it with: qrelay member list"}
		}
		return persons[i], found[0], nil
	})
}

// leave carries out the request of the machine sender. One that waits for its confirmation speaks only for itself.
func (s *Server) leave(ctx context.Context, sender protocol.MachineID, m *protocol.Leave) error {
	_, err := s.remove(ctx, func(db querier) (person, *ownMachine, error) {
		p, err := loadPerson(ctx, db, sender)
		if err != nil {
			return person{}, nil, err
		}
		self := !m.Person && m.Machine == sender
		if !self && !p.machine(sender).confirmed {
			return person{}, nil, errRefused
		}
		if m.Person {
			return p, nil, nil
		}
		target := p.machine(m.Machine)
		if target == nil {
			return person{}, nil, errRefused
		}
		return p, target, nil
	})
	return err
}

// remove takes out the machine that find returns, or without one the whole person.
func (s *Server) remove(ctx context.Context, find func(querier) (person, *ownMachine, error)) (Removed, error) {
	var out Removed
	gone := map[protocol.MachineID]bool{}
	err := s.store.Write(ctx, func(tx state.Tx) error {
		p, target, err := find(tx)
		if err != nil {
			return err
		}
		out = Removed{Person: p.name, Whole: !p.lastsWithout(target)}
		for _, m := range p.machines {
			id := m.key.Machine()
			if !out.Whole && id != target.key.Machine() {
				continue
			}
			gone[id] = true
			out.Machines = append(out.Machines, m.name)
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO removed (id) VALUES (?)", id[:]); err != nil {
				return err
			}
			// Its services and the rights that it gave or that were for it alone go with it.
			if _, err := tx.ExecContext(ctx, "DELETE FROM machines WHERE id = ?", id[:]); err != nil {
				return err
			}
		}
		if !out.Whole {
			return nil
		}
		// An invitation for another machine would let the person in again as a new one.
		member := p.root.Member()
		if _, err := tx.ExecContext(ctx, "DELETE FROM invitations WHERE member = ?", member[:]); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM members WHERE id = ?", member[:])
		return err
	})
	if err != nil {
		return Removed{}, err
	}
	s.expel(gone)
	// Who knew of them can no longer be told from the database.
	s.wake(func(*peer) bool { return true })
	return out, nil
}

// lastsWithout reports whether the person is still there without target. Without a confirmed machine nobody is left who
// could confirm the waiting ones.
func (p *person) lastsWithout(target *ownMachine) bool {
	return target != nil && slices.ContainsFunc(p.machines, func(m ownMachine) bool { return m.confirmed && m.key != target.key })
}

// expel ends all connections of machines that are not admitted any more. One that registers later notices itself.
func (s *Server) expel(gone map[protocol.MachineID]bool) {
	s.mu.Lock()
	var peers []*peer
	for p := range s.open {
		if gone[p.id] {
			peers = append(peers, p)
		}
	}
	s.mu.Unlock()
	for _, p := range peers {
		p.session.Close(protocol.CodeRemoved)
	}
}
