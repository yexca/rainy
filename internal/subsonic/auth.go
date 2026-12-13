package subsonic

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"rainy/internal/auth"
	"rainy/internal/model"
	"rainy/internal/store"
)

// hasCredentials reports whether any authentication parameter is present.
func hasCredentials(p url.Values) bool {
	for _, k := range []string{"u", "p", "t", "s", "apiKey"} {
		if p.Get(k) != "" {
			return true
		}
	}
	return false
}

// authenticate resolves the user from u+p (plain or "enc:<hex>"), u+t+s (token =
// md5(password+salt)) or apiKey (OpenSubsonic apiKeyAuthentication).
func (a *API) authenticate(q *request) (*model.User, *apiError) {
	p := q.params
	username, password, token, salt, apiKey := p.Get("u"), p.Get("p"), p.Get("t"), p.Get("s"), p.Get("apiKey")
	ip := auth.ClientIP(q.r)

	if a.app.Cfg.Demo() {
		return a.demoAuthenticate(q, username, apiKey)
	}
	if apiKey != "" {
		if username != "" || password != "" || token != "" || salt != "" {
			return nil, newError(codeConflictingAuth, "Multiple conflicting authentication mechanisms provided")
		}
		ipKey := "ip:" + ip
		if !a.limiter.acquire(ipKey) {
			return nil, newError(codeInvalidAPIKey, "Too many failed attempts, try again later")
		}
		u, err := a.app.Auth.UserByAPIKey(q.ctx, apiKey)
		if err != nil {
			if !errors.Is(err, auth.ErrInvalidCredentials) {
				a.limiter.finish(false, ipKey)
				slog.Error("subsonic: api key lookup", "err", err)
				return nil, newError(codeGeneric, "Internal server error")
			}
			a.limiter.finish(true, ipKey)
			return nil, newError(codeInvalidAPIKey, "Invalid API key")
		}
		a.limiter.finish(false, ipKey)
		return u, nil
	}

	if username == "" {
		return nil, errMissing("u")
	}
	if password != "" && token != "" {
		return nil, newError(codeConflictingAuth, "Multiple conflicting authentication mechanisms provided")
	}
	if password == "" && token == "" {
		return nil, errMissing("p or t")
	}
	if token != "" && salt == "" {
		return nil, errMissing("s")
	}
	if password != "" {
		dec, ok := decodePassword(password)
		if !ok {
			return nil, newError(codeWrongCredentials, "Wrong username or password")
		}
		password = dec
	}

	ipKey := "ip:" + ip
	userKey := ""
	if len(username) <= 128 {
		userKey = "user:" + strings.ToLower(username)
	}
	if !a.limiter.acquire(userKey, ipKey) {
		return nil, newError(codeWrongCredentials, "Too many failed login attempts, try again later")
	}
	if userKey == "" {
		a.limiter.finish(true, ipKey)
		return nil, newError(codeWrongCredentials, "Wrong username or password")
	}
	u, err := a.app.Store.GetUserByUsername(q.ctx, username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		a.limiter.finish(false, userKey, ipKey)
		slog.Error("subsonic: user lookup", "err", err)
		return nil, newError(codeGeneric, "Internal server error")
	}
	// While two-factor sign-in is on, the account password is refused here and only the app
	// password is accepted (auth.SubsonicPassword).
	ok := false
	if u != nil {
		if password != "" {
			ok = a.app.Auth.CheckSubsonicPassword(u, password)
			q.viaPassword = ok
		} else if plain, err := a.app.Auth.SubsonicPassword(u); err == nil && plain != "" {
			ok = checkToken(plain, salt, token)
		}
	}
	if !ok {
		a.limiter.finish(true, userKey, ipKey)
		return nil, newError(codeWrongCredentials, "Wrong username or password")
	}
	a.limiter.finish(false, userKey, ipKey)
	q.viaAppPassword = u.TOTPSecretEnc != ""
	return u, nil
}

