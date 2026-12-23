package protocol

// OpenService is the message inside FrameOpen for a stream to a service. The client sends it to the server,
// and the server passes it on to the machine that shares the service.
type OpenService struct {
	Target  MachineID
	Service string
	From    MachineID // set by the server on the way to Target, as a hint until the handshake proves it
}

// Type implements Message.
func (*OpenService) Type() Type { return TypeOpenService }

func (m *OpenService) fields(c *codec) {
	c.array(1, m.Target[:], true)
	c.text(2, &m.Service, true)
	c.array(3, m.From[:], false)
}

// StreamPrologue binds the handshake of a stream to its purpose: kind, target and service. Both clients build
// it themselves, the target with its own ID, so a server that redirects a stream breaks the handshake.
func StreamPrologue(kind StreamKind, target MachineID, service string) []byte {
	return append(append([]byte{byte(kind)}, target[:]...), service...)
}

// OK answers a request that was carried out.
type OK struct {
	Request uint32
}

// Type implements Message.
func (*OK) Type() Type { return TypeOK }

func (m *OK) fields(c *codec) { c.uint32(1, &m.Request, true) }

// Failed answers a request that was not carried out.
type Failed struct {
	Request uint32
	Code    Code
}

// Type implements Message.
func (*Failed) Type() Type { return TypeFailed }

func (m *Failed) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.code(2, &m.Code)
}

// Welcome is the first message of the server after a login. The server sends it again when something in it changes.
type Welcome struct {
	Relay       string // name of the relay
	Operator    string // name of the person who runs it
	Release     string // release of the server
	Member      MemberID
	MemberName  string
	MachineName string
	MaxStreams  uint32 // streams the client may have open at once
	// OperatorMember is the person the operator declared to be; empty when there is none.
	OperatorMember MemberID
	// NeededRelease is the release the client needs soon, because a coming release of the server drops the version in
	// use. It is empty while nothing is planned, and older clients pass over it.
	NeededRelease string
	// HistoryDays says that the server keeps a history of connections and for how many days it keeps an entry. It is 0
	// without a history, and older clients pass over it.
	HistoryDays uint32
}

// MaxHistoryDays bounds how long a server can keep its history.
const MaxHistoryDays = 3650

// Type implements Message.
func (*Welcome) Type() Type { return TypeWelcome }

func (m *Welcome) fields(c *codec) {
	c.text(1, &m.Relay, true)
	c.text(2, &m.Operator, true)
	c.text(3, &m.Release, true)
	c.array(4, m.Member[:], true)
	c.text(5, &m.MemberName, true)
	c.text(6, &m.MachineName, true)
	c.uint32(7, &m.MaxStreams, true)
	c.array(8, m.OperatorMember[:], false)
	c.text(optionalTag, &m.NeededRelease, false)
	c.uint32(optionalTag+1, &m.HistoryDays, false)
	if c.err == nil && m.HistoryDays > MaxHistoryDays {
		c.fail(optionalTag+1, "%d days", m.HistoryDays)
	}
}

// Join redeems an invitation for the key that the handshake just proved.
type Join struct {
	Request     uint32
	Secret      InviteSecret
	MachineName string
}

// Type implements Message.
func (*Join) Type() Type { return TypeJoin }

func (m *Join) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.array(2, m.Secret[:], true)
	c.text(3, &m.MachineName, true)
}

// Joined answers Join: the key is admitted, the client connects again and logs in.
type Joined struct {
	Request uint32
	Member  MemberID
	Waiting bool // the person has other machines, one of them has to endorse this one
}

// Type implements Message.
func (*Joined) Type() Type { return TypeJoined }

func (m *Joined) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.array(2, m.Member[:], true)
	c.flag(3, &m.Waiting)
}

// Synced ends the full state that the server sends after Welcome. What it did not name does not exist.
type Synced struct{}

// Type implements Message.
func (*Synced) Type() Type { return TypeSynced }

func (*Synced) fields(*codec) {}

// MemberSeen introduces a person the receiver may see, or changes the name.
type MemberSeen struct {
	Root PublicKey // key of the person's first machine; the member ID follows from it
	Name string
}

// Type implements Message.
func (*MemberSeen) Type() Type { return TypeMemberSeen }

func (m *MemberSeen) fields(c *codec) {
	c.publicKey(1, &m.Root, true)
	c.text(2, &m.Name, true)
}

