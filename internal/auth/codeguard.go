package auth

import (
	"sync"
	"time"
)

// Two-factor code budget. Wrong codes have a per-user budget of their own, apart from the
// login limiter: after codeMaxFailures wrong codes the user's code step locks for
// codeLockoutBase, and each further lock doubles, up to codeLockoutMax. A correct code,
// a password change and a two-factor reset clear it; so does a day without a wrong code
// after the last lock ends. Someone who knows the password then gets about five guesses a
// day once the locks reach their cap, instead of the login limiter's 2,880.
//
// The budget is keyed by user ID and only touched after the account password was checked,
// so it holds at most one entry per user with two-factor sign-in on, and nobody without
// the password can spend it or lock a user out with it. Users without two-factor sign-in
// never reach it. It is kept in memory: a restart clears it.
const (
	codeMaxFailures = 5
	codeLockoutBase = 15 * time.Minute
	codeLockoutMax  = 24 * time.Hour
	// codeForget drops an entry after this long without a wrong code once its lock ended,
	// which also brings the next lock back to codeLockoutBase.
	codeForget = 24 * time.Hour
)

// ErrTOTPLocked is returned for a two-factor code sent while the user's code step is
// locked after too many wrong codes. errors.Is(ErrTOTPLocked, ErrRateLimited) holds.
var ErrTOTPLocked error = rateLimitError{"too many wrong two-factor codes, try again later"}

// rateLimitError is a rate-limit error with its own message that matches ErrRateLimited.
type rateLimitError struct{ msg string }

func (e rateLimitError) Error() string        { return e.msg }
func (e rateLimitError) Is(target error) bool { return target == ErrRateLimited }

// codeGuard counts wrong two-factor codes per user. Concurrent in-flight checks count
// against the budget so a parallel burst cannot exceed it.
type codeGuard struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]*codeEntry
}

type codeEntry struct {
	failures    int
	inflight    int
	locks       int // locks so far; the next one lasts codeLockoutBase << locks
	lastFailure time.Time
	lockedUntil time.Time
}

func newCodeGuard(now func() time.Time) *codeGuard {
	return &codeGuard{now: now, entries: map[string]*codeEntry{}}
}

// acquire reports whether userID may try a code now. When it may, the caller must call
// finish once the code was checked.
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

// finish releases a slot taken by acquire. A wrong code counts a failure and locks the
// code step once the budget is spent; a correct one clears the user's entry. Neither (an
// error that says nothing about the code) only releases the slot.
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

// reset clears the budget of userID (a password change or a two-factor reset).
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

// codeLockout is the length of the lock after locks earlier ones.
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

// stale reports whether e is idle, unlocked and a day past its last wrong code and lock.
func (g *codeGuard) stale(e *codeEntry, now time.Time) bool {
	last := e.lastFailure
	if e.lockedUntil.After(last) {
		last = e.lockedUntil
	}
	return e.inflight == 0 && !now.Before(e.lockedUntil) && now.Sub(last) >= codeForget
}

// ensureCapacity keeps the map bounded (caller holds mu). Entries are per user and only
// made after a correct password, so the cap is a backstop: stale entries go first, then
// unlocked idle ones, and a locked entry is never dropped.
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
