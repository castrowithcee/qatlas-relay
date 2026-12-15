// Package handshake authenticates two qrelay installations to each other and agrees on keys nobody in between
// knows. It follows TLS 1.3: a hybrid key exchange of X25519 and ML-KEM-768, then a signature and a MAC of each
// side over everything said before. The same handshake protects a link to a server and a stream between clients.
package handshake

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"slices"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Purpose separates the handshakes, so nothing said in one counts in another.
type Purpose string

// Purposes of version 1.
const (
	Link   Purpose = "link"
	Stream Purpose = "stream"
)

// Conn moves whole messages in order. Nothing it delivers is trusted.
type Conn interface {
	ReadMessage() ([]byte, error)
	WriteMessage([]byte) error
}

// Config describes this side.
type Config struct {
	Purpose  Purpose
	Prologue []byte // what both sides must agree on besides the handshake itself
	Key      protocol.PrivateKey
	Proof    protocol.MemberProof
	Intent   protocol.Intent
	Release  string
	Versions protocol.Range // empty for protocol.Supported
	// CheckPeer decides on the initiating side whether the other one is the wanted one. An error ends the
	// handshake before this side tells who it is. The answering side judges the Result instead.
	CheckPeer func(protocol.Identity) error
}

// Result is a finished handshake. Peer is proven to hold its key; whether that key is welcome is another matter.
type Result struct {
	Peer    protocol.Identity
	Version protocol.Version
	Send    *Cipher
	Receive *Cipher
}

// RejectedError carries the refusal of the other side, which has not proven who it is.
type RejectedError struct {
	protocol.Reject
}

func (e *RejectedError) Error() string { return "rejected by the other side: " + e.Code.String() }

type role string

const (
	initiator role = "i"
	responder role = "r"
)

func (r role) other() role {
	if r == initiator {
		return responder
	}
	return initiator
}

// state is what one side keeps while a handshake runs.
type state struct {
	conn       Conn
	cfg        Config
	me         role
	transcript hash.Hash
	secret     []byte
	finished   map[role][]byte
	send       *Cipher
	receive    *Cipher
}

func newState(conn Conn, cfg Config, me role) *state {
	if cfg.Versions == (protocol.Range{}) {
		cfg.Versions = protocol.Supported
	}
	s := &state{conn: conn, cfg: cfg, me: me, transcript: sha256.New(), finished: map[role][]byte{}}
	s.add([]byte(cfg.Purpose))
	s.add(cfg.Prologue)
	return s
}

func (s *state) add(part []byte) {
	_ = binary.Write(s.transcript, binary.BigEndian, uint32(len(part)))
	s.transcript.Write(part)
}

func (s *state) derive(name string) ([]byte, error) {
	info := "qrelay 1 " + string(s.cfg.Purpose) + " " + name + "\x00" + string(s.transcript.Sum(nil))
	return hkdf.Expand(sha256.New, s.secret, info, secretSize)
}

// ciphers sets both directions to the secrets of the given stage.
func (s *state) ciphers(stage string) error {
	var err error
	for _, r := range []role{initiator, responder} {
		secret, e := s.derive(string(r) + " " + stage)
		if e != nil {
			return e
		}
		target := &s.receive
		if r == s.me {
			target = &s.send
		}
		if *target, e = newCipher(secret); e != nil {
			err = e
		}
	}
	return err
}

// agree runs the key schedule after both key shares were exchanged.
func (s *state) agree(mlkemSecret, x25519Secret []byte) error {
	var err error
	if s.secret, err = hkdf.Extract(sha256.New, append(slices.Clone(mlkemSecret), x25519Secret...), nil); err != nil {
		return err
	}
	for _, r := range []role{initiator, responder} {
		if s.finished[r], err = s.derive(string(r) + " finished"); err != nil {
			return err
		}
	}
	return s.ciphers("hs")
}

