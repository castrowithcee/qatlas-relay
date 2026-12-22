package server

import (
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// penalty says how failures turn into waiting time: the first free ones cost nothing, then the wait doubles from
// base up to most. One failure is forgotten after every forget.
type penalty struct {
	free         int
	base, most   time.Duration
	forget       time.Duration
	entriesLimit int
}

var (
	// Many machines can share a source behind NAT, so it gets more patience than a single key.
	sourcePenalty = penalty{free: 10, base: time.Second, most: 5 * time.Minute, forget: 30 * time.Second, entriesLimit: 1 << 16}
	keyPenalty    = penalty{free: 3, base: 10 * time.Second, most: 5 * time.Minute, forget: time.Minute, entriesLimit: 1 << 16}
	// Here every access request of a person counts, whatever becomes of it.
	accessPenalty = penalty{free: 20, base: time.Minute, most: time.Hour, forget: 10 * time.Minute, entriesLimit: 1 << 16}
)

type failures struct {
	count   int
	counted time.Time // when count was last brought up to date
	until   time.Time
}

// counter remembers the failures of sources or keys.
type counter[K comparable] struct {
	penalty
	entries map[K]*failures
}

func newCounter[K comparable](p penalty) *counter[K] {
	return &counter[K]{penalty: p, entries: map[K]*failures{}}
}

// refresh forgets what is old enough and reports whether nothing is left.
func (c *counter[K]) refresh(f *failures, now time.Time) bool {
	n := int(now.Sub(f.counted) / c.forget)
	if n > 0 {
		f.count = max(0, f.count-n)
		f.counted = f.counted.Add(time.Duration(n) * c.forget)
	}
	return f.count == 0 && !now.Before(f.until)
}

// wait is how long k still has to wait.
func (c *counter[K]) wait(k K, now time.Time) time.Duration {
	if f := c.entries[k]; f != nil {
		return max(0, f.until.Sub(now))
	}
	return 0
}

func (c *counter[K]) fail(k K, now time.Time) {
	f := c.entries[k]
	if f == nil {
		c.makeRoom(now)
		f = &failures{counted: now}
		c.entries[k] = f
	}
	c.refresh(f, now)
	f.count++
	if over := f.count - c.free; over > 0 {
		d := c.most
		if over < 30 {
			d = min(c.most, c.base<<(over-1))
		}
		f.until = now.Add(d)
	}
}

// makeRoom keeps the memory bounded. Under a flood of new sources it drops a few entries at random.
func (c *counter[K]) makeRoom(now time.Time) {
	if len(c.entries) < c.entriesLimit {
		return
	}
	for k, f := range c.entries {
		if c.refresh(f, now) {
			delete(c.entries, k)
		}
	}
	for k := range c.entries {
		if len(c.entries) < c.entriesLimit*7/8 {
			return
		}
		delete(c.entries, k)
	}
}

// Limits of connections that have not proven who they are.
const (
	maxPending          = 256
	maxPendingPerSource = 16
)

// brake slows down whoever keeps failing and bounds the connections that are not admitted yet.
type brake struct {
	now func() time.Time

	mu       sync.Mutex
	pending  int
	bySource map[string]int
	sources  *counter[string]
	keys     *counter[string]
	access   *counter[protocol.MemberID]
}

func newBrake() *brake {
	return &brake{now: time.Now, bySource: map[string]int{}, sources: newCounter[string](sourcePenalty), keys: newCounter[string](keyPenalty),
		access: newCounter[protocol.MemberID](accessPenalty)}
}

// enter counts a new connection until leave is called. A wait above 0 means it has to be turned away, and a nil
// leave that there is not even room to say so.
func (b *brake) enter(source string) (wait time.Duration, leave func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending >= maxPending {
		return 0, nil
	}
	wait = b.sources.wait(source, b.now())
	if wait == 0 && b.bySource[source] >= maxPendingPerSource {
		wait = time.Second
	}
	b.pending++
	b.bySource[source]++
	return wait, sync.OnceFunc(func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.pending--
		if b.bySource[source]--; b.bySource[source] == 0 {
			delete(b.bySource, source)
		}
	})
}

func (b *brake) failSource(source string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sources.fail(source, b.now())
}

// failKey counts only keys whose owner was proven, so nobody can slow down the key of somebody else.
func (b *brake) failKey(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.keys.fail(key, b.now())
}

func (b *brake) keyBlocked(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.keys.wait(key, b.now()) > 0
}

// asksTooOften counts an access request of member and reports whether it comes too early after many others.
func (b *brake) asksTooOften(member protocol.MemberID) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.access.wait(member, b.now()) > 0 {
		return true
	}
	b.access.fail(member, b.now())
	return false
}
