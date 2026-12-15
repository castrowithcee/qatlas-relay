// Package control is the local channel between a running role and the programs of the people who manage it. The
// running role owns its state alone, so every request to manage it goes through this channel and is answered by
// the process of the role. Whom the channel admits is up to its listener; who is admitted may manage.
//
// A connection carries one request and one answer, each a line of JSON. Program and client come from the same
// release except for the moment between an update and the restart of the role.
package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
)

const (
	maxMessage = 4 << 20
	// timeout bounds a connection on both ends, so neither waits forever for the other.
	timeout = 10 * time.Second
	// joinTimeout leaves room for the connections that a join makes one after the other, and for an export.
	joinTimeout = 2 * time.Minute
)

// Operation names a request.
type Operation string

// OpStatus asks for the Status of the role.
const OpStatus Operation = "status"

// limit bounds the answer. An export holds the whole server.
func (o Operation) limit() int64 {
	if o == OpExport {
		return 1 << 30
	}
	return maxMessage
}

func (o Operation) timeout() time.Duration {
	if o == OpJoin || o == OpExport {
		return joinTimeout
	}
	return timeout
}

// Status is what a running role says about itself.
type Status struct {
	// Format is the version of the database format in use.
	Format int `json:"format"`
	// Connection is what a client does about its connection to the relay.
	Connection client.Status `json:"connection"`
}

type request struct {
	Operation Operation       `json:"operation"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type answer struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *core.Error     `json:"error,omitempty"`
}

// Handlers answer the requests by their operation. An error that is no *core.Error reaches the caller as a failure
// without a code of its own.
type Handlers map[Operation]func(ctx context.Context, arguments json.RawMessage) (any, error)

// Serve answers requests on l until ctx ends, and closes l.
func Serve(ctx context.Context, l net.Listener, handlers Handlers) error {
	ctx, cancel := context.WithCancel(ctx)
	var open sync.WaitGroup
	defer open.Wait()
	defer cancel()
	defer context.AfterFunc(ctx, func() { _ = l.Close() })()
	defer l.Close()
	for {
		conn, err := l.Accept()
		switch {
		case ctx.Err() != nil:
			if err == nil {
				_ = conn.Close()
			}
			return nil
		case errors.Is(err, localipc.ErrRefused):
			continue
		case err != nil:
			return err
		}
		open.Go(func() { handlers.serve(ctx, conn) })
	}
}

func (h Handlers) serve(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	limit := time.AfterFunc(timeout, cancel)
	defer limit.Stop()
	var req request
	if err := read(conn, &req, maxMessage); err != nil {
		return
	}
	limit.Reset(req.Operation.timeout())
	// The caller is gone if this fails.
	_ = write(conn, h.answer(ctx, req))
}

func (h Handlers) answer(ctx context.Context, req request) answer {
	handle, ok := h[req.Operation]
	if !ok {
		return answer{Error: &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("the running qrelay does not know the request %q", req.Operation),
			NextStep: "Restart it, so it runs the installed version."}}
	}
	result, err := handle(ctx, req.Arguments)
	var raw []byte
	if err == nil {
		raw, err = json.Marshal(result)
	}
	if err == nil {
		return answer{Result: raw}
	}
	var e *core.Error
	if !errors.As(err, &e) {
		e = &core.Error{Code: output.CodeRuntime, Message: err.Error(), NextStep: "Check the cause and try again."}
	}
	return answer{Error: e}
}

// Dialer connects to a running role.
type Dialer func(ctx context.Context) (net.Conn, error)

// Call sends one request and decodes the result into result.
func Call(ctx context.Context, dial Dialer, op Operation, arguments, result any) error {
	ctx, cancel := context.WithTimeout(ctx, op.timeout())
	defer cancel()
	conn, err := dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	req := request{Operation: op}
	if arguments != nil {
		if req.Arguments, err = json.Marshal(arguments); err != nil {
			return err
		}
	}
	var got answer
	if err := write(conn, req); err != nil {
		return noAnswer(err)
	}
	if err := read(conn, &got, op.limit()); err != nil {
		return noAnswer(err)
	}
	if got.Error != nil {
		return got.Error
	}
	return json.Unmarshal(got.Result, result)
}

func noAnswer(err error) error { return fmt.Errorf("the running qrelay did not answer: %w", err) }

func write(w io.Writer, v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(line, '\n'))
	return err
}

func read(r io.Reader, v any, limit int64) error {
	line, err := bufio.NewReader(io.LimitReader(r, limit)).ReadBytes('\n')
	if err != nil {
		return err
	}
	return json.Unmarshal(line, v)
}
