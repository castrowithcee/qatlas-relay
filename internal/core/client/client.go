// Package client keeps the connection of a machine to its relay: it connects, proves both sides and connects again
// after every loss.
package client

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// connectTimeout bounds an attempt until the server has welcomed the client.
	connectTimeout = 30 * time.Second
	// stableAfter is how long a connection has to last before the waiting times start over.
	stableAfter = time.Minute
	// farewell is how long a server that takes no new streams may keep the connection.
	farewell = 5 * time.Second
	// retellAfter is the wait before the client repeats names that the server failed to keep.
	retellAfter = time.Minute
)

// errWrongServer reports a server with another key than the one this machine joined.
var errWrongServer = errors.New("the key of the server is not the expected one")

// Client keeps the connection to one relay.
type Client struct {
	// Gate counts the streams that run through the client, if it is not nil.
	Gate mux.Gate

	// Names lists the services this machine shares, for the server; nil for none. Streams takes the streams that
	// other machines open until the session ends; nil refuses them all. Both are set before Run.
	Names   func(ctx context.Context) ([]string, error)
	Streams func(ctx context.Context, session *mux.Session)

	// Store keeps the rights that this machine gives; it is set before Run. Without it the client has no rights.
	Store *state.Store

	relay     Relay
	key       protocol.PrivateKey
	release   string
	versions  protocol.Range
	transport http.RoundTripper
	// pause waits for d or until ctx ends; tests shorten it.
	pause func(ctx context.Context, d time.Duration)

	renamed chan struct{} // holds an entry while the server does not know the latest names

	checkTimeout time.Duration // bounds a check; tests shorten it

	answering sync.Mutex // held while an access request is answered or withdrawn

	mu     sync.Mutex
	status Status
	conn   *connection // nil while there is no connection
	last   *view       // what the server said on the newest connection, which may have ended
}

// New returns a client of relay. release is the version of this program.
func New(relay Relay, key protocol.PrivateKey, release string) *Client {
	last := newView(key.Public().Machine(), relay.Member)
	return &Client{relay: relay, key: key, last: &last, release: release, versions: protocol.Supported,
		transport: http.DefaultTransport, pause: pause, checkTimeout: protocol.CheckTimeout, renamed: make(chan struct{}, 1),
		status: Status{Phase: Connecting, Address: relay.Address}}
}

func pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// Status returns what the client does at the moment.
func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.status
	if c.conn != nil && c.conn.view.confirmed() {
		for _, m := range c.conn.view.access {
			if m.Asked.Member == c.conn.view.member && m.State == protocol.AccessOpen {
				s.WaitingRequests++
			}
		}
	}
	return s
}

func (c *Client) set(change func(*Status)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change(&c.status)
}

// NamesChanged makes the client tell the server the names again.
func (c *Client) NamesChanged() {
	select {
	case c.renamed <- struct{}{}:
	default:
	}
}

// Run keeps the client connected until ctx ends.
func (c *Client) Run(ctx context.Context) {
	ceiling := firstWait
	for ctx.Err() == nil {
		c.set(func(s *Status) { s.Phase, s.Retry = Connecting, nil })
		since, err := c.connect(ctx)
		if ctx.Err() != nil {
			return
		}
		if !since.IsZero() && time.Since(since) >= stableAfter {
			ceiling = firstWait
		}
		f := explain(err, c.versions)
		if f.final {
			c.set(func(s *Status) { s.Phase, s.Problem = Removed, &f.Problem })
			<-ctx.Done()
			return
		}
		wait := f.wait(ceiling)
		retry := time.Now().Add(wait)
		c.set(func(s *Status) { s.Phase, s.Retry, s.Problem = Waiting, &retry, &f.Problem })
		c.pause(ctx, wait)
		ceiling = min(2*ceiling, mostWait)
	}
}

// wait picks a random time, so the clients of a server that comes back do not all arrive at once.
func (f failure) wait(ceiling time.Duration) time.Duration {
	if f.long {
		ceiling = longWait
	}
	return min(longWait, f.after+rand.N(ceiling))
}

