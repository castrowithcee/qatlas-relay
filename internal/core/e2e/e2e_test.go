package e2e

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// memLink is one end of an in-memory link between a client and the server.
type memLink struct {
	in, out chan []byte
	closed  chan struct{}
	once    *sync.Once
}

func (l *memLink) Read() ([]byte, error) {
	select {
	case b := <-l.in:
		return b, nil
	case <-l.closed:
		return nil, io.ErrClosedPipe
	}
}

func (l *memLink) Write(b []byte) error {
	select {
	case l.out <- bytes.Clone(b):
		return nil
	case <-l.closed:
		return io.ErrClosedPipe
	}
}

func (l *memLink) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

// relay is the server under test conditions: it may look at and change what it passes on.
type relay struct {
	mu   sync.Mutex
	seen bytes.Buffer // everything that passed, both directions
	// fromCaller and fromTarget replace one length prefixed message; nil drops it.
	fromCaller, fromTarget func(n int, b []byte) []byte
}

// pass moves the messages of one direction.
func (r *relay) pass(dst, src *mux.Stream, change func(int, []byte) []byte) {
	for n := 0; ; n++ {
		b, err := messages{src}.ReadMessage()
		if err != nil {
			var ended *mux.Error
			if errors.As(err, &ended) {
				dst.Reset(ended.Code)
			} else {
				_ = dst.CloseWrite()
			}
			return
		}
		r.mu.Lock()
		r.seen.Write(b)
		r.mu.Unlock()
		if change != nil {
			b = change(n, b)
		}
		if b != nil && (messages{dst}).WriteMessage(b) != nil {
			src.Reset(protocol.CodeOffline)
			return
		}
	}
}

func client(t *testing.T) (atClient, atServer *mux.Session) {
	t.Helper()
	a, b, closed, once := make(chan []byte), make(chan []byte), make(chan struct{}), new(sync.Once)
	atClient = mux.New(&memLink{a, b, closed, once}, mux.Config{Client: true})
	atServer = mux.New(&memLink{b, a, closed, once}, mux.Config{})
	t.Cleanup(func() { once.Do(func() { close(closed) }) })
	if _, err := atClient.Open(protocol.KindControl, nil); err != nil {
		t.Fatal(err)
	}
	next(t, atServer)
	return atClient, atServer
}

func next(t *testing.T, s *mux.Session) *mux.Stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Scaled(10*time.Second))
	defer cancel()
	st, err := s.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// connect opens a raw stream from one client through the relay to another.
func (r *relay) connect(t *testing.T) (caller, target *mux.Stream) {
	t.Helper()
	a, fromA := client(t)
	b, toB := client(t)
	caller, err := a.Open(protocol.KindTCP, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := next(t, fromA)
	out, err := toB.Open(protocol.KindTCP, nil)
	if err != nil {
		t.Fatal(err)
	}
	go r.pass(out, in, r.fromCaller)
	go r.pass(in, out, r.fromTarget)
	return caller, next(t, b)
}

// machine makes an installation that is the first machine of its person.
func machine(t *testing.T) Local {
	t.Helper()
	k, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return Local{Key: k, Proof: protocol.MemberProof{Root: k.Public()}, Release: "0.1.0", Timeout: testwait.Scaled(10 * time.Second)}
}

func (l Local) id() protocol.MachineID { return l.Key.Public().Machine() }

func allowAll(Peer) protocol.Code { return 0 }

type ends struct {
	caller, target       *Conn
	callerErr, targetErr error
}

// handshakes runs both sides at the same time.
func handshakes(t *testing.T, open, accept func() (*Conn, error)) ends {
	t.Helper()
	var e ends
	var wg sync.WaitGroup
	wg.Go(func() { e.caller, e.callerErr = open() })
	wg.Go(func() { e.target, e.targetErr = accept() })
	wait(t, &wg)
	return e
}

func wait(t *testing.T, wg *sync.WaitGroup) {
	t.Helper()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	testwait.Until(t, 20*time.Second, "both sides", func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

// ssh connects a to the service "ssh" of b through the relay.
func (r *relay) ssh(t *testing.T, a, b Local, allow func(Peer) protocol.Code) ends {
	t.Helper()
	caller, target := r.connect(t)
	return handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) { return Accept(target, b, protocol.KindTCP, "ssh", a.id(), allow) })
}

func (e ends) ok(t *testing.T) {
	t.Helper()
	if err := errors.Join(e.callerErr, e.targetErr); err != nil {
		t.Fatal(err)
	}
}

func TestServerSeesNoPlaintext(t *testing.T) {
	var r relay
	a, b := machine(t), machine(t)
	e := r.ssh(t, a, b, allowAll)
	e.ok(t)
	if p := e.target.Peer(); p.Machine != a.id() || p.Member != a.Key.Public().Member() || p.Release != "0.1.0" {
		t.Errorf("target sees %+v", p)
	}
	if p := e.caller.Peer(); p.Machine != b.id() || p.Member != b.Key.Public().Member() {
		t.Errorf("caller sees %+v", p)
	}
	secret := bytes.Repeat([]byte("a secret the server must not see "), 20000) // several records and windows
	answer := []byte("another secret, on the way back")
	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := e.caller.Write(secret)
		if err = errors.Join(err, e.caller.CloseWrite(), e.caller.CloseWrite()); err != nil {
			t.Error(err)
		}
		if got, err := io.ReadAll(e.caller); err != nil || !bytes.Equal(got, answer) {
			t.Errorf("caller got %q, %v", got, err)
		}
	})
	wg.Go(func() {
		if got, err := io.ReadAll(e.target); err != nil || !bytes.Equal(got, secret) {
			t.Errorf("target got %d of %d bytes, %v", len(got), len(secret), err)
		}
		// The other direction still works after this one ended.
		_, err := e.target.Write(answer)
		if err = errors.Join(err, e.target.CloseWrite()); err != nil {
			t.Error(err)
		}
	})
	wait(t, &wg)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen.Len() < len(secret) {
		t.Fatalf("the server saw only %d bytes", r.seen.Len())
	}
	aKey, bKey := a.Key.Public().Encode(), b.Key.Public().Encode()
	for name, part := range map[string][]byte{"content": []byte("secret"), "key of the caller": aKey, "key of the target": bKey} {
		if bytes.Contains(r.seen.Bytes(), part) {
			t.Errorf("the server saw the %s", name)
		}
	}
}