// requireAccountAuth guards account changes (createUser, updateUser, deleteUser,
// changePassword). They need password authentication (u+p): a token (t+s) or API key is a
// value clients put in stream URLs, which reach casting devices and proxy logs, and replaying
// one must not be enough to change a password or grant a role. A user with two-factor
// sign-in on makes these changes in the web app, where it is checked.
func requireAccountAuth(q *request) error {
	if q.viaAppPassword {
		return newError(codeNotAuthorized, "Account changes need the web app while two-factor sign-in is on")
	}
	if !q.viaPassword {
		return newError(codeAuthNotSupported, "Account changes require username and password authentication (u and p)")
	}
	return nil
}

// demoAuthenticate signs a demo-mode request in as the demo account: the username must be
// auth.DemoUsername and any password or token is accepted, so a Subsonic client can be
// pointed at the demo. Every other account and API keys are refused.
func (a *API) demoAuthenticate(q *request, username, apiKey string) (*model.User, *apiError) {
	if apiKey != "" {
		return nil, newError(codeInvalidAPIKey, "This demo has no API keys; sign in as %s", auth.DemoUsername)
	}
	if !strings.EqualFold(username, auth.DemoUsername) {
		return nil, newError(codeWrongCredentials, "This demo only signs in as %s", auth.DemoUsername)
	}
	u, err := a.app.Auth.DemoUser(q.ctx, a.app.DemoUserID)
	if err != nil {
		slog.Error("subsonic: loading the demo user", "err", err)
		return nil, newError(codeGeneric, "Internal server error")
	}
	return u, nil
}

// decodePassword decodes a Subsonic "p" value: plain text or "enc:" + hex.
func decodePassword(p string) (string, bool) {
	if hexed, ok := strings.CutPrefix(p, "enc:"); ok {
		b, err := hex.DecodeString(hexed)
		if err != nil {
			return "", false
		}
		return string(b), true
	}
	return p, true
}

// checkToken verifies token == md5(password + salt) in constant time.
func checkToken(password, salt, token string) bool {
	sum := md5.Sum([]byte(password + salt))
	want := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(token))) == 1
}

// ---- failure rate limiting

// Failed authentications: 20 failures within 10 minutes per IP or per username lock that
// key for 5 minutes (Subsonic clients retry stored credentials, so the threshold is higher
// than the web login's).
const (
	limitMaxFailures = 20
	limitWindow      = 10 * time.Minute
	limitLockout     = 5 * time.Minute
	limitMaxEntries  = 10000
)

type limitEntry struct {
	failures    int
	inflight    int
	windowStart time.Time
	lockedUntil time.Time
}

type limiter struct {
	mu        sync.Mutex
	now       func() time.Time
	entries   map[string]*limitEntry
	lastSweep time.Time
}

func newLimiter() *limiter {
	return &limiter{now: time.Now, entries: map[string]*limitEntry{}}
}

func (l *limiter) acquire(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) > limitWindow {
		l.sweepAll(now)
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if e := l.entries[key]; e != nil {
			if now.Before(e.lockedUntil) {
				return false
			}
			if now.Sub(e.windowStart) > limitWindow {
				e.failures, e.windowStart = 0, now
			}
			if e.failures+e.inflight >= limitMaxFailures {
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
				if now.Sub(e.windowStart) > limitWindow {
					e.failures, e.windowStart = 0, now
				}
				e.failures++
				if e.failures >= limitMaxFailures {
					e.lockedUntil = now.Add(limitLockout)
					e.failures, e.windowStart = 0, now
				}
			}
		} else if e.failures == 0 && e.inflight == 0 && !now.Before(e.lockedUntil) {
			delete(l.entries, key)
		}
	}
}

func (l *limiter) ensureCapacity(now time.Time) {
	if len(l.entries) < limitMaxEntries {
		return
	}
	l.sweepAll(now)
	for k, e := range l.entries {
		if len(l.entries) < limitMaxEntries {
			return
		}
		if e.inflight == 0 && !now.Before(e.lockedUntil) {
			delete(l.entries, k)
		}
	}
	for k, e := range l.entries {
		if len(l.entries) < limitMaxEntries {
			return
		}
		if e.inflight == 0 {
			delete(l.entries, k)
		}
	}
}

func (l *limiter) sweepAll(now time.Time) {
	l.lastSweep = now
	for k, e := range l.entries {
		if e.inflight == 0 && !now.Before(e.lockedUntil) && now.Sub(e.windowStart) > limitWindow {
			delete(l.entries, k)
		}
	}
}
