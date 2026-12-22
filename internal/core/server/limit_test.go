package server

import (
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func change(t *testing.T, s *Server, person, speed, connections string) Limited {
	t.Helper()
	c, err := ParseLimitChange(person, speed, connections)
	var done Limited
	if err == nil {
		done, err = s.SetLimits(t.Context(), c)
	}
	if err != nil {
		t.Fatal(err)
	}
	return done
}

func holding(t *testing.T, s *Server, person string) Limits {
	t.Helper()
	members, err := s.Members(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.Person == person {
			return m.Limits
		}
	}
	t.Fatalf("no member %s", person)
	return Limits{}
}

func TestLimitsDefaultAndDeviation(t *testing.T) {
	s := newExported(t)
	if got := holding(t, s, "Ada"); got != (Limits{}) {
		t.Fatalf("limits without a setting: %+v", got)
	}
	change(t, s, "", "2MiB", "3")
	change(t, s, "Ada", "none", "")
	change(t, s, "Bob", "1.5 KiB/s", "1")
	if ada, bob := holding(t, s, "Ada"), holding(t, s, "Bob"); ada != (Limits{Connections: 3}) || bob != (Limits{Speed: 1536, Connections: 1}) {
		t.Fatalf("got %+v and %+v", ada, bob)
	}
	done := change(t, s, "Ada", "default", "")
	if done.Own.Speed != nil || done.Limits != (Limits{Speed: 2 << 20, Connections: 3}) {
		t.Fatalf("got %+v", done)
	}
	if got := change(t, s, "", "none", "none"); got.Limits != (Limits{}) || holding(t, s, "Bob").Connections != 1 {
		t.Fatalf("got %+v", got)
	}
	for _, bad := range [][3]string{{"", "-1", ""}, {"", "1B", ""}, {"", "2000GiB", ""}, {"", "NaN", ""}, {"", "0", ""},
		{"", "", "-2"}, {"", "", "0"}, {"", "", "9999999"}, {"", "default", ""}, {"", "", ""}, {"Nobody", "none", ""}} {
		c, err := ParseLimitChange(bad[0], bad[1], bad[2])
		if err == nil {
			_, err = s.SetLimits(t.Context(), c)
		}
		if err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}

func member(t *testing.T, s *Server, name string) (id protocol.MemberID) {
	t.Helper()
	var b []byte
	if err := s.store.SQL().QueryRow("SELECT id FROM members WHERE name = ?", name).Scan(&b); err != nil {
		t.Fatal(err)
	}
	copy(id[:], b)
	return id
}

func TestLimitedConnections(t *testing.T) {
	s := newExported(t)
	ada, bob := member(t, s, "Ada"), member(t, s, "Bob")
	change(t, s, "Ada", "", "2")

	// However many ask at once, from whichever machine, only two get in.
	var mu sync.Mutex
	var releases []func()
	var asked sync.WaitGroup
	for range 20 {
		asked.Go(func() {
			_, release, code := s.admit(t.Context(), ada)
			mu.Lock()
			defer mu.Unlock()
			switch code {
			case 0:
				releases = append(releases, release)
			case protocol.CodeTooManyStreams:
			default:
				t.Errorf("got %v", code)
			}
		})
	}
	asked.Wait()
	if len(releases) != 2 {
		t.Fatalf("%d got in", len(releases))
	}
	pace, release, code := s.admit(t.Context(), bob)
	if code != 0 {
		t.Fatalf("another member got %v", code)
	}

	// A smaller number ends nothing, a new speed holds for what runs.
	change(t, s, "", "1MiB", "")
	change(t, s, "Ada", "", "1")
	if pace.speed.Load() != 1<<20 || s.meters[ada].running != 2 {
		t.Fatalf("got %d and %d", pace.speed.Load(), s.meters[ada].running)
	}
	releases[0]()
	if _, _, code := s.admit(t.Context(), ada); code != protocol.CodeTooManyStreams {
		t.Fatalf("got %v", code)
	}
	releases[1]()
	release()
	if len(s.meters) != 0 {
		t.Fatalf("%d meters are left", len(s.meters))
	}
}

// fakeClock moves on by whatever somebody waits for.
type fakeClock struct {
	mu     sync.Mutex
	passed time.Duration
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Unix(1000, 0).Add(c.passed)
}

func (c *fakeClock) after(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.passed += d
	ch := make(chan time.Time, 1)
	ch <- time.Time{}
	return ch
}

// through lets total bytes through in frames and returns how long that took on the clock.
func through(m *meter, c *fakeClock, total int) time.Duration {
	began := c.now()
	for total > 0 {
		total -= m.Wait(min(total, protocol.MaxFramePayload), nil, nil)
	}
	return c.now().Sub(began)
}

func TestMeterKeepsTheSpeed(t *testing.T) {
	c := &fakeClock{}
	m := newMeter(c.now, c.after)
	if m.Wait(protocol.MaxFramePayload, nil, nil) != protocol.MaxFramePayload || c.passed != 0 {
		t.Fatal("no limit held something back")
	}
	for _, speed := range []int{1, 1000, 1 << 20, 1 << 30} {
		m.speed.Store(int64(speed))
		total := min(10*speed, 1<<22)
		want := time.Duration(total) * time.Second / time.Duration(speed)
		if got := through(m, c, total); got < want*9/10-catchUp || got > want*11/10+time.Second {
			t.Errorf("%d B at %d B/s took %v", total, speed, got)
		}
	}
}

func TestMeterSharesAndLetsGo(t *testing.T) {
	c := &fakeClock{}
	m := newMeter(c.now, c.after)
	m.speed.Store(1 << 20)

	// Both streams get their turns, whatever the other one takes.
	var mu sync.Mutex
	got := [2]int{}
	var both sync.WaitGroup
	for i := range got {
		both.Go(func() {
			for done := false; !done; {
				n := m.Wait(protocol.MaxFramePayload, nil, nil)
				mu.Lock()
				got[i] += n
				done = got[0] >= 1<<20 && got[1] >= 1<<20
				mu.Unlock()
			}
		})
	}
	finishes(t, "both streams to get through", both.Wait)

	// A stream that waits for a time that never comes ends with a cut, also one that waits for its turn.
	never := newMeter(c.now, func(time.Duration) <-chan time.Time { return nil })
	never.speed.Store(MinSpeed)
	never.Wait(MinSpeed, nil, nil)
	never.Wait(MinSpeed, nil, nil) // the first one was free to catch up
	cut := make(chan struct{})
	ended := make(chan int, 2)
	for range 2 {
		go func() { ended <- never.Wait(MinSpeed, nil, cut) }()
	}
	close(cut)
	finishes(t, "the waiting streams to end", func() {
		for range 2 {
			if n := <-ended; n != 0 {
				t.Errorf("got %d", n)
			}
		}
	})
}

// finishes waits for wait to return.
func finishes(t *testing.T, what string, wait func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { wait(); close(done) }()
	testwait.Until(t, 10*time.Second, what, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

// A waiting stream looks again, so a lifted limit frees it.
func TestMeterTakesAChange(t *testing.T) {
	c := &fakeClock{}
	m := newMeter(c.now, nil)
	m.speed.Store(MinSpeed)
	m.after = func(d time.Duration) <-chan time.Time {
		m.speed.Store(0)
		return c.after(d)
	}
	m.next = c.now().Add(time.Hour)
	if n := m.Wait(100, nil, nil); n != 100 || c.passed > time.Second {
		t.Fatalf("got %d after %v", n, c.passed)
	}
}
