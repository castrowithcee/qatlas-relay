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
	// Local allows invitations to a server that has no domain and that only this machine reaches.
	Local bool
	// Now is the clock of the access requests, the brake, the speed limits and the history; only tests replace it,
	// before Serve.
	Now func() time.Time
	// Gate counts the streams that run through the server, if it is not nil.
	Gate mux.Gate

	settings Settings
	store    *state.Store
	release  string
	brake    *brake

	after func(time.Duration) <-chan time.Time // the timer of the speed limits
	// limiting keeps reading limits and using them together with changing them. It is taken before mu.
	limiting sync.Mutex

	mu       sync.Mutex
	peers    map[protocol.MachineID]*peer // the newest connection of each machine
	open     map[*peer]bool               // every connection, those that a newer one replaced included
	flows    map[*flow]bool               // the running connections to services
	meters   map[protocol.MemberID]*meter // of the persons who have one
	stopping bool                         // no connection joins served any more
	history  historian
	served   sync.WaitGroup
}

// New returns the server whose admitted machines are in store. release is the version of this program.
func New(settings Settings, store *state.Store, release string) *Server {
	s := &Server{Now: time.Now, settings: settings, store: store, release: release, brake: newBrake(), peers: map[protocol.MachineID]*peer{}, open: map[*peer]bool{}, flows: map[*flow]bool{},
		meters: map[protocol.MemberID]*meter{}, after: time.After, history: newHistorian()}
	s.brake.now = func() time.Time { return s.Now() }
	return s
}

// Serve takes connections on l until ctx ends, and closes l. With a TLS configuration it speaks HTTPS itself,
// without one a reverse proxy does.
func (s *Server) Serve(ctx context.Context, l net.Listener, config *tls.Config) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopHistory, err := s.keepHistory(ctx)
	if err != nil {
		return errors.Join(err, l.Close())
	}
	// Runs once the connections have ended, so that their records are written.
	defer func() {
		cancel()
		stopHistory()
	}()
	// The upgrade to WebSocket exists only in HTTP/1.1.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	srv := &http.Server{Handler: s, TLSConfig: config, Protocols: &protocols, ReadHeaderTimeout: link.HandshakeTimeout,
		IdleTimeout: link.HandshakeTimeout, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
		ErrorLog:    log.New(io.Discard, "", 0)}
	defer context.AfterFunc(ctx, func() { _ = srv.Close() })()
	s.served.Go(func() { s.sweepAccess(ctx) })
	go s.measure(ctx)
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
	go func() { s.served.Wait(); close(done) }()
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
	defer s.served.Done()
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
	if res.Peer.Intent == protocol.IntentJoin {
		s.join(ctx, conn, source, res.Peer.Key)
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
		s.served.Add(1)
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

// judge decides about a client that has proven its key. A code other than 0 turns it away. One that wants to join
// has no machine yet.
func (s *Server) judge(ctx context.Context, source string, peer protocol.Identity) (Machine, protocol.Code) {
	key := string(peer.Key.Encode())
	switch {
	case peer.Intent != protocol.IntentLogin && peer.Intent != protocol.IntentJoin:
		return Machine{}, protocol.CodeProtocol
	case s.brake.keyBlocked(key):
		return Machine{}, protocol.CodeSlowDown
	case peer.Intent == protocol.IntentJoin:
		return Machine{}, 0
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
	var passing sync.WaitGroup
	defer passing.Wait()
	session := mux.New(conn, mux.Config{Gate: s.Gate, Version: res.Version})
	defer func() { <-conn.Closed() }()
	defer session.Close(protocol.CodeShutdown)
	defer context.AfterFunc(ctx, func() { session.Close(protocol.CodeShutdown) })()
	p := &peer{id: res.Peer.Key.Machine(), member: machine.Member, version: res.Version, session: session, changed: make(chan struct{}, 1), since: time.Now()}
	p.party = party(p.id, machine)
	defer s.register(p)()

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
	passing.Go(func() { s.passStreams(p) })
	p.control = link.NewControl(stream)
	p.control.Version = p.version
	switch err := s.control(ctx, p, machine, s.neededRelease(res.Version)); {
	case errors.Is(err, protocol.ErrMalformed):
		session.Close(protocol.CodeProtocol)
	case errors.Is(err, errGone):
		session.Close(protocol.CodeRemoved)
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

// control sends the state a client starts with and answers its requests until the control stream ends.
func (s *Server) control(ctx context.Context, p *peer, machine Machine, neededRelease string) error {
	p.welcome = protocol.Welcome{Relay: s.settings.Relay, Operator: s.settings.Operator, Release: s.release,
		Member: machine.Member, MemberName: machine.MemberName, MachineName: machine.Name, MaxStreams: mux.DefaultMaxStreams,
		NeededRelease: neededRelease}
	if err := s.tell(ctx, p); err != nil {
		return err
	}
	if err := p.control.Write(&protocol.Synced{}); err != nil {
		return err
	}
	go s.follow(ctx, p)
	for {
		m, err := p.control.Read()
		if err != nil {
			return err
		}
		request, code := s.request(ctx, p, m)
		if request == 0 {
			continue
		}
		var answer protocol.Message = &protocol.OK{Request: request}
		if code != 0 {
			answer = &protocol.Failed{Request: request, Code: code}
		}
		if err := p.control.Write(answer); err != nil {
			return err
		}
	}
}

// request carries out a message of a client and returns its number, or 0 for one that is no known request.
func (s *Server) request(ctx context.Context, p *peer, m protocol.Message) (uint32, protocol.Code) {
	switch m := m.(type) {
	case *protocol.Services:
		return m.Request, codeOf(saveServices(ctx, s.store, p.id, m.Names))
	case *protocol.Endorse:
		err := confirm(ctx, s.store, p.id, m.Endorsement)
		s.announce(p.member)
		return m.Request, codeOf(err)
	case *protocol.GrantPut:
		member, err := putGrant(ctx, s.store, p.id, m.Grant)
		return m.Request, s.settled(err, p.member, member)
	case *protocol.GrantRevoke:
		member, err := revokeGrant(ctx, s.store, p.id, m.Grant)
		return m.Request, s.settled(err, p.member, member)
	case *protocol.AccessAsk:
		return m.Request, s.settled(s.askAccess(ctx, p, m), p.member, m.Asked)
	case *protocol.AccessEnd:
		other, err := s.endAccess(ctx, p, m)
		return m.Request, s.settled(err, p.member, other)
	case *protocol.Leave:
		return m.Request, codeOf(s.leave(ctx, p.id, m))
	}
	return 0, 0
}

// settled tells the members that a grant or an access request connects about its change, unless err prevented it.
func (s *Server) settled(err error, members ...protocol.MemberID) protocol.Code {
	if err == nil {
		s.announce(members...)
	}
	return codeOf(err)
}

// codeOf is what a client learns about a failed request.
func codeOf(err error) protocol.Code {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errRefused):
		return protocol.CodeRefused
	case errors.Is(err, errUnsupported):
		return protocol.CodeUnsupported
	case errors.Is(err, errTooOften):
		return protocol.CodeSlowDown
	case errors.Is(err, errOpenAlready):
		return protocol.CodeOpenAlready
	}
	return protocol.CodeInternal
}
