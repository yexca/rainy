package auth

import (
	"sync"
	"time"
)

const maxLimiterEntries = 10000

type RetryError struct {
	Err   error
	After time.Duration
}

func (e *RetryError) Error() string { return e.Err.Error() }
func (e *RetryError) Unwrap() error { return e.Err }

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

func NewLimiter(max int, window, lockout time.Duration, now func() time.Time) *Limiter {
	return &Limiter{max: max, window: window, lockout: lockout, now: now, entries: map[string]*limitEntry{}}
}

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

func (l *Limiter) RetryAfter(keys ...string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	wait := time.Second
	for _, key := range keys {
		if e := l.entries[key]; e != nil {
			wait = max(wait, e.lockedUntil.Sub(now))
		}
	}
	return wait
}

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

// Caller holds mu.
func (l *Limiter) ensureCapacity(now time.Time) {
	if len(l.entries) < maxLimiterEntries {
		return
	}
	l.sweepAll(now)
	if len(l.entries) < maxLimiterEntries {
		return
	}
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

// Caller holds mu.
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
