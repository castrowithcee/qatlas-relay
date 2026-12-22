package client

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Reach connects to a service of another machine through the relay. The caller takes target from a right or from what
// it stored about one, never from a name, because only the ID proves who answers. ctx bounds the connecting alone. The
// target decides last: its refusal shows as *handshake.RejectedError on the first Read.
func (c *Client) Reach(ctx context.Context, target protocol.MachineID, service string) (*e2e.Conn, error) {
	out, err := c.reach(ctx, protocol.KindTCP, target, service)
	if err != nil {
		return nil, unreached(err)
	}
	return out, nil
}

func (c *Client) reach(ctx context.Context, kind protocol.StreamKind, target protocol.MachineID, service string) (*e2e.Conn, error) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return nil, errOffline
	}
	body, err := protocol.Encode(&protocol.OpenService{Target: target, Service: service})
	if err != nil {
		return nil, err
	}
	stream, err := conn.session.Open(kind, body)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { stream.Reset(protocol.CodeCanceled) })
	out, err := e2e.Open(stream, e2e.Local{Key: c.key, Proof: c.Proof(), Release: c.release}, kind, target, service)
	if !stop() {
		return nil, ctx.Err()
	}
	return out, err
}

// unreached words why a stream to a service did not come about.
func unreached(err error) error {
	var cut *mux.Error
	switch {
	case errors.Is(err, protocol.ErrUntrusted):
		return &core.Error{Code: output.CodeUnreachable, Message: "another machine answered in the place of the one with the service",
			NextStep: "Tell the operator of the relay."}
	case !errors.As(err, &cut):
		return err
	case cut.Link:
		return errOffline
	case cut.Code == protocol.CodeRefused:
		return &core.Error{Code: output.CodeNotFound, Message: "this machine has no right to such a service",
			NextStep: "See the rights with: qrelay right list"}
	case cut.Code == protocol.CodeOffline:
		return &core.Error{Code: output.CodeUnreachable, Message: "the machine with the service is not connected to the relay",
			NextStep: "Try again when it is."}
	case cut.Code == protocol.CodeTooManyStreams:
		return &core.Error{Code: output.CodeUnreachable, Message: "the limit of connections at the same time is reached, yours at the relay or that of a machine",
			NextStep: "End one of them, or ask the operator of the relay."}
	}
	return &core.Error{Code: output.CodeUnreachable, Message: "the service cannot be reached: " + cut.Code.String(), NextStep: "Try again later."}
}
