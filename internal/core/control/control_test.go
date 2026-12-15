package control

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// memory is a listener whose connections stay in the process, so the exchange is tested on every system.
type memory struct {
	conns  chan net.Conn
	closed chan struct{}
	refuse chan struct{} // each entry makes one Accept report a refused caller
}

func newMemory() *memory {
	return &memory{conns: make(chan net.Conn), closed: make(chan struct{}), refuse: make(chan struct{}, 1)}
}

func (m *memory) Accept() (net.Conn, error) {
	select {
	case <-m.refuse:
		return nil, &localipc.PeerError{Err: localipc.ErrRefused}
	case c := <-m.conns:
		return c, nil
	case <-m.closed:
		return nil, net.ErrClosed
	}
}

func (m *memory) Close() error {
	select {
	case <-m.closed:
	default:
		close(m.closed)
	}
	return nil
}

func (m *memory) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

func (m *memory) dial(ctx context.Context) (net.Conn, error) {
	ours, theirs := net.Pipe()
	select {
	case m.conns <- theirs:
		return ours, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestExchange(t *testing.T) {
	m := newMemory()
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- Serve(ctx, m, Handlers{
			"echo": func(_ context.Context, arguments json.RawMessage) (any, error) { return arguments, nil },
			"refuse": func(context.Context, json.RawMessage) (any, error) {
				return nil, &core.Error{Code: output.CodeNotFound, Message: "gone", NextStep: "Look elsewhere."}
			},
			"break": func(context.Context, json.RawMessage) (any, error) { return nil, errors.New("broken") },
			"hang": func(ctx context.Context, _ json.RawMessage) (any, error) {
				cancel()
				<-ctx.Done()
				return nil, ctx.Err()
			},
		})
	}()

	// A refused caller does not end the service.
	m.refuse <- struct{}{}
	var got map[string]string
	if err := Call(ctx, m.dial, "echo", map[string]string{"a": "b"}, &got); err != nil || got["a"] != "b" {
		t.Fatalf("got %v, err %v", got, err)
	}
	for op, want := range map[Operation]core.Error{
		"refuse": {Code: output.CodeNotFound, Message: "gone", NextStep: "Look elsewhere."},
		"break":  {Code: output.CodeRuntime, Message: "broken"},
		"other":  {Code: output.CodeInvalidRequest, Message: "does not know"},
	} {
		var e *core.Error
		err := Call(ctx, m.dial, op, nil, &got)
		if !errors.As(err, &e) || e.Code != want.Code || !strings.Contains(e.Message, want.Message) ||
			e.NextStep == "" || want.NextStep != "" && e.NextStep != want.NextStep {
			t.Errorf("%s: got %+v", op, err)
		}
	}

	// Neither text that is no request nor an open request keeps the service from ending.
	conn, err := m.dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatalf("%d bytes as an answer to no request", n)
	}
	if err := Call(t.Context(), m.dial, "hang", nil, &got); err == nil {
		t.Fatal("a request survived the end of the service")
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}
