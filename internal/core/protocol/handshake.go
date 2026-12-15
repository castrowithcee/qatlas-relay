package protocol

// Suite names the algorithms of a handshake besides the signature.
type Suite uint16

// SuiteV1 is the hybrid key exchange X25519 with ML-KEM-768, HKDF-SHA256 and AES-256-GCM.
const SuiteV1 Suite = 1

// Sizes of the key shares of SuiteV1.
const (
	X25519Size          = 32
	MLKEMKeySize        = 1184
	MLKEMCiphertextSize = 1088
)

// Hello opens a handshake. Its encoding and that of Reject stay the same in every version, so two sides without
// a common version still understand each other.
type Hello struct {
	Versions Range
	Suites   []Suite // in order of preference
	Random   [32]byte
	X25519   [X25519Size]byte
	MLKEM    []byte // encapsulation key
}

// Type implements Message.
func (*Hello) Type() Type { return TypeHello }

func (m *Hello) fields(c *codec) {
	c.versions(1, &m.Versions, true)
	list(c, 2, &m.Suites, 16, func(s Suite) ([]byte, error) { return []byte{byte(s >> 8), byte(s)}, nil },
		func(b []byte) (Suite, error) {
			if len(b) != 2 {
				return 0, ErrMalformed
			}
			return Suite(b[0])<<8 | Suite(b[1]), nil
		})
	c.array(3, m.Random[:], true)
	c.array(4, m.X25519[:], false)
	c.bytes(5, &m.MLKEM, 0, 4<<10)
}

// HelloReply names what the answering side chose. Everything after it is encrypted.
type HelloReply struct {
	Version Version
	Suite   Suite
	Random  [32]byte
	X25519  [X25519Size]byte
	MLKEM   []byte // ciphertext
}

// Type implements Message.
func (*HelloReply) Type() Type { return TypeHelloReply }

func (m *HelloReply) fields(c *codec) {
	c.uint16(1, (*uint16)(&m.Version), true)
	c.uint16(2, (*uint16)(&m.Suite), true)
	c.array(3, m.Random[:], true)
	c.array(4, m.X25519[:], true)
	c.bytes(5, &m.MLKEM, MLKEMCiphertextSize, MLKEMCiphertextSize)
}

// Intent says what a client wants from the server once both know each other.
type Intent uint16

// Intents of a client. A server and the two sides of a stream leave it empty.
const (
	IntentLogin Intent = 1
	IntentJoin  Intent = 2 // an unknown key with an invitation; only Join is allowed on the link
)

// Identity is what one side states about itself in Auth.
type Identity struct {
	Key     PublicKey
	Proof   MemberProof // streams only: the person the machine belongs to
	Intent  Intent      // client on a link only
	Release string      // release of the program, for display and update hints
}

func (m *Identity) fields(c *codec) {
	c.publicKey(1, &m.Key, true)
	nest(c, 2, optional{&m.Proof}, false)
	c.uint16(3, (*uint16)(&m.Intent), false)
	c.text(4, &m.Release, false)
}

// optional lets an absent proof encode to nothing instead of failing on its required root.
type optional struct{ *MemberProof }

func (o optional) fields(c *codec) {
	if !c.decoding && o.Root.IsZero() && len(o.Links) == 0 {
		return
	}
	o.MemberProof.fields(c)
}

// Auth proves the identity of its sender. Identity holds the encoded statement, because the signature covers
// exactly these bytes.
type Auth struct {
	Identity  []byte
	Signature []byte   // over the transcript up to and including Identity
	Finished  [32]byte // keyed with the handshake secret, over the transcript up to and including Signature
}

// Type implements Message.
func (*Auth) Type() Type { return TypeAuth }

func (m *Auth) fields(c *codec) {
	c.bytes(1, &m.Identity, 1, 48<<10)
	c.bytes(2, &m.Signature, 1, maxSignature)
	c.array(3, m.Finished[:], true)
}

// EncodeIdentity returns the bytes for Auth.Identity.
func EncodeIdentity(id Identity) ([]byte, error) { return encodeFields(&id) }

// DecodeIdentity reads Auth.Identity. Its content counts only after the signature was verified.
func DecodeIdentity(b []byte) (Identity, error) {
	var id Identity
	err := decodeFields(&id, b)
	return id, err
}

// Reject ends a handshake. Before Auth it is not authenticated: the receiver shows
// it, waits a bounded time and changes nothing else.
type Reject struct {
	Code          Code
	Versions      Range  // CodeVersion: what the rejecting side speaks
	NeededRelease string // CodeVersion: first release that would be accepted, when the rejecting side knows it
	RetryAfter    uint32 // CodeSlowDown: seconds
}

// Type implements Message.
func (*Reject) Type() Type { return TypeReject }

func (m *Reject) fields(c *codec) {
	c.code(1, &m.Code)
	c.versions(2, &m.Versions, false)
	c.text(3, &m.NeededRelease, false)
	c.uint32(4, &m.RetryAfter, false)
}
