package server

import (
	"bytes"
	"context"
	"database/sql"
	"slices"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// subject is something a client is told about. A later message about the same one replaces the earlier.
type subject struct {
	kind subjectKind
	id   [32]byte // of a member, a machine or, with zeros behind it, a grant, a group or an access request; empty for the relay
}

type subjectKind int

const (
	aMember subjectKind = iota
	aMachine
	aGrant
	aGroup
	anAccess
	theRelay // never goes
)

func shortSubject(kind subjectKind, id [16]byte) (s subject) {
	s.kind = kind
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
	case aGroup:
		return &protocol.GroupGone{Group: protocol.GroupID(s.id[:16])}
	case anAccess:
		return &protocol.AccessGone{Access: protocol.AccessID(s.id[:16])}
	}
	return &protocol.GrantGone{Grant: protocol.GrantID(s.id[:16])}
}

// news is what a client should know about a subject.
type news struct {
	subject
	message protocol.Message
}

// tell sends a client what it does not know yet.
func (s *Server) tell(ctx context.Context, p *peer) error {
	wanted, err := s.newsFor(ctx, p)
	if err != nil {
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
	for _, kind := range []subjectKind{aGrant, anAccess, aGroup, aMachine, aMember} {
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

// newsFor returns all that the client of p may know: about the relay, its own person, the persons and machines that a
// right connects it with, the persons and groups it sees without one, the rights and the access requests. A person comes
// before their machines and groups and all of them before the rights and requests. A client that waits for the
// confirmation of its person learns only about the relay.
func (s *Server) newsFor(ctx context.Context, p *peer) ([]news, error) {
	// One snapshot, or a right given between two reads could arrive without the machines it is good for.
	db, err := s.store.SQL().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Rollback() }()
	own, err := loadPerson(ctx, db, p.id)
	if err != nil {
		return nil, err
	}
	welcome := p.welcome
	welcome.HistoryDays = s.announcedHistory()
	out := []news{{subject{kind: theRelay}, &welcome}}
	if self := own.machine(p.id); self == nil || !self.confirmed {
		return out, nil
	}
	if welcome.OperatorMember, err = loadOperator(ctx, db); err != nil {
		return nil, err
	}
	partners, err := loadPartners(ctx, db, p)
	if err != nil {
		return nil, err
	}
	seen, err := loadSeen(ctx, db, p.member)
	if err != nil {
		return nil, err
	}
	asking, requests, err := s.accessFor(ctx, db, p)
	if err != nil {
		return nil, err
	}
	known := map[protocol.PublicKey]bool{}
	for _, o := range slices.Concat([]person{own}, partners, seen, asking) {
		if !known[o.root] {
			known[o.root] = true
			out = append(out, s.personNews(o)...)
		}
	}
	groups, err := groupNews(ctx, db, p.member)
	if err != nil {
		return nil, err
	}
	grants, err := grantNews(ctx, db, p, append(partners, own))
	return slices.Concat(out, groups, grants, requests), err
}

// loadPartners returns the persons that a right connects p with. Whoever gave a right sees the machines it is good for,
// whoever has one only the machine with the service.
func loadPartners(ctx context.Context, db querier, p *peer) ([]person, error) {
	return loadPersons(ctx, db, selectPersons+` WHERE machines.links IS NOT NULL AND (
		EXISTS (SELECT 1 FROM grants WHERE owner = ?1 AND ended IS NULL AND grants.member = machines.member AND
			(grants.machine IS NULL OR grants.machine = machines.id)) OR
		machines.id IN (SELECT owner FROM grants WHERE member = ?2 AND (machine IS NULL OR machine = ?1) AND ended IS NULL))
		ORDER BY machines.member, machines.rowid`, p.id[:], p.member[:])
}

// grantNews are the rights that p gave or has between the machines of persons.
func grantNews(ctx context.Context, db querier, p *peer, persons []person) ([]news, error) {
	grants, err := loadGrants(ctx, db, "owner = ?1 OR member = ?2 AND (machine IS NULL OR machine = ?1)", p.id[:], p.member[:])
	if err != nil {
		return nil, err
	}
	keys := map[protocol.MachineID]protocol.PublicKey{}
	for _, o := range persons {
		for _, m := range o.machines {
			keys[m.key.Machine()] = m.key
		}
	}
	var out []news
	for _, g := range grants {
		about := shortSubject(aGrant, g.id)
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
