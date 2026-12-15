package server

import (
	"bytes"
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// subject is something a client is told about. A later message about the same one replaces the earlier.
type subject struct {
	kind subjectKind
	id   [32]byte // of a member, a machine or, with zeros behind it, a grant
}

type subjectKind int

const (
	aMember subjectKind = iota
	aMachine
	aGrant
)

func grantSubject(id protocol.GrantID) (s subject) {
	s.kind = aGrant
	copy(s.id[:], id[:])
	return s
}

// gone is the message that takes a subject back.
func (s subject) gone() protocol.Message {
	switch s.kind {
	case aMember:
		return &protocol.MemberGone{Member: s.id}
	case aMachine:
		return &protocol.MachineGone{Machine: s.id}
	}
	return &protocol.GrantGone{Grant: protocol.GrantID(s.id[:16])}
}

// news is what a client should know about a subject.
type news struct {
	subject
	message protocol.Message
}

// tell sends a client what it does not know yet. One that waits for the confirmation of its person learns nothing.
func (s *Server) tell(ctx context.Context, p *peer) error {
	wanted, err := s.newsFor(ctx, p)
	if err != nil || len(wanted) == 0 {
		return err
	}
	if p.told == nil {
		p.told = map[subject][]byte{}
	}
	current := map[subject]bool{}
	for _, n := range wanted {
		current[n.subject] = true
		b, err := protocol.Encode(n.message)
		if err != nil {
			return err
		}
		if bytes.Equal(p.told[n.subject], b) {
			continue
		}
		if err := p.control.Write(n.message); err != nil {
			return err
		}
		p.told[n.subject] = b
	}
	for _, kind := range []subjectKind{aGrant, aMachine, aMember} {
		for about := range p.told {
			if about.kind != kind || current[about] {
				continue
			}
			if err := p.control.Write(about.gone()); err != nil {
				return err
			}
			delete(p.told, about)
		}
	}
	return nil
}

// newsFor returns all that the client of p may know: its own person, the rights it gave or has, and the persons and
// machines these connect it with. A person comes before their machines and both before their rights.
func (s *Server) newsFor(ctx context.Context, p *peer) ([]news, error) {
	db := s.store.SQL()
	own, err := loadPerson(ctx, db, p.id)
	if err != nil {
		return nil, err
	}
	self := own.machine(p.id)
	if self == nil || !self.confirmed {
		return nil, nil
	}
	grants, err := loadGrants(ctx, db, "owner = ?1 OR member = ?2 AND (machine IS NULL OR machine = ?1)", p.id[:], p.member[:])
	if err != nil {
		return nil, err
	}
	// Whoever gave a right sees the machines it is good for, whoever has one only the machine with the service.
	others, err := loadPersons(ctx, db, selectPersons+` WHERE machines.links IS NOT NULL AND (
		EXISTS (SELECT 1 FROM grants WHERE owner = ?1 AND ended IS NULL AND grants.member = machines.member AND
			(grants.machine IS NULL OR grants.machine = machines.id)) OR
		machines.id IN (SELECT owner FROM grants WHERE member = ?2 AND (machine IS NULL OR machine = ?1) AND ended IS NULL))
		ORDER BY machines.member, machines.rowid`, p.id[:], p.member[:])
	if err != nil {
		return nil, err
	}
	out := s.personNews(own)
	keys := map[protocol.MachineID]protocol.PublicKey{p.id: self.key}
	for _, o := range others {
		if o.root != own.root {
			out = append(out, s.personNews(o)...)
		}
		for _, m := range o.machines {
			keys[m.key.Machine()] = m.key
		}
	}
	for _, g := range grants {
		about := grantSubject(g.id)
		owner, known := keys[g.owner]
		switch {
		case g.ended == "" && known:
			out = append(out, news{about, &protocol.GrantSeen{Owner: owner, Grant: g.signed}})
		// The owner hears of every right that ended, because it may have missed that and would give it again.
		case g.ended != "" && (g.owner == p.id || p.told[about] != nil):
			out = append(out, news{about, &protocol.GrantGone{Grant: g.id, ByOperator: g.ended == endedByOperator}})
		}
	}
	return out, nil
}

func (s *Server) personNews(p person) []news {
	member := p.root.Member()
	out := []news{{subject{aMember, member}, &protocol.MemberSeen{Root: p.root, Name: p.name}}}
	for _, m := range p.machines {
		id := m.key.Machine()
		var message protocol.Message = &protocol.EndorseRequest{Machine: m.key, Name: m.name}
		if m.confirmed {
			message = &protocol.MachineSeen{Member: member, Key: m.key, Name: m.name, Online: s.online(id), Links: m.links}
		}
		out = append(out, news{subject{aMachine, id}, message})
	}
	return out
}
