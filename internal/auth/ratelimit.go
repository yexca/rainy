package auth

import (
	"sync"
	"time"
)

// maxLimiterEntries caps the in-memory limiter map so an attacker sending arbitrary
// distinct usernames or spoofed IPs cannot exhaust server memory.
const maxLimiterEntries = 10000

// limiter is an in-memory failure counter: after max failures within window a key is
// locked for lockout. Concurrent in-flight attempts count against max so a parallel
// burst cannot bypass the threshold.
type limiter struct {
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

func newLimiter(max int, window, lockout time.Duration, now func() time.Time) *limiter {
	return &limiter{max: max, window: window, lockout: lockout, now: now, entries: map[string]*limitEntry{}}
}

// acquire checks whether any of keys is locked out or already has max failures+inflight.
// When allowed, it increments inflight on each non-empty key; the caller must release via
// finish(failed, resetKeys, keys...).
func (l *limiter) acquire(keys ...string) bool {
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

// finish releases an inflight slot acquired via acquire. When failed is true, each key
// records a failure (locking it once failures >= max).
func (l *limiter) finish(failed bool, keys ...string) {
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

// locked reports whether key is currently locked out.
func (l *limiter) locked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	return e != nil && l.now().Before(e.lockedUntil)
}

// fail records a failure for key, locking it when the threshold is reached.
func (l *limiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	e := l.entries[key]
	if e == nil {
		l.ensureCapacity(now)
		e = &limitEntry{windowStart: now}
		l.entries[key] = e
	}
	if now.Before(e.lockedUntil) {
		return
	}
	if now.Sub(e.windowStart) > l.window {
		e.failures, e.windowStart = 0, now
	}
	e.failures++
	if e.failures >= l.max {
		e.lockedUntil = now.Add(l.lockout)
		e.failures, e.windowStart = 0, now
	}
}

// reset forgets key (keeping any active inflight count intact).
func (l *limiter) reset(key string) {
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
func (l *limiter) ensureCapacity(now time.Time) {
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
func (l *limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.sweepAll(now)
}

func (l *limiter) sweepAll(now time.Time) {
	l.lastSweep = now
	for k, e := range l.entries {
		if e.inflight == 0 && !now.Before(e.lockedUntil) && now.Sub(e.windowStart) > l.window {
			delete(l.entries, k)
		}
	}
}
