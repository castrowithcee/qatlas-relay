package client

import (
	"maps"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// view is what the server told about persons, machines, rights and requests on one connection. Machines and
// rights are only what signatures prove; names and access requests are the word of the server.
type view struct {
	own      protocol.MachineID
	member   protocol.MemberID
	members  map[protocol.MemberID]seenMember
	machines map[protocol.MachineID]seenMachine
	grants   map[protocol.GrantID]protocol.Grant // given by this machine or good for it
	ended    map[protocol.GrantID]bool
	groups   map[protocol.GroupID]seenGroup
	operator protocol.MemberID // the person who runs the relay, if the server names one
	access   map[protocol.AccessID]protocol.AccessSeen
	// removed has the members and machines that were there and are not any more, on earlier connections too.
	removed map[[32]byte]bool
}

type seenMember struct {
	root protocol.PublicKey
	name string
}

type seenMachine struct {
	member protocol.MemberID
	proof  protocol.MemberProof
	name   string
	online bool
}

// seenGroup is a group to choose persons from. All of it is the word of the server.
type seenGroup struct {
	name    string
	members []protocol.MemberID
}

func newView(own protocol.MachineID, member protocol.MemberID) view {
	return view{own: own, member: member, members: map[protocol.MemberID]seenMember{}, machines: map[protocol.MachineID]seenMachine{},
		grants: map[protocol.GrantID]protocol.Grant{}, ended: map[protocol.GrantID]bool{}, groups: map[protocol.GroupID]seenGroup{}, removed: map[[32]byte]bool{},
		access: map[protocol.AccessID]protocol.AccessSeen{}}
}

func (v *view) clone() view {
	c := *v
	c.members, c.machines, c.groups = maps.Clone(v.members), maps.Clone(v.machines), maps.Clone(v.groups)
	c.grants, c.ended, c.removed = maps.Clone(v.grants), maps.Clone(v.ended), maps.Clone(v.removed)
	c.access = maps.Clone(v.access)
	return c
}

func (v *view) take(m protocol.Message) {
	switch m := m.(type) {
	case *protocol.MemberSeen:
		id := m.Root.Member()
		v.members[id] = seenMember{m.Root, m.Name}
		delete(v.removed, id)
	case *protocol.MachineSeen:
		proof := protocol.MemberProof{Root: v.members[m.Member].root, Links: m.Links}
		if member, err := proof.Verify(m.Key); err == nil && member == m.Member {
			id := m.Key.Machine()
			v.machines[id] = seenMachine{member, proof, m.Name, m.Online}
			delete(v.removed, id)
		}
	case *protocol.MemberGone:
		v.removed[m.Member] = true
		delete(v.members, m.Member)
		maps.DeleteFunc(v.machines, func(_ protocol.MachineID, s seenMachine) bool { return s.member == m.Member })
	case *protocol.MachineGone:
		v.removed[m.Machine] = true
		delete(v.machines, m.Machine)
	case *protocol.GrantSeen:
		g, err := protocol.OpenGrant(m.Grant, m.Owner)
		if err == nil && !v.ended[g.ID] && (g.Owner == v.own || g.Allows(v.member, v.own, g.Service)) {
			v.grants[g.ID] = g
		}
	case *protocol.GrantGone:
		v.ended[m.Grant] = true
		delete(v.grants, m.Grant)
	case *protocol.AccessSeen:
		v.access[m.Access] = *m
	case *protocol.AccessGone:
		delete(v.access, m.Access)
	default:
		v.takeChoice(m)
	}
}

// takeChoice takes what only helps to choose whom a right is for.
func (v *view) takeChoice(m protocol.Message) {
	switch m := m.(type) {
	case *protocol.Welcome:
		v.operator = m.OperatorMember
	case *protocol.GroupSeen:
		v.groups[m.Group] = seenGroup{m.Name, m.Members}
	case *protocol.GroupGone:
		delete(v.groups, m.Group)
	}
}

// follows takes over from the view of the last connection who was removed, also while there was no connection.
func (v *view) follows(last view) {
	gone := func(id [32]byte, here bool) {
		if !here {
			v.removed[id] = true
		}
	}
	for id := range last.members {
		_, here := v.members[id]
		gone(id, here)
	}
	for id := range last.machines {
		_, here := v.machines[id]
		gone(id, here)
	}
	for id := range last.removed {
		_, member := v.members[id]
		_, machine := v.machines[id]
		gone(id, member || machine)
	}
}
