package protocol

import "fmt"

// Signed is a statement together with its signature. Body keeps the exact signed bytes, so whoever passes a
// statement on does not need to understand it.
type Signed struct {
	Body      []byte
	Signature []byte
}

func (s *Signed) fields(c *codec) {
	c.bytes(1, &s.Body, 1, 4<<10)
	c.bytes(2, &s.Signature, 1, maxSignature)
}

// MaxGrants bounds the grants that one machine gives.
const MaxGrants = 1024

// GrantID names a grant. Its owner draws it at random.
type GrantID [16]byte

// Grant allows a member to reach one service of one machine. Only the machine that shares the service can sign
// it; the opposite direction needs its own grant.
type Grant struct {
	ID      GrantID
	Owner   MachineID // the machine that shares the service
	Service string
	Member  MemberID  // who may reach it
	Machine MachineID // optional: only this machine of the member
	Created uint64    // Unix seconds, for display only
}

func (g *Grant) fields(c *codec) {
	c.array(1, g.ID[:], true)
	c.array(2, g.Owner[:], true)
	c.text(3, &g.Service, true)
	c.array(4, g.Member[:], true)
	c.array(5, g.Machine[:], false)
	c.uint64(6, &g.Created, true)
}

// Allows reports whether the grant lets this machine of this member reach the service.
func (g *Grant) Allows(member MemberID, machine MachineID, service string) bool {
	return g.Member == member && g.Service == service && (g.Machine == MachineID{} || g.Machine == machine)
}

// SignGrant signs a grant with the key of the machine that shares the service.
func SignGrant(g Grant, owner PrivateKey) (Signed, error) {
	if g.Owner != owner.Public().Machine() {
		return Signed{}, fmt.Errorf("%w: grant of another machine", ErrUntrusted)
	}
	return sign(&g, labelGrant, owner)
}

// OpenGrant verifies a grant against the key of the machine that shares the service.
func OpenGrant(s Signed, owner PublicKey) (Grant, error) {
	var g Grant
	if err := open(s, &g, labelGrant, owner); err != nil {
		return Grant{}, err
	}
	if g.Owner != owner.Machine() {
		return Grant{}, fmt.Errorf("%w: grant of another machine", ErrUntrusted)
	}
	return g, nil
}

// Endorsement is the statement of a person's machine that another machine belongs to the same person.
type Endorsement struct {
	Member  MemberID
	Signer  MachineID
	Machine PublicKey // the endorsed machine
	Created uint64    // Unix seconds, for display only
}

func (e *Endorsement) fields(c *codec) {
	c.array(1, e.Member[:], true)
	c.array(2, e.Signer[:], true)
	c.publicKey(3, &e.Machine, true)
	c.uint64(4, &e.Created, true)
}

// SignEndorsement signs an endorsement with the key of a machine that already belongs to the person.
func SignEndorsement(e Endorsement, signer PrivateKey) (Signed, error) {
	if e.Signer != signer.Public().Machine() {
		return Signed{}, fmt.Errorf("%w: endorsement of another machine", ErrUntrusted)
	}
	return sign(&e, labelEndorsement, signer)
}

// maxLinks bounds the endorsements between a person's first machine and the machine a proof is for.
const maxLinks = 16

// MemberProof shows which person a machine belongs to without trusting the server: the key of the person's
// first machine and the endorsements that lead from it to the machine in question.
type MemberProof struct {
	Root  PublicKey
	Links []Signed
}

func (p *MemberProof) fields(c *codec) {
	c.publicKey(1, &p.Root, true)
	nested(c, 2, &p.Links, maxLinks)
}

// Verify returns the person the machine belongs to.
func (p *MemberProof) Verify(machine PublicKey) (MemberID, error) {
	if p.Root.IsZero() {
		return MemberID{}, fmt.Errorf("%w: no proof of membership", ErrUntrusted)
	}
	member, last := p.Root.Member(), p.Root
	if len(p.Links) > maxLinks {
		return MemberID{}, fmt.Errorf("%w: %d endorsements", ErrUntrusted, len(p.Links))
	}
	for _, s := range p.Links {
		var e Endorsement
		if err := open(s, &e, labelEndorsement, last); err != nil {
			return MemberID{}, err
		}
		if e.Member != member || e.Signer != last.Machine() {
			return MemberID{}, fmt.Errorf("%w: endorsement out of place", ErrUntrusted)
		}
		last = e.Machine
	}
	if last != machine {
		return MemberID{}, fmt.Errorf("%w: proof is for another machine", ErrUntrusted)
	}
	return member, nil
}

func sign(m message, label string, key PrivateKey) (Signed, error) {
	body, err := encodeFields(m)
	if err != nil {
		return Signed{}, err
	}
	return Signed{Body: body, Signature: key.Sign(label, body)}, nil
}

// open verifies before it decodes, so nothing unsigned is interpreted.
func open(s Signed, m message, label string, key PublicKey) error {
	if err := key.Verify(label, s.Body, s.Signature); err != nil {
		return err
	}
	return decodeFields(m, s.Body)
}
