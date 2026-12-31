package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"rainy/internal/auth"
	"rainy/internal/model"
)

// sessionCookie returns the rainy_session cookie set by rec (nil if none).
func nativeSessionCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	return nil
}

func nativeWithCookie(req *http.Request, c *http.Cookie) *http.Request {
	req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	return req
}

func TestNativeAuthSetupAndStatus(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	serve := func(req *http.Request) *httptest.ResponseRecorder { return nativeServe(t, h, req) }

	st := nativeJSON[authStatusResponse](t, serve(nativeRequest(t, "GET", "/auth/status", "", nil)), 200)
	if st.Initialized || st.User != nil || st.Version == "" || st.ServerID == "" || st.ServerID != a.ServerID {
		t.Fatalf("status before setup: %+v", st)
	}
	// Protected routes need a user.
	nativeErrorCode(t, serve(nativeRequest(t, "GET", "/me", "", nil)), 401)

	// Validation.
	nativeErrorCode(t, serve(nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "root"})), 400)
	nativeErrorCode(t, serve(nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "root", "password": "123"})), 400)
	nativeErrorCode(t, serve(nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "bad name!", "password": "1234"})), 400)
	nativeErrorCode(t, serve(nativeRequest(t, "POST", "/auth/setup", "", "{nope")), 400)

	rec := serve(nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": " root ", "password": "example-root", "setupCode": a.Auth.SetupCode()}))
	u := nativeJSON[model.User](t, rec, 201)
	if u.Username != "root" || !u.IsAdmin || !u.CanManage || !u.CanDownload || u.LastLoginAt == 0 {
		t.Fatalf("setup user %+v", u)
	}
	c := nativeSessionCookie(rec)
	if c == nil || c.Value == "" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("session cookie %+v", c)
	}
	if n, _ := a.Store.CountUsers(t.Context()); n != 1 {
		t.Fatal("exactly one user expected")
	}

	// The cookie authenticates.
	st = nativeJSON[authStatusResponse](t, serve(nativeWithCookie(nativeRequest(t, "GET", "/auth/status", "", nil), c)), 200)
	if !st.Initialized || st.User == nil || st.User.ID != u.ID {
		t.Fatalf("status after setup: %+v", st)
	}
	me := nativeJSON[model.User](t, serve(nativeWithCookie(nativeRequest(t, "GET", "/me", "", nil), c)), 200)
	if me.ID != u.ID {
		t.Fatal("me")
	}

	// Setup is closed once a user exists.
	code := nativeErrorCode(t, serve(nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "evil", "password": "whatever"})), 403)
	if code != CodeForbidden {
		t.Fatalf("code %s", code)
	}
	// Anonymous status still works.
	st = nativeJSON[authStatusResponse](t, serve(nativeRequest(t, "GET", "/auth/status", "", nil)), 200)
	if !st.Initialized || st.User != nil {
		t.Fatalf("anonymous status: %+v", st)
	}
}

// First-run setup needs the code from the server log or data folder. A missing or wrong
// code creates nobody, wrong codes lock that client out, the right code works however it is
// typed, and it stops working, its file gone, once the administrator exists.
func TestNativeAuthSetupCode(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	code := a.Auth.SetupCode()
	if !regexp.MustCompile(`^[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}$`).MatchString(code) {
		t.Fatalf("setup code %q", code)
	}
	setup := func(ip, setupCode string) *httptest.ResponseRecorder {
		body := map[string]string{"username": "root", "password": "example-root"}
		if setupCode != "" {
			body["setupCode"] = setupCode
		}
		req := nativeRequest(t, "POST", "/auth/setup", "", body)
		req.RemoteAddr = ip + ":40000"
		return nativeServe(t, h, req)
	}
	noUsers := func() {
		t.Helper()
		if n, err := a.Store.CountUsers(t.Context()); err != nil || n != 0 {
			t.Fatalf("users = %d, %v", n, err)
		}
	}
	// One character changed: as close to the real code as a guess gets.
	wrong := code[:len(code)-1] + "2"
	if strings.HasSuffix(code, "2") {
		wrong = code[:len(code)-1] + "3"
	}

	if rec := nativeServe(t, h, nativeRequest(t, "GET", "/auth/status", "", nil)); strings.Contains(rec.Body.String(), code) {
		t.Fatal("auth status shows the setup code")
	}
	const client = "192.0.2.10"
	if c := nativeErrorCode(t, setup(client, ""), 401); c != CodeSetupCodeInvalid {
		t.Fatalf("missing code: %s", c)
	}
	for i := range 4 {
		if c := nativeErrorCode(t, setup(client, wrong), 401); c != CodeSetupCodeInvalid {
			t.Fatalf("wrong code %d: %s", i, c)
		}
	}
	noUsers()
	// Five wrong attempts lock the client out, even with the right code.
	if c := nativeErrorCode(t, setup(client, code), 429); c != CodeRateLimited {
		t.Fatalf("right code while locked: %s", c)
	}
	noUsers()

	// Another client, the code typed in lower case with spaces instead of dashes.
	typed := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	u := nativeJSON[model.User](t, setup("192.0.2.11", typed), 201)
	if u.Username != "root" || !u.IsAdmin {
		t.Fatalf("setup user %+v", u)
	}
	if a.Auth.SetupCode() != "" {
		t.Fatal("the setup code outlives setup")
	}
	if _, err := os.Stat(a.Cfg.SetupCodePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the setup code file outlives setup: %v", err)
	}
	if c := nativeErrorCode(t, setup("192.0.2.12", code), 403); c != CodeForbidden {
		t.Fatalf("reused code: %s", c)
	}
	// Even with no user left, the used code does not open setup again.
	if err := a.Store.DeleteUser(t.Context(), u.ID); err != nil {
		t.Fatal(err)
	}
	if c := nativeErrorCode(t, setup("192.0.2.12", code), 401); c != CodeSetupCodeInvalid {
		t.Fatalf("code after setup: %s", c)
	}
	noUsers()
}

