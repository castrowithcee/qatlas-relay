package protocol

// MaxGroupMembers bounds the persons in one group, so a GroupSeen fits into a message.
const MaxGroupMembers = 256

// GroupID is a random number that stays with a group when its name changes.
type GroupID [16]byte

// GroupSeen shows a group that the receiver may choose, or changes it. It only helps to choose persons: no right ever
// names a group. The receiver learned of every person in it with MemberSeen before.
type GroupSeen struct {
	Group   GroupID
	Name    string
	Members []MemberID
}

// Type implements Message.
func (*GroupSeen) Type() Type { return TypeGroupSeen }

func (m *GroupSeen) fields(c *codec) {
	c.array(1, m.Group[:], true)
	c.text(2, &m.Name, true)
	list(c, 3, &m.Members, MaxGroupMembers, func(id MemberID) ([]byte, error) { return id[:], nil }, parseMemberID)
}

func parseMemberID(b []byte) (id MemberID, err error) {
	if len(b) != len(id) {
		return id, ErrMalformed
	}
	copy(id[:], b)
	return id, nil
}

// GroupGone withdraws a group.
type GroupGone struct {
	Group GroupID
}

// Type implements Message.
func (*GroupGone) Type() Type { return TypeGroupGone }

func (m *GroupGone) fields(c *codec) { c.array(1, m.Group[:], true) }
