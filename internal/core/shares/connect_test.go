package shares

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// pipeEnd is one end of an in-memory link between the target and the server.
type pipeEnd struct {
	in, out chan []byte
	closed  chan struct{}
	once    *sync.Once
}

func (l *pipeEnd) Read() ([]byte, error) {
	select {
	case b := <-l.in:
		return b, nil
	case <-l.closed:
		return nil, io.ErrClosedPipe
	}
}

func (l *pipeEnd) Write(b []byte) error {
	select {
	case l.out <- bytes.Clone(b):
		return nil
	case <-l.closed:
		return io.ErrClosedPipe
	}
}

func (l *pipeEnd) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func newLocal(t *testing.T) e2e.Local {
	t.Helper()
	k, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return e2e.Local{Key: k, Proof: protocol.MemberProof{Root: k.Public()}, Release: "0.1.0", Timeout: testwait.Scaled(10 * time.Second)}
}

// target is a machine that shares services, seen from a server that passes every stream on to it.
type target struct {
	t       *testing.T
	host    *Host
	server  *mux.Session
	caller  e2e.Local
	stopped chan struct{}
}

func newTarget(t *testing.T) *target {
	t.Helper()
	a, b, closed, once := make(chan []byte), make(chan []byte), make(chan struct{}), new(sync.Once)
	atClient := mux.New(&pipeEnd{a, b, closed, once}, mux.Config{Client: true, Version: protocol.Supported.Max})
	x := &target{t: t, host: &Host{Store: newStore(t), Local: newLocal(t)}, caller: newLocal(t), stopped: make(chan struct{}),
		server: mux.New(&pipeEnd{b, a, closed, once}, mux.Config{Version: protocol.Supported.Max})}
	x.host.Allow = func(_ context.Context, peer e2e.Peer, _ string) (bool, error) {
		return peer.Machine == x.caller.Key.Public().Machine(), nil
	}
	if _, err := atClient.Open(protocol.KindControl, nil); err != nil {
		t.Fatal(err)
	}
	go func() { x.host.Serve(context.Background(), atClient); close(x.stopped) }()
	t.Cleanup(func() {
		atClient.Close(protocol.CodeShutdown)
		_ = (&pipeEnd{closed: closed, once: once}).Close()
		<-x.stopped
	})
	return x
}

func (x *target) share(name, address string) {
	x.t.Helper()
	if _, err := Add(x.t.Context(), x.host.Store, Share{Name: name, Target: address}); err != nil {
		x.t.Fatal(err)
	}
}

// raw opens a stream the way a server passes it on.
func (x *target) raw(m protocol.Message) *mux.Stream {
	x.t.Helper()
	body, err := protocol.Encode(m)
	if err != nil {
		x.t.Fatal(err)
	}
	st, err := x.server.Open(protocol.KindTCP, body)
	if err != nil {
		x.t.Fatal(err)
	}
	return st
}

func (x *target) open(service string) *e2e.Conn {
	x.t.Helper()
	id := x.host.Local.Key.Public().Machine()
	st := x.raw(&protocol.OpenService{Target: id, Service: service, From: x.caller.Key.Public().Machine()})
	conn, err := e2e.Open(st, x.caller, protocol.KindTCP, id, service)
	if err != nil {
		x.t.Fatal(err)
	}
	return conn
}

func (x *target) wantRefused(service string, want protocol.Code) {
	x.t.Helper()
	conn := x.open(service)
	defer conn.Close()
	var r *handshake.RejectedError
	if _, err := conn.Read(make([]byte, 1)); !errors.As(err, &r) || r.Code != want {
		x.t.Errorf("%s: want %v, got %v", service, want, err)
	}
}

// service runs handle for every connection to a free port of address and counts the connections.
func service(t *testing.T, address string, handle func(*net.TCPConn)) (target string, calls func() int) {
	t.Helper()
	l, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	var mu sync.Mutex
	n := 0
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			n++
			mu.Unlock()
			go handle(c.(*net.TCPConn))
		}
	}()
	return l.Addr().String(), func() int { mu.Lock(); defer mu.Unlock(); return n }
}