// TestServerWithAnOwnKey puts the server between both clients with a key of its own, towards each of them.
func TestServerWithAnOwnKey(t *testing.T) {
	var r relay
	a, b, server := machine(t), machine(t), machine(t)
	caller, target := r.connect(t)
	// Towards the caller the server plays b.
	e := handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) {
			return Accept(target, server, protocol.KindTCP, "ssh", a.id(), allowAll)
		})
	if e.callerErr == nil || e.targetErr == nil {
		t.Errorf("caller %v, server %v", e.callerErr, e.targetErr)
	}
	// Even when the server guesses the context right, its key does not match.
	caller, target = r.connect(t)
	cfg := server.config(protocol.KindTCP, b.id(), "ssh")
	e = handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) { _, err := handshake.Respond(messages{target}, cfg); return nil, err })
	var rejected *handshake.RejectedError
	if !errors.Is(e.callerErr, protocol.ErrUntrusted) || !errors.As(e.targetErr, &rejected) {
		t.Errorf("caller %v, server %v", e.callerErr, e.targetErr)
	}
	// Towards the target the server plays a, with the proof of a.
	caller, target = r.connect(t)
	server.Proof = a.Proof
	e = handshakes(t, func() (*Conn, error) { return Open(caller, server, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) {
			return Accept(target, b, protocol.KindTCP, "ssh", a.id(), func(Peer) protocol.Code {
				t.Error("asked whether to allow an unproven peer")
				return 0
			})
		})
	if !errors.Is(e.targetErr, protocol.ErrUntrusted) {
		t.Errorf("target took the key of the server: %v", e.targetErr)
	}
}

func TestChangedCiphertextEndsTheStream(t *testing.T) {
	flip := func(b []byte) []byte { b[len(b)/2] ^= 1; return b }
	var held []byte
	for name, change := range map[string]func(n int, b []byte) []byte{
		"changed": func(n int, b []byte) []byte { // messages 0 and 1 are the handshake
			if n == 3 {
				return flip(b)
			}
			return b
		},
		"dropped": func(n int, b []byte) []byte {
			if n == 3 {
				return nil
			}
			return b
		},
		"repeated": func(n int, b []byte) []byte {
			if n == 2 {
				held = bytes.Clone(b)
			}
			if n == 3 {
				return held
			}
			return b
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := relay{fromCaller: change}
			e := r.ssh(t, machine(t), machine(t), allowAll)
			e.ok(t)
			var wg sync.WaitGroup
			wg.Go(func() {
				for _, s := range []string{"one", "two", "three"} {
					_, _ = e.caller.Write([]byte(s)) // fails once the target gave up
				}
			})
			wg.Go(func() {
				got, err := io.ReadAll(e.target)
				if !errors.Is(err, handshake.ErrDecrypt) || string(got) != "one" {
					t.Errorf("target got %q, %v", got, err)
				}
				var ended *mux.Error
				if _, err := io.ReadAll(e.caller); !errors.As(err, &ended) {
					t.Errorf("stream of the caller goes on: %v", err)
				}
			})
			wait(t, &wg)
		})
	}
}

func TestChangedHandshakeFails(t *testing.T) {
	for n := range 2 {
		flip := func(i int, b []byte) []byte {
			if i == n {
				b[len(b)-1] ^= 1
			}
			return b
		}
		r := relay{fromCaller: flip}
		if e := r.ssh(t, machine(t), machine(t), allowAll); e.targetErr == nil {
			t.Errorf("target took changed message %d", n)
		}
		r = relay{fromTarget: flip}
		if e := r.ssh(t, machine(t), machine(t), allowAll); e.callerErr == nil || e.targetErr == nil {
			t.Errorf("changed answer %d: caller %v, target %v", n, e.callerErr, e.targetErr)
		}
	}
}

