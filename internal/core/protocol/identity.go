package protocol

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// ErrUntrusted is the cause of every failed check of a signature or an identity.
var ErrUntrusted = errors.New("identity check failed")

// Algorithm names a signature algorithm. Every key carries it, so another algorithm can join later.
type Algorithm uint16

// AlgEd25519 is the only signature algorithm of version 1.
const AlgEd25519 Algorithm = 1

// maxKey bounds an encoded key and maxSignature a signature; both leave room for post-quantum algorithms.
const (
	maxKey       = 8 << 10
	maxSignature = 8 << 10
)

// PublicKey identifies an installation: a client machine or a server.
type PublicKey struct {
	alg Algorithm
	key string
}

// Encode returns the algorithm in 2 bytes followed by the key.
func (k PublicKey) Encode() []byte {
	if k.IsZero() {
		return nil
	}
	return append(binary.BigEndian.AppendUint16(nil, uint16(k.alg)), k.key...)
}

// ParsePublicKey is the inverse of Encode. It refuses algorithms this build can not verify.
func ParsePublicKey(b []byte) (PublicKey, error) {
	if len(b) < 2 {
		return PublicKey{}, fmt.Errorf("%w: key of %d bytes", ErrMalformed, len(b))
	}
	k := PublicKey{alg: Algorithm(binary.BigEndian.Uint16(b)), key: string(b[2:])}
	if k.alg != AlgEd25519 || len(k.key) != ed25519.PublicKeySize {
		return PublicKey{}, fmt.Errorf("%w: key algorithm %d with %d bytes", ErrMalformed, k.alg, len(k.key))
	}
	return k, nil
}

// IsZero reports a missing key.
func (k PublicKey) IsZero() bool { return k == PublicKey{} }

// Machine returns the ID of the machine that holds this key.
func (k PublicKey) Machine() MachineID {
	return MachineID(sha256.Sum256(SigningInput(labelMachine, k.Encode())))
}

// Member returns the ID of the person whose first machine holds this key.
func (k PublicKey) Member() MemberID {
	return MemberID(sha256.Sum256(SigningInput(labelMember, k.Encode())))
}

// Verify checks a signature made for the given purpose.
func (k PublicKey) Verify(label string, data, signature []byte) error {
	if k.alg != AlgEd25519 || !ed25519.Verify(ed25519.PublicKey(k.key), SigningInput(label, data), signature) {
		return fmt.Errorf("%w: signature for %s", ErrUntrusted, label)
	}
	return nil
}

// Labels separate the purposes of hashes and signatures, so a signature never counts for another purpose.
const (
	labelMachine     = "machine id"
	labelMember      = "member id"
	labelGrant       = "grant"
	labelEndorsement = "endorsement"
)

// SigningInput returns what is signed or hashed for a purpose.
func SigningInput(label string, data []byte) []byte {
	return append([]byte("qrelay "+label+"\x00"), data...)
}

// PrivateKey is the secret half of a PublicKey. It never leaves the machine it was made on.
type PrivateKey struct {
	key ed25519.PrivateKey
}

// GenerateKey makes the key of a new installation.
func GenerateKey() (PrivateKey, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	return PrivateKey{key: key}, err
}

// ParsePrivateKey reads the form Encode wrote.
func ParsePrivateKey(b []byte) (PrivateKey, error) {
	if len(b) != 2+ed25519.SeedSize || Algorithm(binary.BigEndian.Uint16(b)) != AlgEd25519 {
		return PrivateKey{}, fmt.Errorf("%w: private key", ErrMalformed)
	}
	return PrivateKey{key: ed25519.NewKeyFromSeed(b[2:])}, nil
}

// Encode returns the key for storage on this machine.
func (k PrivateKey) Encode() []byte {
	return append(binary.BigEndian.AppendUint16(nil, uint16(AlgEd25519)), k.key.Seed()...)
}

// String keeps the key out of logs and error texts.
func (k PrivateKey) String() string { return "private key" }

// GoString keeps the key out of debug output.
func (k PrivateKey) GoString() string { return k.String() }

// Public returns the half that others may know.
func (k PrivateKey) Public() PublicKey {
	return PublicKey{alg: AlgEd25519, key: string(k.key.Public().(ed25519.PublicKey))}
}

// Sign signs data for one purpose.
func (k PrivateKey) Sign(label string, data []byte) []byte {
	return ed25519.Sign(k.key, SigningInput(label, data))
}

// MachineID is the hash of a machine's key. Whoever knows the ID recognizes the key.
type MachineID [sha256.Size]byte

// MemberID is the hash of the key of a person's first machine. It stays the same for all later machines.
type MemberID [sha256.Size]byte

var codeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// securityCode shows 125 bits in five groups of five, enough that nobody finds a second key with the same code.
func securityCode(id [sha256.Size]byte) string {
	s := codeEncoding.EncodeToString(id[:])[:25]
	return strings.Join([]string{s[:5], s[5:10], s[10:15], s[15:20], s[20:]}, "-")
}

// SecurityCode is the short form two people compare over another channel.
func (id MachineID) SecurityCode() string { return securityCode(id) }

// SecurityCode is the short form two people compare over another channel.
func (id MemberID) SecurityCode() string { return securityCode(id) }

// SameCode compares two security codes however people write them.
func SameCode(a, b string) bool { return plainCode(a) == plainCode(b) }

func plainCode(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
}

func (c *codec) publicKey(tag byte, k *PublicKey, required bool) {
	lo := 0
	if required {
		lo = 1
	}
	b := c.raw(tag, k.Encode(), lo, maxKey)
	if !c.decoding || len(b) == 0 {
		return
	}
	got, err := ParsePublicKey(b)
	if err != nil {
		c.fail(tag, "%v", err)
		return
	}
	*k = got
}