// Initiate opens a handshake. Every error leaves the connection unusable.
func Initiate(conn Conn, cfg Config) (*Result, error) {
	s := newState(conn, cfg, initiator)
	version, err := s.openExchange()
	if err != nil {
		return nil, err
	}
	peer, err := s.readAuth()
	if err == nil && cfg.CheckPeer != nil {
		err = cfg.CheckPeer(peer)
	}
	if err != nil {
		return nil, s.refuse(err)
	}
	if err := s.writeAuth(); err != nil {
		return nil, err
	}
	return s.result(peer, version)
}

// Respond answers a handshake. Every error leaves the connection unusable.
func Respond(conn Conn, cfg Config) (*Result, error) {
	s := newState(conn, cfg, responder)
	version, err := s.answerExchange()
	if err != nil {
		return nil, s.refuse(err)
	}
	if err := s.writeAuth(); err != nil {
		return nil, err
	}
	peer, err := s.readAuth()
	if err != nil {
		return nil, err
	}
	return s.result(peer, version)
}

func (s *state) result(peer protocol.Identity, version protocol.Version) (*Result, error) {
	if err := s.ciphers("data"); err != nil {
		return nil, err
	}
	return &Result{Peer: peer, Version: version, Send: s.send, Receive: s.receive}, nil
}

func (s *state) openExchange() (protocol.Version, error) {
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return 0, err
	}
	kem, err := mlkem.GenerateKey768()
	if err != nil {
		return 0, err
	}
	hello := &protocol.Hello{Versions: s.cfg.Versions, Suites: []protocol.Suite{protocol.SuiteV1},
		MLKEM: kem.EncapsulationKey().Bytes()}
	copy(hello.X25519[:], x.PublicKey().Bytes())
	_, _ = rand.Read(hello.Random[:])
	if err := s.write(hello); err != nil {
		return 0, err
	}
	m, err := s.read()
	if err != nil {
		return 0, err
	}
	reply, ok := m.(*protocol.HelloReply)
	if !ok || reply.Suite != protocol.SuiteV1 || reply.Version < s.cfg.Versions.Min || reply.Version > s.cfg.Versions.Max {
		return 0, fmt.Errorf("%w: unexpected answer to hello", protocol.ErrMalformed)
	}
	kemSecret, err := kem.Decapsulate(reply.MLKEM)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", protocol.ErrMalformed, err)
	}
	xSecret, err := exchange(x, reply.X25519[:])
	if err != nil {
		return 0, err
	}
	return reply.Version, s.agree(kemSecret, xSecret)
}

// errSuite reports a peer that offers no algorithms this build knows.
var errSuite = errors.New("no common algorithms")

func (s *state) answerExchange() (protocol.Version, error) {
	m, err := s.read()
	if err != nil {
		return 0, err
	}
	hello, ok := m.(*protocol.Hello)
	if !ok {
		return 0, fmt.Errorf("%w: expected hello", protocol.ErrMalformed)
	}
	version, err := protocol.Negotiate(s.cfg.Versions, hello.Versions)
	if err != nil {
		return 0, err
	}
	if !slices.Contains(hello.Suites, protocol.SuiteV1) {
		return 0, errSuite
	}
	peerKEM, err := mlkem.NewEncapsulationKey768(hello.MLKEM)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", protocol.ErrMalformed, err)
	}
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return 0, err
	}
	xSecret, err := exchange(x, hello.X25519[:])
	if err != nil {
		return 0, err
	}
	kemSecret, ciphertext := peerKEM.Encapsulate()
	reply := &protocol.HelloReply{Version: version, Suite: protocol.SuiteV1, MLKEM: ciphertext}
	copy(reply.X25519[:], x.PublicKey().Bytes())
	_, _ = rand.Read(reply.Random[:])
	if err := s.write(reply); err != nil {
		return 0, err
	}
	return version, s.agree(kemSecret, xSecret)
}

func exchange(own *ecdh.PrivateKey, peer []byte) ([]byte, error) {
	key, err := ecdh.X25519().NewPublicKey(peer)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", protocol.ErrMalformed, err)
	}
	secret, err := own.ECDH(key) // refuses keys that force a known secret
	if err != nil {
		return nil, fmt.Errorf("%w: %v", protocol.ErrMalformed, err)
	}
	return secret, nil
}

