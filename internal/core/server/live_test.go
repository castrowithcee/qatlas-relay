package server

import (
	"testing"
	"time"
)

func TestLiveMeasuresTheRate(t *testing.T) {
	s := New(Settings{}, nil, "v0.1.0")
	f := &flow{service: "echo"}
	untrack := s.track(f)
	at := func(seconds int) time.Time { return f.since.Add(time.Duration(seconds) * time.Second) }
	wants := func(now time.Time, sent, received int64) {
		t.Helper()
		if got := s.live(now).Connections; len(got) != 1 || got[0].SentRate != sent || got[0].ReceivedRate != received {
			t.Fatalf("got %+v, want the rates %d and %d", got, sent, received)
		}
	}
	f.count.Sent.Add(500)
	wants(f.since, 500, 0)
	wants(at(5), 100, 0)
	s.sample(at(1))
	f.count.Received.Add(600)
	s.sample(at(2))
	wants(at(3), 0, 300) // what moved since the note before the last one
	s.sample(at(3))
	s.sample(at(4))
	wants(at(4), 0, 0)
	untrack()
	if got := s.live(at(5)).Connections; len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}
