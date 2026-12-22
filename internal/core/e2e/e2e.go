// Package e2e encrypts a stream between two clients. The server in between passes bytes on and can neither read
// nor change them, nor put itself in the place of one side.
package e2e

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Transport is the stream through the server. Nothing it delivers is trusted.
type Transport interface {
	io.ReadWriter
	CloseWrite() error
	// Reset cuts the stream. It does nothing once both directions ended.
	Reset(protocol.Code)
}

// DefaultTimeout bounds the handshake of a stream.
const DefaultTimeout = 15 * time.Second

// lingerTime is how long a refused peer may take to fetch the reason.
const lingerTime = 5 * time.Second

// maxData is the content of one record.
const maxData = 16 << 10

// First byte of every record after the handshake.
const (
	recordData   = 0
	recordEnd    = 1
	recordReject = 2
	recordResult = 3 // of a check, on streams of KindCheck alone
)

// ErrTruncated reports a stream that ended without the other client ending it.
var ErrTruncated = errors.New("stream was cut off on the way")

// Local is what this machine states about itself.
type Local struct {
	Key     protocol.PrivateKey
	Proof   protocol.MemberProof // empty while no machine of the person endorsed this one
	Release string
	Timeout time.Duration // 0 for DefaultTimeout
}

// Peer is the proven identity of the other client.
type Peer struct {
	Key     protocol.PublicKey
	Machine protocol.MachineID
	Member  protocol.MemberID // zero when a called machine has no proof
	Release string
}

// Conn is an encrypted stream. Read and Write may run at the same time.
type Conn struct {
	peer Peer
	raw  Transport

	reading sync.Mutex
	receive *handshake.Cipher
	pending []byte
	readErr error

	writing  sync.Mutex
	send     *handshake.Cipher
	writeErr error
}

// Open encrypts a stream this machine opened to a service of target. It fails when the other end does not hold
// the key of target. A refusal by the target shows as *handshake.RejectedError on the first Read.
func Open(raw Transport, local Local, kind protocol.StreamKind, target protocol.MachineID, service string) (*Conn, error) {
	var peer Peer
	cfg := local.config(kind, target, service)
	cfg.CheckPeer = func(id protocol.Identity) (err error) {
		if id.Key.Machine() != target {
			return fmt.Errorf("%w: another machine answered", protocol.ErrUntrusted)
		}
		peer, err = prove(id, false)
		return err
	}
	res, err := run(raw, local, func(c handshake.Conn) (*handshake.Result, error) { return handshake.Initiate(c, cfg) })
	if err != nil {
		return nil, err
	}
	return &Conn{peer: peer, raw: raw, send: res.Send, receive: res.Receive}, nil
}

// Accept encrypts a stream another machine opened to a service of this one. from is the machine the server
// named. allow decides on the proven peer and returns 0 or the code of the refusal, which the server can not see.
func Accept(raw Transport, local Local, kind protocol.StreamKind, service string, from protocol.MachineID,
	allow func(Peer) protocol.Code) (*Conn, error) {
	conn, err := respond(raw, local, kind, service, from)
	if conn == nil {
		return nil, err
	}
	code := protocol.CodeUntrusted
	if err == nil {
		if code = allow(conn.peer); code == 0 {
			return conn, nil
		}
		err = &RefusedError{Peer: conn.peer, Code: code}
	}
	conn.reject(code)
	return nil, err
}

// respond makes the handshake of the called side. It returns a connection with the error of a peer that could not prove
// who it is, so the caller can still answer it, and no connection where the handshake failed.
func respond(raw Transport, local Local, kind protocol.StreamKind, service string, from protocol.MachineID) (*Conn, error) {
	cfg := local.config(kind, local.Key.Public().Machine(), service)
	res, err := run(raw, local, func(c handshake.Conn) (*handshake.Result, error) { return handshake.Respond(c, cfg) })
	if err != nil {
		return nil, err
	}
	conn := &Conn{raw: raw, send: res.Send, receive: res.Receive}
	conn.peer, err = prove(res.Peer, true)
	if err == nil && conn.peer.Machine != from {
		err = fmt.Errorf("%w: the server named another machine", protocol.ErrUntrusted)
	}
	return conn, err
}

// RefusedError reports a proven peer that this machine turned away.
type RefusedError struct {
	Peer Peer
	Code protocol.Code
}

func (e *RefusedError) Error() string { return "stream refused: " + e.Code.String() }

func (l Local) config(kind protocol.StreamKind, target protocol.MachineID, service string) handshake.Config {
	return handshake.Config{Purpose: handshake.Stream, Prologue: protocol.StreamPrologue(kind, target, service),
		Key: l.Key, Proof: l.Proof, Release: l.Release}
}

// prove turns a signed identity into a peer and checks to which person the machine belongs.
func prove(id protocol.Identity, required bool) (Peer, error) {
	p := Peer{Key: id.Key, Machine: id.Key.Machine(), Release: id.Release}
	if !required && id.Proof.Root.IsZero() {
		return p, nil
	}
	var err error
	p.Member, err = id.Proof.Verify(id.Key)
	return p, err
}

