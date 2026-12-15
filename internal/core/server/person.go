package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

var (
	errGone        = errors.New("the machine is not admitted any more")
	errRefused     = errors.New("no waiting machine of this person, or not confirmed itself")
	errUnsupported = errors.New("only a waiting machine can be turned away")
)

// peer is a machine that is connected.
type peer struct {
	id      protocol.MachineID
	member  protocol.MemberID
	session *mux.Session
	control *link.Control
	changed chan struct{}                 // holds an entry while the client may not know the latest about its person
	told    map[protocol.MachineID][]byte // the last message about each machine
}

// register makes p the connection of its machine and ends an older one, unless that one only finishes its streams.
// The returned function undoes it.
func (s *Server) register(p *peer) func() {
	s.mu.Lock()
	old := s.peers[p.id]
	s.peers[p.id] = p
	s.mu.Unlock()
	if old != nil {
		select {
		case <-old.session.Draining():
		default:
			old.session.Close(protocol.CodeReplaced)
		}
	}
	s.announce(p.member)
	return func() {
		s.mu.Lock()
		if s.peers[p.id] == p {
			delete(s.peers, p.id)
		}
		s.mu.Unlock()
		s.announce(p.member)
	}
}

// announce makes every connected machine of a person learn what changed about the person.
func (s *Server) announce(member protocol.MemberID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.peers {
		if p.member != member {
			continue
		}
		select {
		case p.changed <- struct{}{}:
		default:
		}
	}
}

func (s *Server) online(id protocol.MachineID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peers[id] != nil
}

// follow keeps a client up to date about its person until the session ends.
func (s *Server) follow(ctx context.Context, p *peer) {
	ctx = context.WithoutCancel(ctx) // whoever ends ctx closes the session, with a better reason
	for {
		select {
		case <-p.session.Done():
			return
		case <-p.changed:
		}
		if err := s.tell(ctx, p); errors.Is(err, errGone) {
			p.session.Close(protocol.CodeRemoved)
		} else if err != nil {
			p.session.Close(protocol.CodeInternal)
		}
	}
}

// tell sends a client what it does not know yet about the machines of its person. One that waits for the
// confirmation learns nothing.
func (s *Server) tell(ctx context.Context, p *peer) error {
	person, err := loadPerson(ctx, s.store.SQL(), p.id)
	if err != nil {
		return err
	}
	if own := person.machine(p.id); own == nil || !own.confirmed {
		return nil
	}
	if p.told == nil {
		p.told = map[protocol.MachineID][]byte{}
		if err := p.control.Write(&protocol.MemberSeen{Root: person.root, Name: person.name}); err != nil {
			return err
		}
	}
	for _, m := range person.machines {
		var news protocol.Message = &protocol.EndorseRequest{Machine: m.key, Name: m.name}
		if m.confirmed {
			news = &protocol.MachineSeen{Member: person.root.Member(), Key: m.key, Name: m.name, Online: s.online(m.key.Machine()), Links: m.links}
		}
		b, err := protocol.Encode(news)
		if err != nil {
			return err
		}
		if id := m.key.Machine(); !bytes.Equal(p.told[id], b) {
			if err := p.control.Write(news); err != nil {
				return err
			}
			p.told[id] = b
		}
	}
	for id := range p.told {
		if person.machine(id) == nil {
			if err := p.control.Write(&protocol.MachineGone{Machine: id}); err != nil {
				return err
			}
			delete(p.told, id)
		}
	}
	return nil
}

// person is a member with all machines, the oldest first.
type person struct {
	root     protocol.PublicKey
	name     string
	machines []ownMachine
}

type ownMachine struct {
	key       protocol.PublicKey
	name      string
	confirmed bool
	links     []protocol.Signed
}

func (p *person) machine(id protocol.MachineID) *ownMachine {
	if i := slices.IndexFunc(p.machines, func(m ownMachine) bool { return m.key.Machine() == id }); i >= 0 {
		return &p.machines[i]
	}
	return nil
}

// querier is a database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

const selectPersons = `SELECT members.root, members.name, machines.key, machines.name, machines.links
	FROM machines JOIN members ON members.id = machines.member`

// loadPerson returns the person that a machine belongs to, or errGone.
func loadPerson(ctx context.Context, db querier, id protocol.MachineID) (person, error) {
	persons, err := loadPersons(ctx, db, selectPersons+` WHERE machines.member = (SELECT member FROM machines WHERE id = ?)
		ORDER BY machines.rowid`, id[:])
	if err == nil && len(persons) == 0 {
		err = errGone
	}
	if err != nil {
		return person{}, err
	}
	return persons[0], nil
}

// loadPersons reads the rows of a query that starts with selectPersons and lists the machines of a person together.
func loadPersons(ctx context.Context, db querier, query string, args ...any) ([]person, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []person
	for rows.Next() {
		var p person
		var m ownMachine
		var root, key []byte
		var links sql.NullString
		if err := rows.Scan(&root, &p.name, &key, &m.name, &links); err != nil {
			return nil, err
		}
		if p.root, err = protocol.ParsePublicKey(root); err != nil {
			return nil, err
		}
		if m.key, err = protocol.ParsePublicKey(key); err != nil {
			return nil, err
		}
		if m.confirmed = links.Valid; m.confirmed {
			if err := json.Unmarshal([]byte(links.String), &m.links); err != nil {
				return nil, err
			}
		}
		if len(out) == 0 || out[len(out)-1].root != p.root {
			out = append(out, p)
		}
		last := &out[len(out)-1]
		last.machines = append(last.machines, m)
	}
	return out, rows.Err()
}

// confirm takes the word of a confirmed machine that a waiting one belongs to the same person.
func confirm(ctx context.Context, store *state.Store, sender protocol.MachineID, endorsement protocol.Signed) error {
	return store.Write(ctx, func(tx state.Tx) error {
		p, err := loadPerson(ctx, tx, sender)
		if err != nil {
			return err
		}
		own := p.machine(sender)
		if !own.confirmed {
			return errRefused
		}
		proof := protocol.MemberProof{Root: p.root, Links: append(slices.Clone(own.links), endorsement)}
		for _, m := range p.machines {
			if m.confirmed {
				continue
			}
			if _, err := proof.Verify(m.key); err != nil {
				continue
			}
			links, err := json.Marshal(proof.Links)
			if err != nil {
				return err
			}
			id := m.key.Machine()
			_, err = tx.ExecContext(ctx, "UPDATE machines SET links = ? WHERE id = ?", string(links), id[:])
			return err
		}
		return errRefused
	})
}

// reject removes a waiting machine for a confirmed one of the same person. Its key never comes in again.
func reject(ctx context.Context, store *state.Store, sender, target protocol.MachineID) error {
	return store.Write(ctx, func(tx state.Tx) error {
		p, err := loadPerson(ctx, tx, sender)
		if err != nil {
			return err
		}
		m := p.machine(target)
		switch {
		case m == nil || !p.machine(sender).confirmed:
			return errRefused
		case m.confirmed:
			return errUnsupported
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM machines WHERE id = ?", target[:]); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO removed (id) VALUES (?)", target[:])
		return err
	})
}
