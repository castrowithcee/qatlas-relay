package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// connecting serves OpConnect with one TCP connection as the stream, whose other end it returns, and the way there.
func connecting(t *testing.T) (*net.TCPConn, Dialer) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	near, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	far, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
	t.Cleanup(func() { _ = far.Close() })
	m := newMemory()
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- Serve(ctx, m, Handlers{OpConnect: func(_ context.Context, arguments json.RawMessage) (any, error) {
			var d client.Destination
			if err := json.Unmarshal(arguments, &d); err != nil || d.Service != "ssh" {
				return nil, &core.Error{Code: output.CodeNotFound, Message: "no right", NextStep: "Ask."}
			}
			return near, nil
		}})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	return far.(*net.TCPConn), m.dial
}

var toSSH = client.Destination{Service: "ssh", Person: "Ada", Machine: "tower"}

func soon(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(20*time.Second))
	t.Cleanup(cancel)
	return ctx
}

func TestConnectPassesBothDirections(t *testing.T) {
	service, dial := connecting(t)
	data := bytes.Repeat([]byte("0123456789abcdef"), 10000) // more than a record
	go func() {
		// The service speaks first, and goes on after the end of the request.
		_, _ = service.Write([]byte("hello "))
		got, _ := io.ReadAll(service)
		_, _ = service.Write(got)
		_ = service.CloseWrite()
	}()
	var out bytes.Buffer
	ends := 0
	err := Connect(soon(t), dial, toSSH, bytes.NewReader(data), &out, func() error { ends++; return nil })
	if err != nil || ends != 1 || out.String() != "hello "+string(data) {
		t.Fatalf("%d bytes, %d ends, err %v", out.Len(), ends, err)
	}
}

func TestConnectGoesOnAfterTheServiceEnded(t *testing.T) {
	service, dial := connecting(t)
	in, program := io.Pipe()
	got := make(chan string, 1)
	go func() {
		_ = service.CloseWrite()
		b, _ := io.ReadAll(service)
		got <- string(b)
	}()
	err := Connect(soon(t), dial, toSSH, in, io.Discard, func() error {
		go func() { _, _ = program.Write([]byte("late")); _ = program.Close() }()
		return nil
	})
	if text := <-got; err != nil || text != "late" {
		t.Fatalf("got %q, err %v", text, err)
	}
}

func TestConnectTellsABreak(t *testing.T) {
	service, dial := connecting(t)
	open, program := io.Pipe()
	defer program.Close()
	_ = service.SetLinger(0)
	_ = service.Close()
	err := Connect(soon(t), dial, toSSH, open, io.Discard, func() error { return nil })
	var e *core.Error
	if !errors.As(err, &e) || e.Code != output.CodeRuntime || e.NextStep == "" {
		t.Fatalf("got %v", err)
	}
}

func TestConnectCutsTheServiceWithTheProgram(t *testing.T) {
	service, dial := connecting(t)
	open, program := io.Pipe()
	ctx, cancel := context.WithCancel(soon(t))
	done := make(chan error, 1)
	go func() { done <- Connect(ctx, dial, toSSH, open, io.Discard, func() error { return nil }) }()
	if _, err := program.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(service, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cut connection ended well")
	}
	if _, err := io.ReadAll(service); err != nil && !strings.Contains(err.Error(), "reset") {
		t.Fatal(err)
	}
	_ = program.CloseWithError(errors.New("gone"))
}

func TestConnectRefused(t *testing.T) {
	_, dial := connecting(t)
	err := Connect(soon(t), dial, client.Destination{Service: "web"}, strings.NewReader("secret"), io.Discard, func() error { return nil })
	var e *core.Error
	if !errors.As(err, &e) || e.Code != output.CodeNotFound {
		t.Fatalf("got %v", err)
	}
}
