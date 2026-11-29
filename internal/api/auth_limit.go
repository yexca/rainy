package api

import (
	"sync"
	"time"
)

const maxFailureLimiterEntries = 10000

// failureLimiter locks a key after too many failures within a window (in memory). It
// guards PUT /api/me/password; login has its own limiter in the auth package.
type failureLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	lockout time.Duration
	now     func() time.Time
	entries map[string]*failureEntry
}

type failureEntry struct {
	fails       int
	inflight    int
	windowStart time.Time
	lockedUntil time.Time
}

// passwordChangeLimiter: 5 wrong current passwords within 15 minutes lock password changes
// of that user for 15 minutes.
var passwordChangeLimiter = newFailureLimiter(5, 15*time.Minute, 15*time.Minute)

func newFailureLimiter(max int, window, lockout time.Duration) *failureLimiter {
	return &failureLimiter{max: max, window: window, lockout: lockout, now: time.Now, entries: map[string]*failureEntry{}}
}

// acquire checks whether key is locked or already has max fails+inflight, reserving an
// inflight slot when allowed. Call finish(failed) after checking the credential.
func (l *failureLimiter) acquire(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	e := l.entries[key]
	if e != nil {
		if now.Before(e.lockedUntil) {
			return false
		}
		if now.Sub(e.windowStart) > l.window {
			e.fails, e.windowStart = 0, now
		}
		if e.fails+e.inflight >= l.max {
			return false
		}
	} else {
		l.ensureCapacity(now)
		e = &failureEntry{windowStart: now}
		l.entries[key] = e
	}
	e.inflight++
	return true
}

func (l *failureLimiter) finish(key string, failed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.entries[key]
	if e == nil {
		return
	}
	if e.inflight > 0 {
		e.inflight--
	}
	if failed {
		if !now.Before(e.lockedUntil) {
			if now.Sub(e.windowStart) > l.window {
				e.fails, e.windowStart = 0, now
			}
			e.fails++
			if e.fails >= l.max {
				e.lockedUntil = now.Add(l.lockout)
				e.fails, e.windowStart = 0, now
			}
		}
	} else if e.fails == 0 && e.inflight == 0 && !now.Before(e.lockedUntil) {
		delete(l.entries, key)
	}
}

// locked reports whether key is currently locked out.
func (l *failureLimiter) locked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[key]
	return ok && l.now().Before(e.lockedUntil)
}

// fail records a failure for key, locking it once max failures fall within the window.
func (l *failureLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	e, ok := l.entries[key]
	if !ok || now.Sub(e.windowStart) > l.window {
		if !ok {
			l.ensureCapacity(now)
		}
		e = &failureEntry{windowStart: now}
		l.entries[key] = e
	}
	e.fails++
	if e.fails >= l.max {
		e.lockedUntil = now.Add(l.lockout)
		e.fails, e.windowStart = 0, now
	}
}

// reset forgets key's failures (after a success).
func (l *failureLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.entries[key]; e != nil {
		if e.inflight > 0 {
			e.fails, e.lockedUntil = 0, time.Time{}
		} else {
			delete(l.entries, key)
		}
	}
}

func (l *failureLimiter) ensureCapacity(now time.Time) {
	if len(l.entries) < maxFailureLimiterEntries {
		return
	}
	l.sweep(now)
	for k, e := range l.entries {
		if len(l.entries) < maxFailureLimiterEntries {
			return
		}
		if e.inflight == 0 && !now.Before(e.lockedUntil) {
			delete(l.entries, k)
		}
	}
	for k, e := range l.entries {
		if len(l.entries) < maxFailureLimiterEntries {
			return
		}
		if e.inflight == 0 {
			delete(l.entries, k)
		}
	}
}

// sweep drops expired entries so the map stays small; called with mu held.
func (l *failureLimiter) sweep(now time.Time) {
	for k, e := range l.entries {
		if e.inflight == 0 && now.Sub(e.windowStart) > l.window && !now.Before(e.lockedUntil) {
			delete(l.entries, k)
		}
	}
}
