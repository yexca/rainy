package auth

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testMax     = 3
	testWindow  = time.Minute
	testLockout = 5 * time.Minute
)

func newTestLimiter() (*Limiter, *clock) {
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	return NewLimiter(testMax, testWindow, testLockout, c.now), c
}

// attempt makes one complete attempt and reports whether it was let through.
func attempt(l *Limiter, failed bool, keys ...string) bool {
	if !l.Acquire(keys...) {
		return false
	}
	l.Finish(failed, keys...)
	return true
}

// failTimes records n failures, each of which must be let through.
func failTimes(t *testing.T, l *Limiter, n int, keys ...string) {
	t.Helper()
	for i := range n {
		if !attempt(l, true, keys...) {
			t.Fatalf("failure %d of %v was refused", i+1, keys)
		}
	}
}

// Guesses sent in parallel are all in flight before the first one is found wrong, so they
// must count against the limit while they run.
func TestLimiterParallelBurst(t *testing.T) {
	l, _ := newTestLimiter()
	var granted atomic.Int32
	var wg sync.WaitGroup
	for range 20 * testMax {
		wg.Go(func() {
			if l.Acquire("ip:192.0.2.1") {
				granted.Add(1)
			}
		})
	}
	wg.Wait()
	if n := granted.Load(); n != testMax {
		t.Fatalf("%d parallel attempts were let through, want %d", n, testMax)
	}
	for range testMax {
		l.Finish(true, "ip:192.0.2.1")
	}
	if l.Acquire("ip:192.0.2.1") {
		t.Fatal("the key is not locked after the burst failed")
	}
}

func TestLimiterAddsFailuresAndInFlightAttempts(t *testing.T) {
	l, _ := newTestLimiter()
	failTimes(t, l, testMax-1, "k")
	if !l.Acquire("k") {
		t.Fatal("the last attempt within the limit was refused")
	}
	if l.Acquire("k") {
		t.Fatal("an attempt beyond the limit was let through while another was in flight")
	}
}

// Attempts that do not fail give their slot back, or a busy address would lock itself out.
func TestLimiterReleasesSlots(t *testing.T) {
	l, _ := newTestLimiter()
	for i := range 3 * testMax {
		if !attempt(l, false, "k") {
			t.Fatalf("attempt %d was refused although none failed", i+1)
		}
	}
	if len(l.entries) != 0 {
		t.Fatalf("%d entries kept without a failure", len(l.entries))
	}
}

func TestLimiterLocksAndExpires(t *testing.T) {
	l, c := newTestLimiter()
	failTimes(t, l, testMax, "k")
	if l.Acquire("k") {
		t.Fatal("the key is not locked")
	}
	if !attempt(l, false, "other") {
		t.Fatal("another key was locked too")
	}
	// The lock outlasts the window in which the failures were counted.
	c.add(testLockout - time.Second)
	if l.Acquire("k") {
		t.Fatal("the lock ended early")
	}
	c.add(time.Second)
	failTimes(t, l, testMax-1, "k")
	if !attempt(l, false, "k") {
		t.Fatal("failures from before the lock were counted again")
	}
}

func TestLimiterForgetsFailuresOutsideTheWindow(t *testing.T) {
	t.Run("before the attempt", func(t *testing.T) {
		l, c := newTestLimiter()
		failTimes(t, l, testMax-1, "k")
		c.add(testWindow + time.Second)
		failTimes(t, l, testMax-1, "k")
		if !attempt(l, false, "k") {
			t.Fatal("failures outside the window were counted")
		}
	})
	t.Run("while the attempt runs", func(t *testing.T) {
		l, c := newTestLimiter()
		failTimes(t, l, testMax-1, "k")
		if !l.Acquire("k") {
			t.Fatal("refused within the limit")
		}
		c.add(testWindow + time.Second)
		l.Finish(true, "k")
		if !attempt(l, false, "k") {
			t.Fatal("failures outside the window were counted")
		}
	})
}

