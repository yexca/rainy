package auth

import (
	"sync"
	"time"
)

const (
	codeMaxFailures = 5
	codeLockoutBase = 15 * time.Minute
	codeLockoutMax  = 24 * time.Hour
	codeForget      = 24 * time.Hour
)

var ErrTOTPLocked error = rateLimitError{"too many wrong two-factor codes, try again later"}

type rateLimitError struct{ msg string }

func (e rateLimitError) Error() string        { return e.msg }
func (e rateLimitError) Is(target error) bool { return target == ErrRateLimited }

type codeGuard struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]*codeEntry
}

type codeEntry struct {
	failures    int
	inflight    int
	locks       int
	lastFailure time.Time
	lockedUntil time.Time
}

func newCodeGuard(now func() time.Time) *codeGuard {
	return &codeGuard{now: now, entries: map[string]*codeEntry{}}
}

func (g *codeGuard) acquire(userID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	e := g.entries[userID]
	if e != nil && g.stale(e, now) {
		delete(g.entries, userID)
		e = nil
	}
	if e == nil {
		g.ensureCapacity(now)
		e = &codeEntry{}
		g.entries[userID] = e
	}
	if now.Before(e.lockedUntil) || e.failures+e.inflight >= codeMaxFailures {
		return false
	}
	e.inflight++
	return true
}

func (g *codeGuard) retryAfter(userID string) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	wait := time.Second
	if e := g.entries[userID]; e != nil {
		wait = max(wait, e.lockedUntil.Sub(g.now()))
	}
	return wait
}

func (g *codeGuard) finish(userID string, wrong, correct bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.entries[userID]
	if e == nil {
		return
	}
	if e.inflight > 0 {
		e.inflight--
	}
	now := g.now()
	switch {
	case correct:
		e.failures, e.locks, e.lockedUntil = 0, 0, time.Time{}
	case wrong:
		e.failures++
		e.lastFailure = now
		if e.failures >= codeMaxFailures {
			e.lockedUntil = now.Add(codeLockout(e.locks))
			e.locks++
			e.failures = 0
		}
	}
	if e.inflight == 0 && e.failures == 0 && e.locks == 0 {
		delete(g.entries, userID)
	}
}

func (g *codeGuard) reset(userID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.entries[userID]; e != nil {
		if e.inflight > 0 {
			e.failures, e.locks, e.lockedUntil = 0, 0, time.Time{}
		} else {
			delete(g.entries, userID)
		}
	}
}

func codeLockout(locks int) time.Duration {
	d := codeLockoutBase
	for range locks {
		if d >= codeLockoutMax/2 {
			return codeLockoutMax
		}
		d *= 2
	}
	return d
}

func (g *codeGuard) stale(e *codeEntry, now time.Time) bool {
	last := e.lastFailure
	if e.lockedUntil.After(last) {
		last = e.lockedUntil
	}
	return e.inflight == 0 && !now.Before(e.lockedUntil) && now.Sub(last) >= codeForget
}

// Caller holds mu.
func (g *codeGuard) ensureCapacity(now time.Time) {
	if len(g.entries) < maxLimiterEntries {
		return
	}
	for k, e := range g.entries {
		if g.stale(e, now) {
			delete(g.entries, k)
		}
	}
	for k, e := range g.entries {
		if len(g.entries) < maxLimiterEntries {
			return
		}
		if e.inflight == 0 && !now.Before(e.lockedUntil) {
			delete(g.entries, k)
		}
	}
}
