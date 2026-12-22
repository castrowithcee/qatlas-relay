package e2e

import (
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// AcceptCheck answers a check of service. check decides on the proven peer and returns 0 for a service that takes
// connections, or else the code. Every result is one record of the same size followed by the end of the direction, so
// the server can not tell them apart.
func AcceptCheck(raw Transport, local Local, service string, from protocol.MachineID, check func(Peer) protocol.Code) error {
	conn, err := respond(raw, local, protocol.KindCheck, service, from)
	if conn == nil {
		return err
	}
	code := protocol.CodeUntrusted
	if err == nil {
		code = check(conn.peer)
	}
	if err := conn.finish(recordResult, binary.BigEndian.AppendUint16(nil, uint16(code))); err != nil {
		raw.Reset(protocol.CodeUntrusted)
		return err
	}
	time.AfterFunc(lingerTime, func() { raw.Reset(protocol.CodeCanceled) })
	return nil
}

// Result reads the answer to a check, and the end of the stream behind it. 0 means that the service takes connections.
func (c *Conn) Result() (protocol.Code, error) {
	c.reading.Lock()
	defer c.reading.Unlock()
	record, err := messages{c.raw}.ReadMessage()
	if err != nil {
		return 0, err
	}
	plain, err := c.receive.Open(record[:0], record)
	if err != nil {
		return 0, err
	}
	if len(plain) != 3 || plain[0] != recordResult {
		return 0, fmt.Errorf("%w: record", protocol.ErrMalformed)
	}
	// The result is proven, so an end that does not come only matters to the stream.
	_, _ = io.Copy(io.Discard, c.raw)
	return protocol.Code(binary.BigEndian.Uint16(plain[1:])), nil
}
