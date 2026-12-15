// Package server takes the connections of the clients of a relay. It lets in only machines whose key is admitted
// and reads nothing else of a client before that.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// stopTimeout bounds how long Serve waits for the clients to learn that the server stops.
const stopTimeout = 5 * time.Second

// Server is the listening side of a relay.
type Server struct {
	// Versions is empty for protocol.Supported; only tests play another release.
	Versions protocol.Range
	// KeepFrom is empty for protocol.KeepFrom; only tests play another release.
	KeepFrom protocol.Version
	// Gate counts the streams that run through the server, if it is not nil.
	Gate mux.Gate

	settings Settings
	store    *state.Store
	release  string
	brake    *brake

	mu       sync.Mutex
	peers    map[protocol.MachineID]*mux.Session // the newest connection of each machine
	stopping bool                                // no connection joins open any more
	open     sync.WaitGroup
}

// New returns the server whose admitted machines are in store. release is the version of this program.
func New(settings Settings, store *state.Store, release string) *Server {
	return &Server{settings: settings, store: store, release: release, brake: newBrake(), peers: map[protocol.MachineID]*mux.Session{}}
}

// Serve takes connections on l until ctx ends, and closes l. With a TLS configuration it speaks HTTPS itself,
// without one a reverse proxy does.
func (s *Server) Serve(ctx context.Context, l net.Listener, config *tls.Config) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The upgrade to WebSocket exists only in HTTP/1.1.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	srv := &http.Server{Handler: s, TLSConfig: config, Protocols: &protocols, ReadHeaderTimeout: link.HandshakeTimeout,
		IdleTimeout: link.HandshakeTimeout, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
		ErrorLog:    log.New(io.Discard, "", 0)}
	defer context.AfterFunc(ctx, func() { _ = srv.Close() })()
	var err error
	if config == nil {
		err = srv.Serve(l)
	} else {
		err = srv.ServeTLS(l, "", "")
	}
	cancel()
	s.mu.Lock()
	s.stopping = true
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.open.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(stopTimeout):
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// ServeHTTP takes one client and returns when its connection has ended.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !link.Matches(r) {
		http.NotFound(w, r)
		return
	}
	source := s.source(r)
	wait, leave := s.brake.enter(source)
	if leave == nil {
		http.Error(w, "too many connections", http.StatusServiceUnavailable)
		return
	}
	defer leave()
	if !s.begin() {
		http.Error(w, "stopping", http.StatusServiceUnavailable)
		return
	}
	defer s.open.Done()
	in, err := link.Accept(w, r)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), link.HandshakeTimeout)
	defer cancel()
	if wait > 0 {
		_ = in.Refuse(ctx, &protocol.Reject{Code: protocol.CodeSlowDown, RetryAfter: uint32(math.Ceil(wait.Seconds()))})
		return
	}
	conn, res, err := in.Respond(ctx, handshake.Config{Key: s.settings.Key, Release: s.release, Versions: s.Versions})
	if err != nil {
		if r.Context().Err() == nil && blameworthy(err) {
			s.brake.failSource(source)
		}
		return
	}
	machine, code := s.judge(ctx, source, res.Peer)
	if code != 0 {
		conn.Refuse(code)
		return
	}
	cancel()
	leave()
	s.attend(r.Context(), conn, res, machine)
}

// begin counts a connection that Serve waits for, unless it stops already.
func (s *Server) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stopping {
		s.open.Add(1)
	}
	return !s.stopping
}

// blameworthy tells an attack from a client that only has another release or expects another server.
func blameworthy(err error) bool {
	var version *protocol.VersionError
	var rejected *handshake.RejectedError
	return !errors.As(err, &version) && !errors.As(err, &rejected)
}

// source is what the brake counts an unknown client by. One machine often has a whole /64 of IPv6.
func (s *Server) source(r *http.Request) string {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	addr := remote.Addr().Unmap()
	for _, p := range s.settings.Proxies {
		if !p.Contains(addr) {
			continue
		}
		// The client wrote everything in front of the last entry.
		if all := r.Header.Values("X-Forwarded-For"); len(all) > 0 {
			last := all[len(all)-1]
			last = strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])
			if a, err := netip.ParseAddr(last); err == nil {
				addr = a.Unmap()
			}
		}
		break
	}
	if addr.Is6() {
		if p, err := addr.WithZone("").Prefix(64); err == nil {
			return p.String()
		}
	}
	return addr.String()
}