// echo answers only after the caller ended its direction, so it also needs the half close.
func echo(c *net.TCPConn) {
	defer c.Close()
	b, err := io.ReadAll(c)
	if err == nil {
		_, _ = c.Write(b)
	}
}

func TestSharedServiceIsReached(t *testing.T) {
	address, _ := service(t, "127.0.0.1:0", echo)
	_, port, _ := net.SplitHostPort(address)
	x := newTarget(t)
	x.share("by-address", address)
	x.share("by-port", port)
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<15) // more than one window
	for _, name := range []string{"by-address", "by-port"} {
		conn := x.open(name)
		sent := make(chan error, 1)
		go func() {
			_, err := conn.Write(data)
			sent <- errors.Join(err, conn.CloseWrite())
		}()
		got, err := io.ReadAll(conn)
		if err = errors.Join(err, <-sent); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("%s: %d of %d bytes, err %v", name, len(got), len(data), err)
		}
	}
}

// The server passes every one of these streams on, yet none reaches a service.
func TestOthersAreRefusedByTheMachineItself(t *testing.T) {
	address, calls := service(t, "127.0.0.1:0", echo)
	x := newTarget(t)
	x.share("ssh", address)
	x.share("closed", address)
	x.wantRefused("web", protocol.CodeRefused)
	x.wantRefused(address, protocol.CodeRefused)

	if _, err := Remove(t.Context(), x.host.Store, Share{Name: "closed"}); err != nil {
		t.Fatal(err)
	}
	x.wantRefused("closed", protocol.CodeRefused)

	allowed := x.caller
	x.caller = newLocal(t)
	x.host.Allow = func(_ context.Context, peer e2e.Peer, _ string) (bool, error) {
		return peer.Machine == allowed.Key.Public().Machine(), nil
	}
	x.wantRefused("ssh", protocol.CodeRefused)
	x.caller = allowed
	x.host.Allow = nil
	x.wantRefused("ssh", protocol.CodeRefused)

	if n := calls(); n != 0 {
		t.Fatalf("%d refused streams reached the service", n)
	}
}

func TestMalformedStreamIsCut(t *testing.T) {
	x := newTarget(t)
	var cut *mux.Error
	if _, err := x.raw(&protocol.Synced{}).Read(make([]byte, 1)); !errors.As(err, &cut) || cut.Code != protocol.CodeProtocol {
		t.Errorf("got %v", err)
	}
}

func TestUnreachableServices(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	x := newTarget(t)
	x.share("stopped", l.Addr().String())
	_ = l.Close()
	x.wantRefused("stopped", protocol.CodeUnreachable)

	// An address this machine had when the service was shared and has lost since.
	if _, err := x.host.Store.SQL().Exec("INSERT INTO shares (name, target) VALUES ('moved', '192.0.2.1:22')"); err != nil {
		t.Fatal(err)
	}
	x.wantRefused("moved", protocol.CodeUnreachable)
}

// A cut on either side never looks like a regular end on the other.
func TestCutConnections(t *testing.T) {
	ended := make(chan error, 1)
	address, _ := service(t, "127.0.0.1:0", func(c *net.TCPConn) {
		_, err := c.Write([]byte("x"))
		if err == nil {
			_, err = io.Copy(io.Discard, c)
		}
		ended <- err
		_ = c.SetLinger(0)
		_ = c.Close()
	})
	x := newTarget(t)
	x.share("ssh", address)
	conn := x.open("ssh")
	if _, err := io.ReadFull(conn, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if err := <-ended; err == nil {
		t.Error("the service took a cut stream for complete")
	}

	address, _ = service(t, "127.0.0.1:0", func(c *net.TCPConn) {
		_, _ = io.ReadFull(c, make([]byte, 1))
		_ = c.SetLinger(0)
		_ = c.Close()
	})
	x.share("breaks", address)
	conn = x.open("breaks")
	if _, err := conn.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(conn); err == nil {
		t.Error("the caller took a broken connection for complete")
	}
}
