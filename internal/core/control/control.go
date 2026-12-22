// Package control is the local channel between a running role and the programs of the people who manage it. The
// running role owns its state alone, so every request to manage it goes through this channel and is answered by
// the process of the role. Whom the channel admits is up to its listener; who is admitted may manage.
//
// A connection carries one request and one answer, each a line of JSON, and after OpConnect the data of a service.
// Program and client come from the same release except for the moment between an update and the restart of the role.
package control

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

const (
	maxMessage = 4 << 20
	// timeout bounds a connection on both ends, so neither waits forever for the other.
	timeout = 10 * time.Second
	// joinTimeout leaves room for the connections that a join makes one after the other, and for an export.
	joinTimeout = 2 * time.Minute
	// connectTimeout leaves room for the handshake with the other machine.
	connectTimeout = 30 * time.Second
)

// Operation names a request.
type Operation string

// OpStatus asks for the Status of the role.
const OpStatus Operation = "status"

// limit bounds the answer. An export holds the whole server.
func (o Operation) limit() int {
	if o == OpExport {
		return 1 << 30
	}
	return maxMessage
}

func (o Operation) timeout() time.Duration {
	switch o {
	case OpJoin, OpExport:
		return joinTimeout
	case OpConnect, OpCheck, OpCheckPort, OpCheckShares:
		return connectTimeout
	}
	return timeout
}

// Status is what a running role says about itself.
type Status struct {
	// Format is the version of the database format in use.
	Format int `json:"format"`
	// Connection is what a client does about its connection to the relay.
	Connection client.Status `json:"connection"`
	// History is the history of a server, and nil for a client.
	History *server.HistoryState `json:"history,omitempty"`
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
// without a code of its own. After a result that is a Stream the connection carries its data.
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
	in := bufio.NewReader(conn)
	if err := read(in, &req, maxMessage); err != nil {
		return
	}
	limit.Reset(req.Operation.timeout())
	a, stream := h.answer(context.WithValue(ctx, connKey{}, conn), req)
	if stream != nil {
		defer stream.Close()
		limit.Stop()
	}
	// The caller is gone if this fails.
	if err := write(conn, a); err == nil && stream != nil {
		serveStream(conn, in, stream)
	}
}

// answer returns the answer to req, and the stream whose data follows it, if there is one.
func (h Handlers) answer(ctx context.Context, req request) (answer, Stream) {
	handle, ok := h[req.Operation]
	if !ok {
		return answer{Error: &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("the running qrelay does not know the request %q", req.Operation),
			NextStep: "Restart it, so it runs the installed version."}}, nil
	}
	result, err := handle(ctx, req.Arguments)
	if stream, ok := result.(Stream); ok && err == nil {
		return answer{}, stream
	}
	var raw []byte
	if err == nil {
		raw, err = json.Marshal(result)
	}
	if err == nil {
		return answer{Result: raw}, nil
	}
	return answer{Error: worded(err)}, nil
}

type connKey struct{}

// Caller returns the ID of the user who made the request that a handler got with ctx: the numeric one, or the SID under
// Windows. The kernel says it, not the caller.
func Caller(ctx context.Context) (string, error) {
	conn, ok := ctx.Value(connKey{}).(net.Conn)
	if !ok {
		return "", errors.New("no request on a local channel")
	}
	peer, err := localipc.PeerOf(conn)
	if err != nil {
		return "", err
	}
	if peer.SID != "" {
		return peer.SID, nil
	}
	return strconv.FormatUint(uint64(peer.UID), 10), nil
}

func worded(err error) *core.Error {
	var e *core.Error
	if !errors.As(err, &e) {
		e = &core.Error{Code: output.CodeRuntime, Message: err.Error(), NextStep: "Check the cause and try again."}
	}
	return e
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
	raw, err := ask(conn, bufio.NewReader(conn), op, arguments)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, result)
}

// ask sends a request on conn and reads the answer from in, which may hold more than that afterwards.
func ask(conn net.Conn, in *bufio.Reader, op Operation, arguments any) (json.RawMessage, error) {
	req := request{Operation: op}
	if arguments != nil {
		var err error
		if req.Arguments, err = json.Marshal(arguments); err != nil {
			return nil, err
		}
	}
	// A role that refuses the caller answers without reading the request.
	unsent := write(conn, req)
	var got answer
	if err := read(in, &got, op.limit()); err != nil {
		return nil, noAnswer(cmp.Or(unsent, err))
	}
	if got.Error != nil {
		return nil, got.Error
	}
	return got.Result, nil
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

// read takes one line of at most limit bytes.
func read(in *bufio.Reader, v any, limit int) error {
	var line []byte
	for {
		part, err := in.ReadSlice('\n')
		if line = append(line, part...); len(line) > limit {
			return errors.New("the message is too long")
		}
		if err == nil {
			return json.Unmarshal(line, v)
		}
		if err != bufio.ErrBufferFull {
			return err
		}
	}
}
