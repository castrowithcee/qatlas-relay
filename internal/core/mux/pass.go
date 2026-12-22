package mux

import (
	"io"
	"sync"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Count is how many bytes Pass moved so far. It may be read while Pass runs.
type Count struct {
	Sent     atomic.Int64 // from a to b
	Received atomic.Int64 // from b to a
}

// Pass joins two streams of different sessions until both directions ended or one stream was cut: data, the end of a
// direction and a cut go from each to the other. A stream that ends with its whole session shows as
// protocol.CodeOffline on the other one. What it moves is added to n.
func Pass(a, b *Stream, n *Count) {
	var both sync.WaitGroup
	both.Go(func() { pass(b, a, &n.Sent) })
	both.Go(func() { pass(a, b, &n.Received) })
	done := make(chan struct{})
	go func() { both.Wait(); close(done) }()
	// Neither direction may be waiting on the stream that is cut, so nobody else would notice.
	select {
	case <-a.cut:
		b.Reset(a.reason())
	case <-b.cut:
		a.Reset(b.reason())
	case <-done:
	}
	<-done
}

// pass moves one direction. It leaves a cut of either stream to Pass.
func pass(dst, src *Stream, moved *atomic.Int64) {
	p := make([]byte, protocol.MaxFramePayload)
	for {
		n, err := src.take(p)
		if err == io.EOF {
			_ = dst.CloseWrite()
			return
		}
		if err != nil {
			return
		}
		sent, err := dst.Write(p[:n])
		moved.Add(int64(sent))
		if err != nil {
			return
		}
		src.giveBack(n)
	}
}

// reason is why a cut stream ended, for the machine at the other end of the way.
func (st *Stream) reason() protocol.Code {
	st.session.mu.Lock()
	defer st.session.mu.Unlock()
	if st.err.Link {
		return protocol.CodeOffline
	}
	return st.err.Code
}