func TestNativeAuthLoginLogout(t *testing.T) {
	e := newNativeEnv(t)
	login := func(user, pass string) *httptest.ResponseRecorder {
		return e.do("POST", "/auth/login", "", map[string]string{"username": user, "password": pass})
	}
	nativeErrorCode(t, login("alice", ""), 400)
	if code := nativeErrorCode(t, login("alice", "wrong"), 401); code != CodeUnauthorized {
		t.Fatal(code)
	}
	nativeErrorCode(t, login("nobody", "wrong"), 401)

	rec := login("alice", "secret-alice")
	u := nativeJSON[model.User](t, rec, 200)
	c := nativeSessionCookie(rec)
	if u.ID != e.alice.ID || c == nil || u.LastLoginAt == 0 {
		t.Fatalf("login: %+v %+v", u, c)
	}
	nativeExpect(t, nativeServe(t, e.h, nativeWithCookie(nativeRequest(t, "GET", "/me", "", nil), c)), 200)

	// Logout deletes the session and clears the cookie.
	rec = nativeServe(t, e.h, nativeWithCookie(nativeRequest(t, "POST", "/auth/logout", "", nil), c))
	nativeExpect(t, rec, 204)
	if cleared := nativeSessionCookie(rec); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", cleared)
	}
	nativeErrorCode(t, nativeServe(t, e.h, nativeWithCookie(nativeRequest(t, "GET", "/me", "", nil), c)), 401)
	// Logging out without a session is harmless.
	nativeExpect(t, e.do("POST", "/auth/logout", "", nil), 204)
}

