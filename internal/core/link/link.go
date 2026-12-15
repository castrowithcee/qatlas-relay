// Package link carries the one connection between a client and its server: a WebSocket that first takes the
// messages of the handshake and then nothing but encrypted frames.
package link

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

const (
	// Path is where a server takes connections, below the path of its address.
	Path = "/qrelay"
	// HandshakeTimeout bounds the handshake.
	HandshakeTimeout = 10 * time.Second

	subprotocol = "qrelay"
	// maxRecord bounds one message of the WebSocket.
	maxRecord = 64 << 10
)

// Conn is an authenticated link. It implements mux.Link.
type Conn struct {
	ws      *websocket.Conn
	send    *handshake.Cipher
	receive *handshake.Cipher
	plain   []byte // reused by Read
	record  []byte // reused by Write

	once   sync.Once
	closed chan struct{}
}

func newConn(ws *websocket.Conn, res *handshake.Result) *Conn {
	return &Conn{ws: ws, send: res.Send, receive: res.Receive, closed: make(chan struct{})}
}

// Read returns the next frame, valid until the next Read.
func (c *Conn) Read() ([]byte, error) {
	record, err := read(context.Background(), c.ws)
	if err != nil {
		return nil, err
	}
	c.plain, err = c.receive.Open(c.plain[:0], record)
	return c.plain, err
}

// Write sends one frame.
func (c *Conn) Write(frame []byte) error {
	var err error
	if c.record, err = c.send.Seal(c.record[:0], frame); err != nil {
		return err
	}
	return c.ws.Write(context.Background(), websocket.MessageBinary, c.record)
}

// Close ends the connection without waiting. The other side gets a few seconds to read what was sent before.
func (c *Conn) Close() error {
	c.once.Do(func() {
		go func() {
			_ = c.ws.Close(websocket.StatusNormalClosure, "")
			close(c.closed)
		}()
	})
	return nil
}

// Closed is closed once the connection is gone.
func (c *Conn) Closed() <-chan struct{} { return c.closed }

func read(ctx context.Context, ws *websocket.Conn) ([]byte, error) {
	kind, b, err := ws.Read(ctx)
	if err == nil && kind != websocket.MessageBinary {
		err = fmt.Errorf("%w: text message", protocol.ErrMalformed)
	}
	return b, err
}

// clear carries the messages of a handshake until ctx ends.
type clear struct {
	ctx context.Context
	ws  *websocket.Conn
}

func (c clear) ReadMessage() ([]byte, error) { return read(c.ctx, c.ws) }

func (c clear) WriteMessage(b []byte) error { return c.ws.Write(c.ctx, websocket.MessageBinary, b) }

// Dial connects to the server at address and authenticates both sides. ctx bounds only this. CheckPeer of cfg has
// to recognize the server.
func Dial(ctx context.Context, address string, transport http.RoundTripper, cfg handshake.Config) (*Conn, *handshake.Result, error) {
	if err := protocol.CheckAddress(address); err != nil {
		return nil, nil, err
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, nil, err
	}
	ws, _, err := websocket.Dial(ctx, u.JoinPath(Path).String(), &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		Subprotocols: []string{subprotocol}, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil, nil, err
	}
	ws.SetReadLimit(maxRecord)
	if ws.Subprotocol() != subprotocol {
		_ = ws.CloseNow()
		return nil, nil, fmt.Errorf("%w: the address does not belong to a relay", protocol.ErrMalformed)
	}
	cfg.Purpose = handshake.Link
	res, err := handshake.Initiate(clear{ctx, ws}, cfg)
	if err != nil {
		_ = ws.Close(websocket.StatusNormalClosure, "")
		return nil, nil, err
	}
	return newConn(ws, res), res, nil
}

// errProbed ends the handshake of Probe.
var errProbed = errors.New("probe")

// Probe returns the key of the relay at address. It leaves before it tells who it is.
func Probe(ctx context.Context, address string, transport http.RoundTripper) (protocol.PublicKey, error) {
	var found protocol.PublicKey
	key, err := protocol.GenerateKey()
	if err != nil {
		return found, err
	}
	_, _, err = Dial(ctx, address, transport, handshake.Config{Key: key, CheckPeer: func(peer protocol.Identity) error {
		found = peer.Key
		return errProbed
	}})
	if errors.Is(err, errProbed) {
		err = nil
	}
	return found, err
}

// Incoming is a connection of a client that has not proven who it is.
type Incoming struct{ ws *websocket.Conn }

// Matches reports whether a request is for the relay.
func Matches(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, Path) }

// Accept takes over the connection of a request. After an error the request is answered.
func Accept(w http.ResponseWriter, r *http.Request) (*Incoming, error) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{subprotocol},
		CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(maxRecord)
	return &Incoming{ws}, nil
}

// Refuse turns the client away before the handshake.
func (i *Incoming) Refuse(ctx context.Context, reject *protocol.Reject) error {
	b, err := protocol.Encode(reject)
	if err == nil {
		err = clear{ctx, i.ws}.WriteMessage(b)
	}
	_ = i.ws.Close(websocket.StatusNormalClosure, "")
	return err
}

// Respond authenticates both sides until ctx ends. Whether the client is welcome is up to the caller. After an
// error the connection is closed.
func (i *Incoming) Respond(ctx context.Context, cfg handshake.Config) (*Conn, *handshake.Result, error) {
	cfg.Purpose = handshake.Link
	res, err := handshake.Respond(clear{ctx, i.ws}, cfg)
	if err != nil {
		_ = i.ws.Close(websocket.StatusNormalClosure, "")
		return nil, nil, err
	}
	return newConn(i.ws, res), res, nil
}

// Refuse turns an authenticated client away before any frame of it is read.
func (c *Conn) Refuse(code protocol.Code) {
	if frame, err := protocol.AppendFrame(nil, protocol.Frame{Type: protocol.FrameGoAway, Code: code}); err == nil {
		_ = c.Write(frame)
	}
	_ = c.Close()
	<-c.closed
}
