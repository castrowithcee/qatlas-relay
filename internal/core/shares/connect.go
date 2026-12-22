package shares

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// dialTimeout bounds the connection to a service of this machine.
const dialTimeout = 10 * time.Second

// Host connects the streams that other machines open with the shared services of this one. It decides by what this
// machine knows and what the other client proves; the word of the server opens nothing.
type Host struct {
	Store *state.Store
	Local e2e.Local
	// Proof shows whose machine this one is at the moment; nil leaves the proof of Local.
	Proof func() protocol.MemberProof
	// Allow says whether a machine may reach a service. Without it nobody may.
	Allow func(ctx context.Context, peer e2e.Peer, service string) (bool, error)
}

// Serve takes the streams of session until it ends or ctx does.
func (h *Host) Serve(ctx context.Context, session *mux.Session) {
	ctx, cancel := context.WithCancel(ctx)
	var open sync.WaitGroup
	defer open.Wait()
	defer cancel()
	for {
		st, err := session.Accept(ctx)
		if err != nil {
			return
		}
		open.Go(func() { h.handle(ctx, st) })
	}
}

func (h *Host) handle(ctx context.Context, st *mux.Stream) {
	defer context.AfterFunc(ctx, func() { st.Reset(protocol.CodeShutdown) })()
	m, err := protocol.Decode(st.Body())
	request, ok := m.(*protocol.OpenService)
	if err != nil || !ok {
		st.Reset(protocol.CodeProtocol)
		return
	}
	var service Local
	local := h.Local
	if h.Proof != nil {
		local.Proof = h.Proof()
	}
	if st.Kind() == protocol.KindCheck {
		// A failed handshake or a lost stream leaves nobody to tell.
		_ = e2e.AcceptCheck(st, local, request.Service, request.From, func(peer e2e.Peer) protocol.Code {
			conn, code := h.connect(ctx, peer, request.Service)
			if code == 0 {
				_ = conn.Close() // without a byte to the service
			}
			return code
		})
		return
	}
	conn, err := e2e.Accept(st, local, st.Kind(), request.Service, request.From, func(peer e2e.Peer) (code protocol.Code) {
		service, code = h.connect(ctx, peer, request.Service)
		return code
	})
	if err != nil {
		return // the other client has its answer
	}
	Join(conn, service)
}

// connect reaches the service for peer, or returns the code of the refusal. A missing right and a missing service
// look the same from outside.
func (h *Host) connect(ctx context.Context, peer e2e.Peer, name string) (Local, protocol.Code) {
	if h.Allow == nil {
		return nil, protocol.CodeRefused
	}
	allowed, err := h.Allow(ctx, peer, name)
	if err != nil {
		return nil, protocol.CodeInternal
	}
	found, shared, err := find(ctx, h.Store, name)
	switch {
	case err != nil:
		return nil, protocol.CodeInternal
	case !allowed || !shared:
		return nil, protocol.CodeRefused
	}
	conn, err := dial(ctx, found)
	if err != nil {
		// The other machine learns no more than that the service does not answer.
		_, _ = fmt.Fprintf(os.Stderr, "qrelay: no connection to the shared service %s: %v\n", name, err)
		return nil, protocol.CodeUnreachable
	}
	return conn, 0
}

// Local is a connection of this machine that Join passes data with.
type Local interface {
	io.ReadWriteCloser
	CloseWrite() error
}

// dial connects to what is shared, and checks it again, because this machine may hold something else there by now.
func dial(ctx context.Context, s stored) (Local, error) {
	if isPath(s.target) {
		return dialSocket(ctx, s)
	}
	return dialTCP(ctx, s.target)
}

// dialTCP connects to a TCP target. It checks the address again, because this machine may have lost it to another one.
func dialTCP(ctx context.Context, target string) (Local, error) {
	target, err := cleanTarget(target)
	if err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	addresses := []string{host}
	if host == localhost {
		addresses = []string{"127.0.0.1", "::1"}
	}
	d := net.Dialer{Timeout: dialTimeout}
	var conn net.Conn
	for _, a := range addresses {
		if conn, err = d.DialContext(ctx, "tcp", net.JoinHostPort(a, port)); err == nil {
			return conn.(*net.TCPConn), nil
		}
	}
	return nil, err
}

// Join passes data both ways until both directions ended. A stream that was cut resets a TCP connection, so the
// program behind it never takes cut data for complete, and the other way round. A Unix socket knows no reset; there
// both sides are closed at once, without the end of the data being told first.
func Join(conn *e2e.Conn, service Local) {
	abort := func() {
		if tcp, ok := service.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = service.Close()
		_ = conn.Close()
	}
	pass := func(dst interface {
		io.Writer
		CloseWrite() error
	}, src io.Reader) {
		if _, err := io.Copy(dst, src); err != nil {
			abort()
			return
		}
		// Where this fails the other end is gone, and the other direction notices that.
		_ = dst.CloseWrite()
	}
	var both sync.WaitGroup
	both.Go(func() { pass(service, conn) })
	both.Go(func() { pass(conn, service) })
	both.Wait()
	_ = service.Close()
}

// stored is what the database holds about a share besides its name.
type stored struct {
	target    string
	owner     sql.NullInt64
	confirmed bool
}

// find returns what is shared as name.
func find(ctx context.Context, store *state.Store, name string) (s stored, ok bool, err error) {
	err = store.SQL().QueryRowContext(ctx, "SELECT target, owner, confirmed FROM shares WHERE name = ?", name).
		Scan(&s.target, &s.owner, &s.confirmed)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, false, nil
	}
	return s, err == nil, err
}