// judge decides about a client that has proven its key. A code other than 0 turns it away.
func (s *Server) judge(ctx context.Context, source string, peer protocol.Identity) (Machine, protocol.Code) {
	key := string(peer.Key.Encode())
	switch {
	case peer.Intent == protocol.IntentJoin:
		s.brake.failSource(source)
		return Machine{}, protocol.CodeInvitation // there are no invitations to redeem
	case peer.Intent != protocol.IntentLogin:
		return Machine{}, protocol.CodeProtocol
	case s.brake.keyBlocked(key):
		return Machine{}, protocol.CodeSlowDown
	}
	machine, ok, err := Admitted(ctx, s.store, peer.Key)
	if err != nil {
		return Machine{}, protocol.CodeInternal
	}
	if !ok {
		s.brake.failSource(source)
		s.brake.failKey(key)
		return Machine{}, protocol.CodeNotAdmitted
	}
	return machine, 0
}

// attend keeps the connection of an admitted machine until it ends.
func (s *Server) attend(ctx context.Context, conn *link.Conn, res *handshake.Result, machine Machine) {
	session := mux.New(conn, mux.Config{Gate: s.Gate})
	defer func() { <-conn.Closed() }()
	defer session.Close(protocol.CodeShutdown)
	defer context.AfterFunc(ctx, func() { session.Close(protocol.CodeShutdown) })()
	defer s.register(res.Peer.Key.Machine(), session)()

	opening, cancel := context.WithTimeout(ctx, link.HandshakeTimeout)
	stream, err := session.Accept(opening)
	cancel()
	if err != nil {
		session.Close(protocol.CodeTimeout)
		return
	}
	if stream.Kind() != protocol.KindControl {
		session.Close(protocol.CodeProtocol)
		return
	}
	go refuseStreams(session)
	if err := s.control(ctx, link.NewControl(stream), res.Peer.Key.Machine(), machine, s.neededRelease(res.Version)); errors.Is(err, protocol.ErrMalformed) {
		session.Close(protocol.CodeProtocol)
	}
}

// register makes session the connection of the machine and ends an older one, unless that one only finishes its
// streams. The returned function undoes it.
func (s *Server) register(id protocol.MachineID, session *mux.Session) func() {
	s.mu.Lock()
	old := s.peers[id]
	s.peers[id] = session
	s.mu.Unlock()
	if old != nil {
		select {
		case <-old.Draining():
		default:
			old.Close(protocol.CodeReplaced)
		}
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.peers[id] == session {
			delete(s.peers, id)
		}
	}
}

// refuseStreams turns down every stream to a service; no machine has a right to one.
func refuseStreams(session *mux.Session) {
	for {
		stream, err := session.Accept(context.Background())
		if err != nil {
			return
		}
		stream.Reset(protocol.CodeRefused)
	}
}

// neededRelease is what a client that speaks version needs before a coming release drops it, or empty.
func (s *Server) neededRelease(version protocol.Version) string {
	keep := s.KeepFrom
	if keep == 0 {
		keep = protocol.KeepFrom
	}
	if version >= keep {
		return ""
	}
	if release := protocol.FirstRelease(keep); release != "" {
		return release
	}
	return s.release
}

// control sends the state a client starts with and reads its messages until the control stream ends.
func (s *Server) control(ctx context.Context, c *link.Control, id protocol.MachineID, machine Machine, neededRelease string) error {
	for _, m := range []protocol.Message{
		&protocol.Welcome{Relay: s.settings.Relay, Operator: s.settings.Operator, Release: s.release, Member: machine.Member,
			MemberName: machine.MemberName, MachineName: machine.Name, MaxStreams: mux.DefaultMaxStreams,
			NeededRelease: neededRelease},
		&protocol.Synced{},
	} {
		if err := c.Write(m); err != nil {
			return err
		}
	}
	for {
		m, err := c.Read()
		if err != nil {
			return err
		}
		services, ok := m.(*protocol.Services)
		if !ok {
			continue
		}
		var answer protocol.Message = &protocol.OK{Request: services.Request}
		if saveServices(ctx, s.store, id, services.Names) != nil {
			answer = &protocol.Failed{Request: services.Request, Code: protocol.CodeInternal}
		}
		if err := c.Write(answer); err != nil {
			return err
		}
	}
}