// connect makes one connection and stays until it ends. It returns since when the client was connected, or zero,
// and always an error.
func (c *Client) connect(ctx context.Context) (since time.Time, err error) {
	opening, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, res, err := link.Dial(opening, c.relay.Address, c.transport, handshake.Config{Key: c.key,
		Intent: protocol.IntentLogin, Release: c.release, Versions: c.versions, CheckPeer: c.relay.check})
	if err != nil {
		return since, err
	}
	session := mux.New(conn, mux.Config{Client: true, Gate: c.Gate, Version: res.Version})
	defer func() { <-conn.Closed() }()
	defer session.Close(protocol.CodeShutdown)
	defer context.AfterFunc(ctx, func() { session.Close(protocol.CodeShutdown) })()
	late := context.AfterFunc(opening, func() { session.Close(protocol.CodeTimeout) })
	defer late()

	g, err := greet(session, c.key.Public(), res.Version)
	if err != nil {
		return since, ending(session, err)
	}
	if c.relay.Member != (protocol.MemberID{}) && g.welcome.Member != c.relay.Member {
		return since, fmt.Errorf("%w: the server counts this machine to another person", protocol.ErrUntrusted)
	}
	if !late() {
		return since, ending(session, opening.Err())
	}
	since = time.Now()
	n := &connection{session: session, version: res.Version, control: g.control, person: g.person, view: g.view, told: make(chan struct{}),
		changed: make(chan struct{}, 1), open: map[uint32]chan protocol.Message{}}
	c.mu.Lock()
	n.view.follows(*c.last)
	c.conn, c.last = n, &n.view
	c.status = Status{Phase: Connected, Address: c.status.Address, Relay: g.welcome.Relay, ServerRelease: g.welcome.Release,
		NeededRelease: g.welcome.NeededRelease, HistoryDays: g.welcome.HistoryDays, Person: g.welcome.MemberName, Code: c.key.Public().Machine().SecurityCode()}
	n.person.show(&c.status)
	c.mu.Unlock()
	defer c.forget()
	var running sync.WaitGroup
	defer running.Wait()
	defer session.Close(protocol.CodeShutdown)
	running.Go(func() { c.takeStreams(ctx, session) })
	running.Go(func() { c.tellNames(ctx, n) })
	running.Go(func() { c.followRights(ctx, n) })
	go leaveWhenDraining(session)
	for {
		m, err := n.control.Read()
		if err != nil {
			return since, ending(session, err)
		}
		if n.control.Has(m) {
			c.take(n, m)
		}
	}
}

// take handles a message of the server: the answer to a request, or news about the person.
func (c *Client) take(n *connection, m protocol.Message) {
	switch m := m.(type) {
	case *protocol.OK:
		n.answer(m.Request, m)
	case *protocol.Failed:
		n.answer(m.Request, m)
	default:
		c.mu.Lock()
		defer c.mu.Unlock()
		n.person.take(m)
		n.person.show(&c.status)
		n.view.take(m)
		if w, ok := m.(*protocol.Welcome); ok {
			c.status.HistoryDays = w.HistoryDays
		}
		close(n.told)
		n.told = make(chan struct{})
		n.wake()
	}
}

// forget drops what only a connection can tell.
func (c *Client) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn, c.status.Unconfirmed, c.status.Machines, c.status.HistoryDays = nil, false, nil, 0
}

// tellNames tells the server which services this machine shares: at once, and after every change.
func (c *Client) tellNames(ctx context.Context, n *connection) {
	for {
		var names []string
		var err error
		if c.Names != nil {
			names, err = c.Names(ctx)
		}
		var answer protocol.Message
		if err == nil {
			answer, err = n.ask(ctx, func(request uint32) protocol.Message { return &protocol.Services{Request: request, Names: names} })
		}
		if err != nil {
			n.session.Close(protocol.CodeInternal)
			return
		}
		// The server keeps the old names after a failure.
		if _, failed := answer.(*protocol.Failed); failed {
			time.AfterFunc(retellAfter, c.NamesChanged)
		}
		select {
		case <-c.renamed:
		case <-n.session.Done():
			return
		}
	}
}

// check recognizes the server by its key.
func (r Relay) check(peer protocol.Identity) error {
	if peer.Key != r.ServerKey {
		return fmt.Errorf("%w: %w", protocol.ErrUntrusted, errWrongServer)
	}
	return nil
}

// ending prefers the reason the session ended for over err, which only says how this side noticed.
func ending(session *mux.Session, err error) error {
	if errors.Is(err, protocol.ErrMalformed) {
		session.Close(protocol.CodeProtocol)
		return err
	}
	select {
	case <-session.Done():
		return session.Err()
	case <-time.After(farewell):
		return err
	}
}

func (c *Client) takeStreams(ctx context.Context, session *mux.Session) {
	if c.Streams != nil {
		c.Streams(ctx, session)
		return
	}
	for {
		stream, err := session.Accept(context.Background())
		if err != nil {
			return
		}
		stream.Reset(protocol.CodeRefused)
	}
}

// leaveWhenDraining gives up a connection that takes no new streams, so the client makes another one. Servers announce
// that only when they close the connection, so this waits for no stream.
func leaveWhenDraining(session *mux.Session) {
	<-session.Draining()
	select {
	case <-session.Done():
	case <-time.After(farewell):
		session.Close(protocol.CodeShutdown)
	}
}
