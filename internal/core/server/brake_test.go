package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func TestPenaltyGrowsAndFades(t *testing.T) {
	c := newCounter[string](penalty{free: 2, base: time.Second, most: 5 * time.Second, forget: time.Minute, entriesLimit: 8})
	now := time.Unix(1000, 0)
	for i, want := range []time.Duration{0, 0, time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second} {
		c.fail("a", now)
		if got := c.wait("a", now); got != want {
			t.Errorf("after %d failures: wait %v, want %v", i+1, got, want)
		}
	}
	if got := c.wait("b", now); got != 0 {
		t.Errorf("another source waits %v", got)
	}
	// Five of the six failures are forgotten, so the next one is free again.
	now = now.Add(5 * time.Minute)
	c.fail("a", now)
	if got := c.wait("a", now); got != 0 {
		t.Errorf("wait %v after a long pause", got)
	}
	for i := range 100 {
		c.fail(fmt.Sprint(i), now)
	}
	if len(c.entries) > 8 {
		t.Errorf("%d entries", len(c.entries))
	}
}

func TestPendingConnectionsAreBounded(t *testing.T) {
	b := newBrake()
	var leave []func()
	for range maxPendingPerSource {
		wait, l := b.enter("a")
		if wait != 0 || l == nil {
			t.Fatalf("wait %v", wait)
		}
		leave = append(leave, l)
	}
	if wait, l := b.enter("a"); wait == 0 || l == nil {
		t.Fatal("one source takes more than its share")
	} else {
		l()
	}
	leave[0]()
	leave[0]() // counts once
	if wait, _ := b.enter("a"); wait != 0 {
		t.Fatal("a place did not become free")
	}
	if wait, _ := b.enter("a"); wait == 0 {
		t.Fatal("leaving twice freed two places")
	}
	for i := b.pending; i < maxPending; i++ {
		b.enter(fmt.Sprint(i))
	}
	if _, l := b.enter("b"); l != nil {
		t.Fatal("no limit for all sources together")
	}
}

func TestSource(t *testing.T) {
	s := &Server{settings: Settings{Config: Config{Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}}}
	for _, c := range []struct {
		remote    string
		forwarded []string
		want      string
	}{
		{"192.0.2.1:5", nil, "192.0.2.1"},
		{"192.0.2.1:5", []string{"198.51.100.7"}, "192.0.2.1"}, // not the proxy
		{"127.0.0.1:5", nil, "127.0.0.1"},
		{"127.0.0.1:5", []string{"203.0.113.9, 198.51.100.7"}, "198.51.100.7"},
		{"127.0.0.1:5", []string{"203.0.113.9", "198.51.100.7"}, "198.51.100.7"},
		{"127.0.0.1:5", []string{"nonsense"}, "127.0.0.1"},
		{"[::ffff:127.0.0.1]:5", []string{"198.51.100.7"}, "198.51.100.7"},
		{"[2001:db8:1:2:3::4]:5", nil, "2001:db8:1:2::/64"},
	} {
		r := &http.Request{RemoteAddr: c.remote, Header: http.Header{}}
		for _, f := range c.forwarded {
			r.Header.Add("X-Forwarded-For", f)
		}
		if got := s.source(r); got != c.want {
			t.Errorf("%s %q: got %s, want %s", c.remote, c.forwarded, got, c.want)
		}
	}
}