func (s *state) authLabel(r role) string { return "auth " + string(s.cfg.Purpose) + " " + string(r) }

func (s *state) mac(r role) []byte {
	m := hmac.New(sha256.New, s.finished[r])
	m.Write(s.transcript.Sum(nil))
	return m.Sum(nil)
}

func (s *state) writeAuth() error {
	identity, err := protocol.EncodeIdentity(protocol.Identity{Key: s.cfg.Key.Public(), Proof: s.cfg.Proof,
		Intent: s.cfg.Intent, Release: s.cfg.Release})
	if err != nil {
		return err
	}
	auth := &protocol.Auth{Identity: identity}
	s.add(identity)
	auth.Signature = s.cfg.Key.Sign(s.authLabel(s.me), s.transcript.Sum(nil))
	s.add(auth.Signature)
	copy(auth.Finished[:], s.mac(s.me))
	s.add(auth.Finished[:])
	return s.writeSealed(auth)
}

func (s *state) readAuth() (protocol.Identity, error) {
	var none protocol.Identity
	record, err := s.conn.ReadMessage()
	if err != nil {
		return none, err
	}
	plain, err := s.receive.Open(nil, record)
	if err != nil {
		return none, err
	}
	m, err := decode(plain)
	if err != nil {
		return none, err
	}
	auth, ok := m.(*protocol.Auth)
	if !ok {
		return none, fmt.Errorf("%w: expected auth", protocol.ErrMalformed)
	}
	peer, err := protocol.DecodeIdentity(auth.Identity)
	if err != nil {
		return none, err
	}
	from := s.me.other()
	s.add(auth.Identity)
	if err := peer.Key.Verify(s.authLabel(from), s.transcript.Sum(nil), auth.Signature); err != nil {
		return none, err
	}
	s.add(auth.Signature)
	if !hmac.Equal(s.mac(from), auth.Finished[:]) {
		return none, fmt.Errorf("%w: handshake was changed", protocol.ErrUntrusted)
	}
	s.add(auth.Finished[:])
	return peer, nil
}

// write sends a message in the clear and adds it to the transcript.
func (s *state) write(m protocol.Message) error {
	b, err := protocol.Encode(m)
	if err != nil {
		return err
	}
	s.add(b)
	return s.conn.WriteMessage(b)
}

func (s *state) writeSealed(m protocol.Message) error {
	b, err := protocol.Encode(m)
	if err != nil {
		return err
	}
	if b, err = s.send.Seal(nil, b); err != nil {
		return err
	}
	return s.conn.WriteMessage(b)
}

// read receives a message in the clear and adds it to the transcript.
func (s *state) read() (protocol.Message, error) {
	b, err := s.conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	s.add(b)
	return decode(b)
}

func decode(b []byte) (protocol.Message, error) {
	m, err := protocol.Decode(b)
	if r, ok := m.(*protocol.Reject); ok && err == nil {
		return nil, &RejectedError{Reject: *r}
	}
	return m, err
}

// refuse tells the other side why, as far as that is any of its business, and returns the reason.
func (s *state) refuse(reason error) error {
	reject := &protocol.Reject{Code: protocol.CodeProtocol}
	var version *protocol.VersionError
	var unknown *protocol.UnknownTypeError
	var rejected *RejectedError
	switch {
	case errors.As(reason, &rejected):
		return reason
	case errors.As(reason, &version):
		reject = protocol.RejectVersion(s.cfg.Versions, version)
	case errors.Is(reason, errSuite):
		reject.Code = protocol.CodeUnsupported
	case errors.Is(reason, protocol.ErrUntrusted):
		reject.Code = protocol.CodeUntrusted
	case errors.Is(reason, protocol.ErrMalformed), errors.As(reason, &unknown), errors.Is(reason, ErrDecrypt):
	default:
		return reason // the connection itself failed
	}
	if s.send != nil {
		_ = s.writeSealed(reject)
	} else {
		_ = s.write(reject)
	}
	return reason
}
