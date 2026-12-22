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

// Pace holds back what Pass moves. Wait blocks until some of n bytes may go on and returns how many, or 0 once one of
// the two channels is closed. It is called for both directions at once.
type Pace interface {
	Wait(n int, one, other <-chan struct{}) int
}

// Pass joins two streams of different sessions until both directions ended or one stream was cut: data, the end of a
// direction and a cut go from each to the other. A stream that ends with its whole session shows as
// protocol.CodeOffline on the other one. What it moves is added to n, and pace, where it is not nil, decides
// how fast that goes.
func Pass(a, b *Stream, n *Count, pace Pace) {
	var both sync.WaitGroup
	both.Go(func() { pass(b, a, &n.Sent, pace) })
	both.Go(func() { pass(a, b, &n.Received, pace) })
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
func pass(dst, src *Stream, moved *atomic.Int64, pace Pace) {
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
		// Waiting here fills the window of src, so its sender stops.
		for rest := p[:n]; len(rest) > 0; {
			k := len(rest)
			if pace != nil {
				if k = pace.Wait(k, src.cut, dst.cut); k == 0 {
					return
				}
			}
			sent, err := dst.Write(rest[:k])
			moved.Add(int64(sent))
			if err != nil {
				return
			}
			src.giveBack(k)
			rest = rest[k:]
		}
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