// TestCutStreamIsNoRegularEnd lets the server end a direction in place of the caller.
func TestCutStreamIsNoRegularEnd(t *testing.T) {
	var r relay
	a, b := machine(t), machine(t)
	caller, target := r.connect(t)
	e := handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) { return Accept(target, b, protocol.KindTCP, "ssh", a.id(), allowAll) })
	e.ok(t)
	if _, err := e.caller.Write([]byte("delete all files in /tmp")); err != nil {
		t.Fatal(err)
	}
	_ = caller.CloseWrite() // below the encryption, as only the server could
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := io.ReadAll(e.target); !errors.Is(err, ErrTruncated) {
			t.Errorf("got %v", err)
		}
	})
	wait(t, &wg)
}

// TestRedirectedStreamFails covers a server that leads a stream somewhere else than the caller asked for.
func TestRedirectedStreamFails(t *testing.T) {
	a, b, other := machine(t), machine(t), machine(t)
	for name, accept := range map[string]func(raw *mux.Stream) (*Conn, error){
		"other service": func(raw *mux.Stream) (*Conn, error) {
			return Accept(raw, b, protocol.KindTCP, "database", a.id(), allowAll)
		},
		"other machine": func(raw *mux.Stream) (*Conn, error) {
			return Accept(raw, other, protocol.KindTCP, "ssh", a.id(), allowAll)
		},
		"other kind": func(raw *mux.Stream) (*Conn, error) {
			return Accept(raw, b, protocol.KindUDP, "ssh", a.id(), allowAll)
		},
	} {
		var r relay
		caller, target := r.connect(t)
		e := handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
			func() (*Conn, error) { return accept(target) })
		if e.callerErr == nil || e.targetErr == nil {
			t.Errorf("%s: caller %v, target %v", name, e.callerErr, e.targetErr)
		}
	}
}

func TestTargetDecides(t *testing.T) {
	first := machine(t)
	second, unproven := machine(t), machine(t)
	link, err := protocol.SignEndorsement(protocol.Endorsement{Member: first.Key.Public().Member(), Signer: first.id(),
		Machine: second.Key.Public(), Created: 1}, first.Key)
	if err != nil {
		t.Fatal(err)
	}
	second.Proof = protocol.MemberProof{Root: first.Key.Public(), Links: []protocol.Signed{link}}
	unproven.Proof = protocol.MemberProof{}
	foreign := machine(t)
	foreign.Proof = second.Proof
	onlyFirstPerson := func(p Peer) protocol.Code {
		if p.Member != first.Key.Public().Member() {
			return protocol.CodeRefused
		}
		return 0
	}
	for name, c := range map[string]struct {
		caller Local
		code   protocol.Code
	}{
		"endorsed machine of the person": {second, 0},
		"another person":                 {machine(t), protocol.CodeRefused},
		"machine without endorsement":    {unproven, protocol.CodeUntrusted},
		"proof of another machine":       {foreign, protocol.CodeUntrusted},
	} {
		var r relay
		e := r.ssh(t, c.caller, machine(t), onlyFirstPerson)
		if c.code == 0 {
			e.ok(t)
			continue
		}
		if e.callerErr != nil || e.targetErr == nil {
			t.Errorf("%s: caller %v, target %v", name, e.callerErr, e.targetErr)
			continue
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			_, err := e.caller.Read(make([]byte, 1))
			var rejected *handshake.RejectedError
			if !errors.As(err, &rejected) || rejected.Code != c.code {
				t.Errorf("%s: caller reads %v, want %v", name, err, c.code)
			}
		})
		wait(t, &wg)
	}
}

func TestServerNamesAnotherCaller(t *testing.T) {
	var r relay
	a, b, named := machine(t), machine(t), machine(t)
	caller, target := r.connect(t)
	e := handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) { return Accept(target, b, protocol.KindTCP, "ssh", named.id(), allowAll) })
	if !errors.Is(e.targetErr, protocol.ErrUntrusted) {
		t.Errorf("target: %v", e.targetErr)
	}
}

func TestSilentPeerTimesOut(t *testing.T) {
	var r relay
	a, b := machine(t), machine(t)
	a.Timeout, b.Timeout = 50*time.Millisecond, 50*time.Millisecond
	caller, _ := r.connect(t)
	_, target := r.connect(t)
	e := handshakes(t, func() (*Conn, error) { return Open(caller, a, protocol.KindTCP, b.id(), "ssh") },
		func() (*Conn, error) { return Accept(target, b, protocol.KindTCP, "ssh", a.id(), allowAll) })
	for _, err := range []error{e.callerErr, e.targetErr} {
		var ended *mux.Error
		if !errors.As(err, &ended) || ended.Code != protocol.CodeTimeout {
			t.Errorf("got %v", err)
		}
	}
}