// MemberGone withdraws a person and all their machines.
type MemberGone struct {
	Member MemberID
}

// Type implements Message.
func (*MemberGone) Type() Type { return TypeMemberGone }

func (m *MemberGone) fields(c *codec) { c.array(1, m.Member[:], true) }

// MachineSeen introduces a machine of a visible person, or changes its state. The receiver counts it to the
// person only when the links prove it.
type MachineSeen struct {
	Member MemberID
	Key    PublicKey
	Name   string
	Online bool
	Links  []Signed // endorsements from the person's first machine to this one
}

// Type implements Message.
func (*MachineSeen) Type() Type { return TypeMachineSeen }

func (m *MachineSeen) fields(c *codec) {
	c.array(1, m.Member[:], true)
	c.publicKey(2, &m.Key, true)
	c.text(3, &m.Name, true)
	c.flag(4, &m.Online)
	nested(c, 5, &m.Links, maxLinks)
}

// MachineGone withdraws a machine.
type MachineGone struct {
	Machine MachineID
}

// Type implements Message.
func (*MachineGone) Type() Type { return TypeMachineGone }

func (m *MachineGone) fields(c *codec) { c.array(1, m.Machine[:], true) }

// Services replaces the names of the services the sending machine shares. What is behind a name stays local.
type Services struct {
	Request uint32
	Names   []string
}

// MaxServices bounds the services one machine shares.
const MaxServices = 256

// Type implements Message.
func (*Services) Type() Type { return TypeServices }

func (m *Services) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	list(c, 2, &m.Names, MaxServices, func(s string) ([]byte, error) { return []byte(s), checkName(s) },
		func(b []byte) (string, error) { return string(b), checkName(string(b)) })
}

// GrantPut hands the server a grant that the sending machine signed.
type GrantPut struct {
	Request uint32
	Grant   Signed
}

// Type implements Message.
func (*GrantPut) Type() Type { return TypeGrantPut }

func (m *GrantPut) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	nest(c, 2, &m.Grant, true)
}

// GrantSeen shows a grant to the machine that gave it and to the machines it is for.
type GrantSeen struct {
	Owner PublicKey // key of the machine that shares the service
	Grant Signed
}

// Type implements Message.
func (*GrantSeen) Type() Type { return TypeGrantSeen }

func (m *GrantSeen) fields(c *codec) {
	c.publicKey(1, &m.Owner, true)
	nest(c, 2, &m.Grant, true)
}

// GrantRevoke withdraws a grant of the sending machine.
type GrantRevoke struct {
	Request uint32
	Grant   GrantID
}

// Type implements Message.
func (*GrantRevoke) Type() Type { return TypeGrantRevoke }

func (m *GrantRevoke) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.array(2, m.Grant[:], true)
}

// GrantGone tells that a grant was revoked, by its owner or by the operator. It needs no signature, because it
// only takes away.
type GrantGone struct {
	Grant      GrantID
	ByOperator bool
}

// Type implements Message.
func (*GrantGone) Type() Type { return TypeGrantGone }

func (m *GrantGone) fields(c *codec) {
	c.array(1, m.Grant[:], true)
	c.flag(2, &m.ByOperator)
}

// EndorseRequest asks the machines of a person whether a new machine is theirs.
type EndorseRequest struct {
	Machine PublicKey
	Name    string
}

// Type implements Message.
func (*EndorseRequest) Type() Type { return TypeEndorseRequest }

func (m *EndorseRequest) fields(c *codec) {
	c.publicKey(1, &m.Machine, true)
	c.text(2, &m.Name, true)
}

// Endorse hands the server the signed endorsement of a new machine.
type Endorse struct {
	Request     uint32
	Endorsement Signed
}

// Type implements Message.
func (*Endorse) Type() Type { return TypeEndorse }

func (m *Endorse) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	nest(c, 2, &m.Endorsement, true)
}

// Leave removes machines of the sending person from the relay: one, or all of them with the person.
type Leave struct {
	Request uint32
	Machine MachineID // empty when Person is set
	Person  bool
}

// Type implements Message.
func (*Leave) Type() Type { return TypeLeave }

func (m *Leave) fields(c *codec) {
	c.uint32(1, &m.Request, true)
	c.array(2, m.Machine[:], false)
	c.flag(3, &m.Person)
	if c.err == nil && m.Person == (m.Machine != MachineID{}) {
		c.fail(3, "either one machine or the person")
	}
}
