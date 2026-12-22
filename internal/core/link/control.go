package link

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// maxControl is the size of the largest control message with its type.
const maxControl = protocol.MaxMessage + 2

// Control carries messages over the control stream, each behind its length in 4 bytes.
type Control struct {
	// Version is what both sides agreed on; empty counts as version 1. Write refuses messages of a later one.
	Version protocol.Version

	stream  io.ReadWriter
	writing sync.Mutex
}

// NewControl uses stream, which belongs to it from now on.
func NewControl(stream io.ReadWriter) *Control { return &Control{stream: stream} }

// Write sends one message. It may be called from several goroutines.
func (c *Control) Write(m protocol.Message) error {
	if !c.Has(m) {
		return fmt.Errorf("message type %d needs protocol version %d", m.Type(), protocol.Since(m.Type()))
	}
	b, err := protocol.Encode(m)
	if err != nil {
		return err
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err = c.stream.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...))
	return err
}

// Has reports whether the version of the connection has messages like m.
func (c *Control) Has(m protocol.Message) bool {
	return protocol.Since(m.Type()) <= max(1, c.Version)
}

// Read returns the next message and passes over those of a type this build does not know.
func (c *Control) Read() (protocol.Message, error) {
	for {
		var size [4]byte
		if _, err := io.ReadFull(c.stream, size[:]); err != nil {
			return nil, err
		}
		n := binary.BigEndian.Uint32(size[:])
		if n > maxControl {
			return nil, fmt.Errorf("%w: control message of %d bytes", protocol.ErrMalformed, n)
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(c.stream, b); err != nil {
			return nil, err
		}
		m, err := protocol.Decode(b)
		var unknown *protocol.UnknownTypeError
		if errors.As(err, &unknown) {
			continue
		}
		return m, err
	}
}