// run bounds a handshake in time and ends the stream when it fails.
func run(raw Transport, local Local, shake func(handshake.Conn) (*handshake.Result, error)) (*handshake.Result, error) {
	timeout := local.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	timer := time.AfterFunc(timeout, func() { raw.Reset(protocol.CodeTimeout) })
	res, err := shake(messages{raw})
	stopped := timer.Stop()
	if err != nil {
		hangUp(raw)
		return nil, err
	}
	if !stopped {
		return nil, errors.New("handshake took too long")
	}
	return res, nil
}

// hangUp ends the stream behind a refusal that may still be on its way; cutting at once would discard it.
func hangUp(raw Transport) {
	if raw.CloseWrite() != nil {
		raw.Reset(protocol.CodeUntrusted)
		return
	}
	time.AfterFunc(lingerTime, func() { raw.Reset(protocol.CodeUntrusted) })
}

// messages puts the length in front of every handshake message and record.
type messages struct{ raw Transport }

func (m messages) WriteMessage(b []byte) error {
	if len(b) > 1<<16-1 {
		return fmt.Errorf("%w: message of %d bytes", protocol.ErrMalformed, len(b))
	}
	_, err := m.raw.Write(append(binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(b)), uint16(len(b))), b...))
	return err
}

func (m messages) ReadMessage() ([]byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(m.raw, head[:]); err != nil {
		return nil, cutOff(err)
	}
	b := make([]byte, binary.BigEndian.Uint16(head[:]))
	_, err := io.ReadFull(m.raw, b)
	return b, cutOff(err)
}

// cutOff words an end of the raw stream, which is never a regular end of the encrypted one.
func cutOff(err error) error {
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return ErrTruncated
	}
	return err
}

// Peer returns who is on the other end.
func (c *Conn) Peer() Peer { return c.peer }

// Read returns io.EOF only when the other client ended its direction.
func (c *Conn) Read(p []byte) (int, error) {
	c.reading.Lock()
	defer c.reading.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	if len(c.pending) == 0 && c.readErr == nil {
		c.pending, c.readErr = c.readRecord()
		if c.readErr != nil && c.readErr != io.EOF {
			c.raw.Reset(protocol.CodeProtocol)
		}
	}
	if len(c.pending) == 0 {
		return 0, c.readErr
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *Conn) readRecord() ([]byte, error) {
	record, err := messages{c.raw}.ReadMessage()
	if err != nil {
		return nil, err
	}
	plain, err := c.receive.Open(record[:0], record)
	if err != nil {
		return nil, err
	}
	switch {
	case len(plain) > 1 && len(plain) <= 1+maxData && plain[0] == recordData:
		return plain[1:], nil
	case len(plain) == 1 && plain[0] == recordEnd:
		return nil, io.EOF
	case len(plain) > 1 && plain[0] == recordReject:
		if m, err := protocol.Decode(plain[1:]); err == nil {
			if r, ok := m.(*protocol.Reject); ok {
				return nil, &handshake.RejectedError{Reject: *r}
			}
		}
	}
	return nil, fmt.Errorf("%w: record", protocol.ErrMalformed)
}

// Write encrypts p. After an error the stream takes nothing more.
func (c *Conn) Write(p []byte) (int, error) {
	c.writing.Lock()
	defer c.writing.Unlock()
	sent := 0
	for sent < len(p) {
		n := min(len(p)-sent, maxData)
		if err := c.writeRecord(recordData, p[sent:sent+n]); err != nil {
			return sent, err
		}
		sent += n
	}
	return sent, nil
}

func (c *Conn) writeRecord(kind byte, content []byte) error {
	if c.writeErr != nil {
		return c.writeErr
	}
	record := make([]byte, 2, 2+1+len(content)+handshake.Overhead)
	record = append(append(record, kind), content...)
	sealed, err := c.send.Seal(record[2:2], record[2:])
	if err == nil {
		binary.BigEndian.PutUint16(record, uint16(len(sealed)))
		_, err = c.raw.Write(record[:2+len(sealed)])
	}
	c.writeErr = err
	return err
}

// CloseWrite ends this direction. The other one goes on.
func (c *Conn) CloseWrite() error { return c.finish(recordEnd, nil) }

func (c *Conn) finish(kind byte, content []byte) error {
	c.writing.Lock()
	defer c.writing.Unlock()
	if c.writeErr == io.ErrClosedPipe {
		return nil
	}
	if err := c.writeRecord(kind, content); err != nil {
		return err
	}
	c.writeErr = io.ErrClosedPipe
	return c.raw.CloseWrite()
}

func (c *Conn) reject(code protocol.Code) {
	b, err := protocol.Encode(&protocol.Reject{Code: code})
	if err == nil {
		err = c.finish(recordReject, b)
	}
	if err != nil {
		c.raw.Reset(protocol.CodeUntrusted)
		return
	}
	time.AfterFunc(lingerTime, func() { c.raw.Reset(protocol.CodeUntrusted) })
}

// Close cuts the stream unless both directions already ended.
func (c *Conn) Close() error {
	c.raw.Reset(protocol.CodeCanceled)
	return nil
}