// A success on a shared key, such as an IP, must not clear the failures made from it.
func TestLimiterSuccessKeepsFailures(t *testing.T) {
	l, _ := newTestLimiter()
	failTimes(t, l, testMax-1, "k")
	if !attempt(l, false, "k") {
		t.Fatal("refused within the limit")
	}
	failTimes(t, l, 1, "k")
	if l.Acquire("k") {
		t.Fatal("the success cleared earlier failures")
	}
}

func TestLimiterChecksEveryKey(t *testing.T) {
	l, _ := newTestLimiter()
	failTimes(t, l, testMax, "user:example")
	// A refused attempt takes no slot on the keys that are still open, in either order.
	for range 2 * testMax {
		if l.Acquire("ip:192.0.2.1", "user:example") || l.Acquire("user:example", "ip:192.0.2.1") {
			t.Fatal("a locked key was let through beside an open one")
		}
	}
	if !attempt(l, false, "ip:192.0.2.1") {
		t.Fatal("refused attempts spent the other key's limit")
	}
	// Empty keys stand for "no such key" and are never counted.
	for range 2 * testMax {
		if !attempt(l, true, "") {
			t.Fatal("the empty key was limited")
		}
	}
}

func TestLimiterReset(t *testing.T) {
	l, _ := newTestLimiter()
	failTimes(t, l, testMax-1, "k")
	l.Reset("k")
	failTimes(t, l, testMax-1, "k")

	// Attempts in flight survive a reset, so it cannot widen a parallel burst.
	l, _ = newTestLimiter()
	for range testMax {
		if !l.Acquire("k") {
			t.Fatal("refused within the limit")
		}
	}
	l.Reset("k")
	if l.Acquire("k") {
		t.Fatal("the reset forgot the attempts in flight")
	}
}

func TestLimiterSweepsStaleKeys(t *testing.T) {
	l, c := newTestLimiter()
	failTimes(t, l, 1, "stale")
	failTimes(t, l, testMax, "locked")
	if !l.Acquire("running") {
		t.Fatal("refused within the limit")
	}
	c.add(testWindow + time.Second)
	if !attempt(l, true, "new") {
		t.Fatal("refused within the limit")
	}
	if l.entries["stale"] != nil {
		t.Error("a key without recent failures was kept")
	}
	for _, key := range []string{"locked", "running", "new"} {
		if l.entries[key] == nil {
			t.Errorf("the %s key was dropped", key)
		}
	}
}

// The map stays bounded when a client makes up keys: an idle unlocked key makes room first,
// then a locked one, and never one with an attempt in flight.
func TestLimiterIsBounded(t *testing.T) {
	l, c := newTestLimiter()
	now := c.now()
	l.lastSweep = now
	for i := range maxLimiterEntries - 3 {
		l.entries["running-"+strconv.Itoa(i)] = &limitEntry{windowStart: now, inflight: 1}
	}
	l.entries["idle"] = &limitEntry{windowStart: now, failures: 1}
	l.entries["locked-0"] = &limitEntry{windowStart: now, lockedUntil: now.Add(testLockout)}
	l.entries["locked-1"] = &limitEntry{windowStart: now, lockedUntil: now.Add(testLockout)}

	// Each new key drops exactly one other: the idle one, then one of the locked ones.
	for i, wantLocked := range []int{2, 1} {
		if !l.Acquire("new-" + strconv.Itoa(i)) {
			t.Fatal("a new key was refused")
		}
		if l.entries["idle"] != nil {
			t.Fatal("the idle key was kept")
		}
		locked := 0
		for _, e := range l.entries {
			if now.Before(e.lockedUntil) {
				locked++
			}
		}
		if locked != wantLocked || len(l.entries) != maxLimiterEntries {
			t.Fatalf("new key %d: %d locked of %d entries, want %d of %d", i, locked, len(l.entries), wantLocked, maxLimiterEntries)
		}
	}
}