func TestNativeAuthRateLimit(t *testing.T) {
	e := newNativeEnv(t)
	for i := range 10 {
		rec := e.do("POST", "/auth/login", "", map[string]string{"username": "bob", "password": "nope"})
		if rec.Code != 401 {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.do("POST", "/auth/login", "", map[string]string{"username": "bob", "password": "secret-bob"})
	if code := nativeErrorCode(t, rec, 429); code != CodeRateLimited {
		t.Fatal(code)
	}
}

func TestNativeMeProfileAndPassword(t *testing.T) {
	e := newNativeEnv(t)
	u := nativeJSON[model.User](t, e.do("PUT", "/me", e.aliceTok, map[string]string{"displayName": "  Alice A. ", "email": "alice@example.com"}), 200)
	if u.DisplayName != "Alice A." || u.Email != "alice@example.com" || u.CanManage {
		t.Fatalf("profile %+v", u)
	}
	// Omitted fields are kept; flags cannot be changed through /me.
	u = nativeJSON[model.User](t, e.do("PUT", "/me", e.aliceTok, `{"isAdmin":true,"canManage":true}`), 200)
	if u.DisplayName != "Alice A." || u.IsAdmin || u.CanManage {
		t.Fatalf("profile after no-op %+v", u)
	}
	nativeErrorCode(t, e.do("PUT", "/me", e.aliceTok, map[string]string{"email": "not an email"}), 400)
	nativeErrorCode(t, e.do("PUT", "/me", e.aliceTok, map[string]string{"email": "Alice <a@b.c>"}), 400)
	u = nativeJSON[model.User](t, e.do("PUT", "/me", e.aliceTok, map[string]string{"email": ""}), 200)
	if u.Email != "" {
		t.Fatal("email not cleared")
	}

	// Password change.
	pw := func(cur, next string) *httptest.ResponseRecorder {
		return e.do("PUT", "/me/password", e.aliceTok, map[string]string{"currentPassword": cur, "newPassword": next})
	}
	nativeErrorCode(t, pw("wrong", "new-password"), 403)
	nativeErrorCode(t, pw("secret-alice", "abc"), 400)
	nativeExpect(t, pw("secret-alice", "new-password"), 204)
	// The current session survives; the new password works.
	nativeExpect(t, e.do("GET", "/me", e.aliceTok, nil), 200)
	nativeExpect(t, e.do("POST", "/auth/login", "", map[string]string{"username": "alice", "password": "new-password"}), 200)
	nativeErrorCode(t, e.do("POST", "/auth/login", "", map[string]string{"username": "alice", "password": "secret-alice"}), 401)
}

func TestNativeMeAPIKey(t *testing.T) {
	e := newNativeEnv(t)
	nativeErrorCode(t, e.do("POST", "/me/apikey", "", nil), 401)
	key := nativeJSON[map[string]string](t, e.do("POST", "/me/apikey", e.bobTok, nil), 200)["apiKey"]
	if len(key) < 20 {
		t.Fatalf("key %q", key)
	}
	me := nativeJSON[model.User](t, e.do("GET", "/me", key, nil), 200)
	if me.ID != e.bob.ID || !me.HasAPIKey {
		t.Fatalf("api key user %+v", me)
	}
	nativeExpect(t, e.do("DELETE", "/me/apikey", e.bobTok, nil), 204)
	nativeErrorCode(t, e.do("GET", "/me", key, nil), 401)
	if me = nativeJSON[model.User](t, e.do("GET", "/me", e.bobTok, nil), 200); me.HasAPIKey {
		t.Fatal("key still reported")
	}
}

func TestNativeMePasswordRateLimit(t *testing.T) {
	e := newNativeEnv(t)
	pw := func(tok, cur string) *httptest.ResponseRecorder {
		return e.do("PUT", "/me/password", tok, map[string]string{"currentPassword": cur, "newPassword": "new-password"})
	}
	for i := 0; i < 5; i++ {
		nativeErrorCode(t, pw(e.bobTok, "wrong"), 403)
	}
	// Locked now, even with the right password; other users are unaffected.
	if code := nativeErrorCode(t, pw(e.bobTok, "secret-bob"), 429); code != CodeRateLimited {
		t.Fatal(code)
	}
	nativeExpect(t, pw(e.aliceTok, "secret-alice"), 204)
}

// Every endpoint that checks the signed-in user's password gives its attempt back, so
// successes are never limited and a lock ends on time.
func TestNativePasswordLimitEnds(t *testing.T) {
	e := newNativeEnv(t)
	now := time.Unix(1_800_000_000, 0)
	shared := passwordChangeLimiter
	passwordChangeLimiter = newPasswordChangeLimiter(func() time.Time { return now })
	t.Cleanup(func() { passwordChangeLimiter = shared })

	numbered := func(i int) string { return "example-password-" + strconv.Itoa(i) }
	u := &model.User{Username: "carol"}
	if err := e.app.Auth.CreateUser(t.Context(), u, numbered(0)); err != nil {
		t.Fatal(err)
	}
	tok, err := e.app.Auth.CreateSession(t.Context(), u.ID, "test", "192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	change := func(cur, next string) *httptest.ResponseRecorder {
		return e.do("PUT", "/me/password", tok, map[string]string{"currentPassword": cur, "newPassword": next})
	}
	const changes = 6
	for i := range changes {
		nativeExpect(t, change(numbered(i), numbered(i+1)), 204)
	}

	limited := func(name string, wrong func() *httptest.ResponseRecorder) {
		t.Helper()
		for i := range 5 {
			if rec := wrong(); rec.Code != 403 {
				t.Fatalf("%s: wrong password %d: %d %s", name, i+1, rec.Code, rec.Body)
			}
		}
		if code := nativeErrorCode(t, wrong(), 429); code != CodeRateLimited {
			t.Fatalf("%s: %s", name, code)
		}
		now = now.Add(15 * time.Minute)
		if rec := wrong(); rec.Code != 403 {
			t.Fatalf("%s: after the lock: %d %s", name, rec.Code, rec.Body)
		}
		// Start the next endpoint without this failure.
		now = now.Add(16 * time.Minute)
	}
	limited("password change", func() *httptest.ResponseRecorder {
		return change("example-wrong", numbered(0))
	})
	enr := nativeJSON[totpSetupResponse](t, e.do("POST", "/me/totp/setup", tok, nil), 200)
	enable := func(pw string) *httptest.ResponseRecorder {
		return e.do("PUT", "/me/totp", tok, map[string]string{"password": pw, "code": testTOTP(t, enr.Secret, 0)})
	}
	limited("turning two-factor sign-in on", func() *httptest.ResponseRecorder { return enable("example-wrong") })
	nativeExpect(t, enable(numbered(changes)), 200)
	limited("turning two-factor sign-in off", func() *httptest.ResponseRecorder {
		return e.do("DELETE", "/me/totp", tok, map[string]string{"password": "example-wrong", "code": "000000"})
	})
}
