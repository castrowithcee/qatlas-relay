package protocol

// MaxReason bounds the reason of an access request, in bytes.
const MaxReason = 256

// AccessID is a random number that the asking client picks for an access request.
type AccessID [16]byte

// AccessState says where an access request stands. None of them is a right or proves one.
type AccessState uint16

// States of an access request.
const (
	AccessOpen      AccessState = 1
	AccessFulfilled AccessState = 2 // the asked person says that the right was given
	AccessDeclined  AccessState = 3
	AccessWithdrawn AccessState = 4
	AccessExpired   AccessState = 5
)

// AccessAsk asks a person for a right to one of their services.
type AccessAsk struct {
	Request uint32
	Access  AccessID
	Asked   MemberID
	For     MemberID // who gets the right; the sending person or somebody else
	Service string   // free text, because the sender does not see the services of Asked
	Reason  string
}

// Type implements Message.
func (*AccessAsk) Type() Type { return TypeAccessAsk }

func (m *AccessAsk) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.array(2, m.Access[:], true)
	c.array(3, m.Asked[:], true)
	c.array(4, m.For[:], true)
	c.text(5, &m.Service, true)
	c.textUpTo(6, &m.Reason, false, MaxReason)
}

// AccessEnd ends an open access request: the asked person fulfilled or declined it, or who asked withdraws it.
type AccessEnd struct {
	Request uint32
	Access  AccessID
	State   AccessState
}

// Type implements Message.
func (*AccessEnd) Type() Type { return TypeAccessEnd }

func (m *AccessEnd) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.array(2, m.Access[:], true)
	c.accessState(3, &m.State, AccessFulfilled, AccessWithdrawn)
}

// AccessSeen shows an access request to the person who asked and to the asked one, or changes it. All of it is the word
// of the server. The names are in it because nobody else introduces the persons once the request has ended.
type AccessSeen struct {
	Access  AccessID
	Asker   AccessPerson
	Asked   AccessPerson
	For     AccessPerson
	Service string
	Reason  string
	State   AccessState
	Created uint64 // Unix seconds, like the following
	Expires uint64
	Ended   uint64 // 0 while it is open
}

// AccessPerson is a person in an AccessSeen.
type AccessPerson struct {
	Member MemberID
	Name   string
}

func (p *AccessPerson) fields(c *codec) {
	c.array(1, p.Member[:], true)
	c.text(2, &p.Name, true)
}

// Type implements Message.
func (*AccessSeen) Type() Type { return TypeAccessSeen }

func (m *AccessSeen) fields(c *codec) {
	c.array(1, m.Access[:], true)
	nest(c, 2, &m.Asker, true)
	nest(c, 3, &m.Asked, true)
	nest(c, 4, &m.For, true)
	c.text(5, &m.Service, true)
	c.textUpTo(6, &m.Reason, false, MaxReason)
	c.accessState(7, &m.State, AccessOpen, AccessExpired)
	c.uint64(8, &m.Created, true)
	c.uint64(9, &m.Expires, true)
	c.uint64(10, &m.Ended, false)
	if c.err == nil && (m.State == AccessOpen) != (m.Ended == 0) {
		c.fail(10, "an end that does not fit the state")
	}
}

// AccessGone withdraws an access request: it ended long ago, or one of the persons left the relay.
type AccessGone struct {
	Access AccessID
}

// Type implements Message.
func (*AccessGone) Type() Type { return TypeAccessGone }

func (m *AccessGone) fields(c *codec) { c.array(1, m.Access[:], true) }

func (c *codec) accessState(tag byte, v *AccessState, lo, hi AccessState) {
	c.uint16(tag, (*uint16)(v), true)
	if *v < lo || *v > hi {
		c.fail(tag, "state %d", *v)
	}
}
