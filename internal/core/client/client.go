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
)

const (
	// connectTimeout bounds an attempt until the server has welcomed the client.
	connectTimeout = 30 * time.Second
	// stableAfter is how long a connection has to last before the waiting times start over.
	stableAfter = time.Minute
	// farewell is how long a server that takes no new streams may keep the connection.
	farewell = 5 * time.Second
)

// errWrongServer reports a server with another key than the one this machine joined.
var errWrongServer = errors.New("the key of the server is not the expected one")

// Client keeps the connection to one relay.
type Client struct {
	// Gate counts the streams that run through the client, if it is not nil.
	Gate mux.Gate

	relay     Relay
	key       protocol.PrivateKey
	release   string
	versions  protocol.Range
	transport http.RoundTripper
	// pause waits for d or until ctx ends; tests shorten it.
	pause func(ctx context.Context, d time.Duration)

	mu     sync.Mutex
	status Status
}

// New returns a client of relay. release is the version of this program.
func New(relay Relay, key protocol.PrivateKey, release string) *Client {
	return &Client{relay: relay, key: key, release: release, versions: protocol.Supported,
		transport: http.DefaultTransport, pause: pause, status: Status{Phase: Connecting, Address: relay.Address}}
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
	return c.status
}

func (c *Client) set(change func(*Status)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change(&c.status)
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
	conn, _, err := link.Dial(opening, c.relay.Address, c.transport, handshake.Config{Key: c.key,
		Intent: protocol.IntentLogin, Release: c.release, Versions: c.versions, CheckPeer: c.checkServer})
	if err != nil {
		return since, err
	}
	session := mux.New(conn, mux.Config{Client: true, Gate: c.Gate})
	defer func() { <-conn.Closed() }()
	defer session.Close(protocol.CodeShutdown)
	defer context.AfterFunc(ctx, func() { session.Close(protocol.CodeShutdown) })()
	late := context.AfterFunc(opening, func() { session.Close(protocol.CodeTimeout) })
	defer late()

	stream, err := session.Open(protocol.KindControl, nil)
	if err != nil {
		return since, ending(session, err)
	}
	control := link.NewControl(stream)
	m, err := control.Read()
	if err != nil {
		return since, ending(session, err)
	}
	welcome, ok := m.(*protocol.Welcome)
	if !ok {
		return since, ending(session, fmt.Errorf("%w: expected welcome", protocol.ErrMalformed))
	}
	if !late() {
		return since, ending(session, opening.Err())
	}
	since = time.Now()
	c.set(func(s *Status) {
		*s = Status{Phase: Connected, Address: s.Address, Relay: welcome.Relay, ServerRelease: welcome.Release,
			NeededRelease: welcome.NeededRelease}
	})
	go refuseStreams(session)
	go leaveWhenDraining(session)
	for {
		if _, err := control.Read(); err != nil {
			return since, ending(session, err)
		}
	}
}

func (c *Client) checkServer(peer protocol.Identity) error {
	if peer.Key != c.relay.ServerKey {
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

// refuseStreams turns down every stream to a service: this machine shares none.
func refuseStreams(session *mux.Session) {
	for {
		stream, err := session.Accept(context.Background())
		if err != nil {
			return
		}
		stream.Reset(protocol.CodeRefused)
	}
}

// leaveWhenDraining gives up a connection that takes no new streams, so the client makes another one. Nothing runs
// over the old one that had to finish first.
func leaveWhenDraining(session *mux.Session) {
	<-session.Draining()
	select {
	case <-session.Done():
	case <-time.After(farewell):
		session.Close(protocol.CodeShutdown)
	}
}
