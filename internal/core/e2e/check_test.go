package e2e

import (
	"io"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// written records what the called side sends.
type written struct {
	Transport
	sizes []int
	ended bool
}

func (w *written) Write(p []byte) (int, error) {
	w.sizes = append(w.sizes, len(p))
	return w.Transport.Write(p)
}

func (w *written) CloseWrite() error {
	w.ended = true
	return w.Transport.CloseWrite()
}

// Whatever the result is, the server sees messages of the same sizes and then the end.
func TestEveryResultOfACheckLooksTheSame(t *testing.T) {
	a, b := machine(t), machine(t)
	var first []int
	for _, code := range []protocol.Code{0, protocol.CodeUnreachable, protocol.CodeRefused, protocol.CodeInternal} {
		caller, target := (&relay{}).connect(t)
		seen := &written{Transport: target}
		done := make(chan error, 1)
		go func() {
			done <- AcceptCheck(seen, b, "ssh", a.id(), func(Peer) protocol.Code { return code })
		}()
		conn, err := Open(caller, a, protocol.KindCheck, b.id(), "ssh")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := conn.Result(); err != nil || got != code {
			t.Fatalf("want %v, got %v, err %v", code, got, err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		_ = conn.CloseWrite()
		if _, err := io.ReadAll(caller); err != nil || !seen.ended {
			t.Fatalf("the end did not come: %v", err)
		}
		if first == nil {
			first = seen.sizes
		} else if len(seen.sizes) != len(first) || seen.sizes[len(first)-1] != first[len(first)-1] {
			t.Errorf("code %v: sizes %v, others %v", code, seen.sizes, first)
		}
	}
}
