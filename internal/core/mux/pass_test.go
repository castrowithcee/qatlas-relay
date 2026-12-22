package mux

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// way is a stream from a caller through a server to a target.
type way struct {
	caller, target             *Stream
	callerSession, fromCaller  *Session
	toTarget, targetSession    *Session
	passed                     chan struct{}
	callerAtServer, atServerTo *Stream
	count                      Count
}

func newWay(t *testing.T, window int) *way {
	t.Helper()
	w := &way{passed: make(chan struct{})}
	w.callerSession, w.fromCaller = pair(t, Config{}, Config{Window: window})
	w.targetSession, w.toTarget = pair(t, Config{}, Config{Window: window})
	w.caller, w.callerAtServer = open(t, w.callerSession, w.fromCaller, protocol.KindTCP)
	w.atServerTo, w.target = open(t, w.toTarget, w.targetSession, protocol.KindTCP)
	go func() { Pass(w.callerAtServer, w.atServerTo, &w.count, nil); close(w.passed) }()
	return w
}

func (w *way) wantPassed(t *testing.T) {
	t.Helper()
	within(t, "Pass to return", func() { <-w.passed })
}

func TestPassCarriesBothDirections(t *testing.T) {
	w := newWay(t, 0)
	go echo(w.target)
	if err := roundTrip(w.caller, payload(3*DefaultWindow)); err != nil {
		t.Fatal(err)
	}
	w.wantPassed(t)
	if sent, received := w.count.Sent.Load(), w.count.Received.Load(); sent != 3*DefaultWindow || received != 3*DefaultWindow {
		t.Fatalf("counted %d and %d", sent, received)
	}
}

func TestPassKeepsAHalfOpenStream(t *testing.T) {
	w := newWay(t, 0)
	if err := w.caller.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(w.target); err != nil || len(got) != 0 {
		t.Fatalf("got %q, err %v", got, err)
	}
	if _, err := w.target.Write([]byte("late")); err != nil {
		t.Fatal(err)
	}
	if err := w.target.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(w.caller); err != nil || string(got) != "late" {
		t.Fatalf("got %q, err %v", got, err)
	}
	w.wantPassed(t)
	if sent, received := w.count.Sent.Load(), w.count.Received.Load(); sent != 0 || received != 4 {
		t.Fatalf("counted %d and %d", sent, received)
	}
}

func TestPassTellsTheOtherSideOfACut(t *testing.T) {
	w := newWay(t, 0)
	w.target.Reset(protocol.CodeUnreachable)
	_, err := w.caller.Read(make([]byte, 1))
	wantCode(t, err, protocol.CodeUnreachable, true, false)
	w.wantPassed(t)
}

// The caller waits for nothing that would show the loss: the target ended its direction already.
func TestPassNoticesALostMachine(t *testing.T) {
	w := newWay(t, 0)
	if err := w.target.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(w.caller); err != nil {
		t.Fatal(err)
	}
	w.targetSession.Close(protocol.CodeShutdown)
	testwait.Until(t, 10*time.Second, "the caller to learn of the loss", func() bool {
		_, err := w.caller.Write([]byte("x"))
		return err != nil
	})
	_, err := w.caller.Write([]byte("x"))
	wantCode(t, err, protocol.CodeOffline, true, false)
	w.wantPassed(t)
}

// A target that takes nothing holds its caller up, so the server keeps no more than the windows.
func TestPassHoldsTheCallerUp(t *testing.T) {
	const window = protocol.InitialWindow
	w := newWay(t, window)
	w.targetSession.mu.Lock()
	room := w.targetSession.cfg.Window
	w.targetSession.mu.Unlock()
	data := payload(room + 4*window)
	wrote := make(chan error, 1)
	go func() {
		_, err := w.caller.Write(data)
		wrote <- err
	}()
	s := w.fromCaller
	testwait.Until(t, 10*time.Second, "the server to be full", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return w.callerAtServer.buf.Len()+w.callerAtServer.held+w.callerAtServer.allowed <= window && w.callerAtServer.allowed == 0
	})
	select {
	case err := <-wrote:
		t.Fatalf("the caller sent everything, err %v", err)
	default:
	}
	got := make([]byte, len(data))
	if _, err := io.ReadFull(w.target, got); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the data changed, err %v", err)
	}
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
}
