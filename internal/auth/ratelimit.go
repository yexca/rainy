package auth

import (
	"sync"
	"time"
)

// maxLimiterEntries caps the in-memory limiter map so an attacker sending arbitrary
// distinct usernames or spoofed IPs cannot exhaust server memory.
const maxLimiterEntries = 10000

// Limiter is an in-memory counter of failed credential checks: after max failures within
// window a key is locked for lockout. Concurrent in-flight attempts count against max so a
// parallel burst cannot bypass the threshold. Web sign-in, the setup code, password changes
// and Subsonic authentication each have their own Limiter with their own limits.
type Limiter struct {
	mu        sync.Mutex
	now       func() time.Time
	max       int
	window    time.Duration
	lockout   time.Duration
	entries   map[string]*limitEntry
	lastSweep time.Time
}

type limitEntry struct {
	failures    int
	inflight    int
	windowStart time.Time
	lockedUntil time.Time
}

// NewLimiter creates a Limiter that reads the time from now.
func NewLimiter(max int, window, lockout time.Duration, now func() time.Time) *Limiter {
	return &Limiter{max: max, window: window, lockout: lockout, now: now, entries: map[string]*limitEntry{}}
}

// Acquire reports whether none of keys is locked out or already has max failures and
// in-flight attempts. When allowed, it takes a slot on each non-empty key; the caller must
// release them with Finish and the same keys on every path.
func (l *Limiter) Acquire(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	for _, key := range keys {
		if key == "" {
			continue
		}
		if e := l.entries[key]; e != nil {
			if now.Before(e.lockedUntil) {
				return false
			}
			if now.Sub(e.windowStart) > l.window {
				e.failures, e.windowStart = 0, now
			}
			if e.failures+e.inflight >= l.max {
				return false
			}
		}
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		e := l.entries[key]
		if e == nil {
			l.ensureCapacity(now)
			e = &limitEntry{windowStart: now}
			l.entries[key] = e
		}
		e.inflight++
	}
	return true
}

// Finish releases the slots taken by Acquire. When failed is true, each key
// records a failure (locking it once failures >= max).
func (l *Limiter) Finish(failed bool, keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, key := range keys {
		if key == "" {
			continue
		}
		e := l.entries[key]
		if e == nil {
			if !failed {
				continue
			}
			l.ensureCapacity(now)
			e = &limitEntry{windowStart: now}
			l.entries[key] = e
		}
		if e.inflight > 0 {
			e.inflight--
		}
		if failed {
			if !now.Before(e.lockedUntil) {
				if now.Sub(e.windowStart) > l.window {
					e.failures, e.windowStart = 0, now
				}
				e.failures++
				if e.failures >= l.max {
					e.lockedUntil = now.Add(l.lockout)
					e.failures, e.windowStart = 0, now
				}
			}
		} else if e.failures == 0 && e.inflight == 0 && !now.Before(e.lockedUntil) {
			delete(l.entries, key)
		}
	}
}

// Reset forgets key (keeping any active inflight count intact).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.entries[key]; e != nil {
		if e.inflight > 0 {
			e.failures, e.lockedUntil = 0, time.Time{}
		} else {
			delete(l.entries, key)
		}
	}
}

// ensureCapacity keeps len(l.entries) bounded (caller holds mu).
func (l *Limiter) ensureCapacity(now time.Time) {
	if len(l.entries) < maxLimiterEntries {
		return
	}
	l.sweepAll(now)
	if len(l.entries) < maxLimiterEntries {
		return
	}
	// Evict unlocked idle entries first, then any idle entry to stay bounded.
	for k, e := range l.entries {
		if e.inflight == 0 && !now.Before(e.lockedUntil) {
			delete(l.entries, k)
			if len(l.entries) < maxLimiterEntries {
				return
			}
		}
	}
	for k, e := range l.entries {
		if e.inflight == 0 {
			delete(l.entries, k)
			if len(l.entries) < maxLimiterEntries {
				return
			}
		}
	}
}

// sweep drops stale entries at most once per window (caller holds mu).
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.sweepAll(now)
}

func (l *Limiter) sweepAll(now time.Time) {
	l.lastSweep = now
	for k, e := range l.entries {
		if e.inflight == 0 && !now.Before(e.lockedUntil) && now.Sub(e.windowStart) > l.window {
			delete(l.entries, k)
		}
	}
}
