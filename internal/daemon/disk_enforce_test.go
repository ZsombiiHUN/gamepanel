package daemon

import (
	"testing"
	"time"

	"github.com/ZsombiiHUN/gamepanel/internal/daemon/runtime"
)

// A running server is measured every stats tick when it is near its limit,
// by size or by how fast it grows, and at the normal interval otherwise.
func TestNearTheLimitIsMeasuredMoreOften(t *testing.T) {
	t.Parallel()
	d := newTestDaemon(t, runtime.NewFake())
	id := uuidN(1)
	addServer(t, d, id, 100)
	const limit = 100 << 20
	ttl, tick := d.cfg.diskTTL(), d.cfg.statsEvery()/2 // a near server's figure may be half a tick old
	now := time.Now()
	d.fsUsedHook = func() int64 { return 5 << 30 } // the filesystem has not grown
	for name, tc := range map[string]struct {
		bytes, prev int64
		since       time.Duration // between the two measurements
		took        time.Duration
		want        time.Duration
	}{
		"never measured":                {bytes: -1, want: ttl},
		"far below, steady":             {bytes: 10 << 20, prev: 10 << 20, since: 30 * time.Second, want: ttl},
		"at 80 percent":                 {bytes: 80 << 20, prev: 80 << 20, since: 30 * time.Second, want: tick},
		"over the limit":                {bytes: 120 << 20, want: tick},
		"growing slowly":                {bytes: 20 << 20, prev: 19 << 20, since: 30 * time.Second, want: ttl},
		"growing toward it fast":        {bytes: 40 << 20, prev: 10 << 20, since: 30 * time.Second, want: tick},
		"shrinking":                     {bytes: 50 << 20, prev: 70 << 20, since: 30 * time.Second, want: ttl},
		"near, but each walk takes 20s": {bytes: 90 << 20, took: 20 * time.Second, want: ttl},
		"near, walk takes 2s":           {bytes: 90 << 20, took: 2 * time.Second, want: 8*time.Second - d.cfg.statsEvery()/2},
	} {
		c := d.cacheFor(id)
		c.mu.Lock()
		c.bytes, c.prev, c.took = tc.bytes, tc.prev, tc.took
		c.at, c.walked, c.prevAt, c.fsBase = now, now, time.Time{}, 5<<30
		if tc.bytes < 0 {
			c.at = time.Time{}
		}
		if tc.since > 0 {
			c.prevAt = now.Add(-tc.since)
		}
		c.mu.Unlock()
		if got, _ := d.enforceAge(id, limit); got != tc.want {
			t.Errorf("%s: measured every %v, want %v", name, got, tc.want)
		}
	}
}

// The walk records the figure before it, so growth can be told.
func TestAWalkKeepsThePreviousFigure(t *testing.T) {
	t.Parallel()
	d := newTestDaemon(t, runtime.NewFake())
	id := uuidN(1)
	addServer(t, d, id, 100)
	sizes := make(chan int64, 2)
	d.walkHook = func(string) (int64, error) { return <-sizes, nil }
	sizes <- 10 << 20
	if _, err := d.diskUsage(id); err != nil {
		t.Fatal(err)
	}
	d.cacheFor(id).invalidate()
	sizes <- 30 << 20
	if _, err := d.diskUsage(id); err != nil {
		t.Fatal(err)
	}
	c := d.cacheFor(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.prev != 10<<20 || c.bytes != 30<<20 || c.prevAt.IsZero() {
		t.Fatalf("prev %d, bytes %d, prevAt %v", c.prev, c.bytes, c.prevAt)
	}
}

// A server that fills up between two walks is caught by the filesystem
// growing by more than the room it had left.
func TestFilesystemGrowthTriggersAWalk(t *testing.T) {
	t.Parallel()
	d := newTestDaemon(t, runtime.NewFake())
	id := uuidN(1)
	addServer(t, d, id, 100)
	var fs int64 = 5 << 30
	d.fsUsedHook = func() int64 { return fs }
	d.walkHook = func(string) (int64, error) { return 10 << 20, nil }
	if _, err := d.diskUsage(id); err != nil {
		t.Fatal(err)
	}
	ttl, tick := d.cfg.diskTTL(), d.cfg.statsEvery()/2
	for _, step := range []struct {
		grown int64
		want  time.Duration
	}{{0, ttl}, {50 << 20, ttl}, {70 << 20, tick}, {500 << 20, tick}} {
		fs = 5<<30 + step.grown
		got, wait := d.enforceAge(id, 100<<20)
		if got != step.want {
			t.Errorf("filesystem grew %d MB, server at 10 of 100 MB: measured every %v, want %v", step.grown>>20, got, step.want)
		}
		if wait != (got == tick) { // the fake walk is instant
			t.Errorf("filesystem grew %d MB: wait %v", step.grown>>20, wait)
		}
	}
	fs = -1 // unreadable: no trigger
	if got, _ := d.enforceAge(id, 100<<20); got != ttl {
		t.Errorf("filesystem unreadable: %v, want %v", got, ttl)
	}
}
