package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"rainy/internal/auth"
	"rainy/internal/model"
)

func tokenRequest(t *testing.T, fields map[string]any) *http.Request {
	t.Helper()
	body := map[string]any{"username": "alice", "password": fixturePassword("alice"), "device": "Example phone"}
	for k, v := range fields {
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
	}
	return nativeRequest(t, "POST", "/v1/auth/token", "", body)
}

func signInForToken(t *testing.T, h http.Handler, fields map[string]any) string {
	t.Helper()
	return nativeJSON[tokenResponse](t, nativeServe(t, h, tokenRequest(t, fields)), 201).Token
}

func fixturePassword(username string) string { return "secret-" + username }

func (e *nativeEnv) webSignIn(username string) *http.Cookie {
	e.t.Helper()
	rec := e.do("POST", "/auth/login", "", map[string]string{"username": username, "password": fixturePassword(username)})
	nativeExpect(e.t, rec, 200)
	return nativeSessionCookie(rec)
}

func (e *nativeEnv) withCookie(method, target string, body any, c *http.Cookie, authorization string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := nativeWithCookie(nativeRequest(e.t, method, target, "", body), c)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	return nativeServe(e.t, e.h, req)
}

func TestTokenSignIn(t *testing.T) {
	e := newNativeEnv(t)
	before := time.Now()
	rec := nativeServe(t, e.h, tokenRequest(t, map[string]any{"device": "  Example phone "}))
	got := nativeJSON[tokenResponse](t, rec, 201)
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &keys); err != nil || len(keys) != 3 {
		t.Fatalf("keys of %s: %v", rec.Body, err)
	}
	if got.Token == "" || got.User == nil || got.User.ID != e.alice.ID || got.User.LastLoginAt == 0 {
		t.Fatalf("signed in: %+v", got)
	}
	if end := before.Add(e.app.Auth.SessionTTL()).UnixMilli(); got.ExpiresAt < end || got.ExpiresAt > end+60_000 {
		t.Fatalf("expiresAt = %d, want about %d", got.ExpiresAt, end)
	}
	if rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v", rec.Header())
	}
	if me := nativeJSON[model.User](t, e.do("GET", "/me", got.Token, nil), 200); me.ID != e.alice.ID {
		t.Fatalf("the token belongs to %+v", me)
	}
	if list := nativeJSON[[]model.SessionInfo](t, e.do("GET", "/v1/me/sessions", got.Token, nil), 200); list[0].Name != "Example phone" || !list[0].Current {
		t.Fatalf("sessions = %+v", list)
	}

	// Not even the cookie of another session is refreshed.
	c := e.webSignIn("alice")
	if _, err := e.app.Store.DB().W.Exec(`UPDATE sessions SET last_seen_at = last_seen_at - 120000`); err != nil {
		t.Fatal(err)
	}
	rec = nativeServe(t, e.h, nativeWithCookie(tokenRequest(t, nil), c))
	if nativeExpect(t, rec, 201); rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie %q", rec.Header().Get("Set-Cookie"))
	}

	// Other websites cannot sign their visitors in.
	req := tokenRequest(t, nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	nativeErrorCode(t, nativeServe(t, e.h, req), 403)
}

// The web sign-in and first-run setup hand the session out as an HttpOnly cookie only, so that no
// script of the page can read it.
func TestWebSignInKeepsTheTokenOutOfTheResponse(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	setup := nativeServe(t, h, nativeRequest(t, "POST", "/auth/setup", "",
		map[string]string{"username": "root", "password": "example-root", "setupCode": a.Auth.SetupCode()}))
	nativeExpect(t, setup, 201)
	login := nativeServe(t, h, nativeRequest(t, "POST", "/auth/login", "",
		map[string]string{"username": "root", "password": "example-root", "device": "Example phone"}))
	nativeExpect(t, login, 200)
	for name, rec := range map[string]*httptest.ResponseRecorder{"setup": setup, "login": login} {
		c := nativeSessionCookie(rec)
		if c == nil || c.Value == "" || !c.HttpOnly {
			t.Fatalf("%s: cookie %+v", name, c)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if _, ok := body["token"]; ok || strings.Contains(rec.Body.String(), c.Value) || strings.Contains(rec.Body.String(), auth.HashToken(c.Value)) {
			t.Errorf("%s: the response carries the token: %s", name, rec.Body)
		}
	}
}

// A bad device name is refused before the password is looked at, so it costs no attempt.
func TestTokenSignInChecksTheDeviceFirst(t *testing.T) {
	e := newNativeEnv(t)
	for _, device := range []any{nil, "", "  ", strings.Repeat("x", 101), "a\nb", "a\u0000b"} {
		for range 3 {
			if code := nativeErrorCode(t, nativeServe(t, e.h, tokenRequest(t, map[string]any{"password": "example-wrong", "device": device})), 400); code != CodeBadRequest {
				t.Fatalf("device %q: %s", device, code)
			}
		}
	}
	nativeErrorCode(t, nativeServe(t, e.h, tokenRequest(t, map[string]any{"password": ""})), 400)
	nativeErrorCode(t, nativeServe(t, e.h, tokenRequest(t, map[string]any{"username": " "})), 400)
	nativeErrorCode(t, nativeServe(t, e.h, tokenRequest(t, map[string]any{"device": 7})), 400)
	nativeExpect(t, nativeServe(t, e.h, tokenRequest(t, map[string]any{"device": strings.Repeat("机", 100)})), 201)
}

// Both ways to sign in answer alike and draw on one limit.
func TestTokenSignInAnswersLikeTheWebSignIn(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	setup := nativeServe(t, h, nativeRequest(t, "POST", "/auth/setup", "",
		map[string]string{"username": "root", "password": "example-root", "setupCode": a.Auth.SetupCode()}))
	nativeExpect(t, setup, 201)
	own := nativeSessionCookie(setup)
	enr := nativeJSON[totpSetupResponse](t, nativeServe(t, h, nativeWithCookie(nativeRequest(t, "POST", "/me/totp/setup", "", nil), own)), 200)
	nativeExpect(t, nativeServe(t, h, nativeWithCookie(nativeRequest(t, "PUT", "/me/totp", "",
		map[string]string{"password": "example-root", "code": testTOTP(t, enr.Secret, 0)}), own)), 200)

	// Each request comes from another address, so only the limit of the username counts.
	clients := 0
	send := func(req *http.Request) *httptest.ResponseRecorder {
		clients++
		req.RemoteAddr = fmt.Sprintf("192.0.2.%d:4000", clients)
		return nativeServe(t, h, req)
	}
	both := func(fields map[string]any, status int) string {
		t.Helper()
		web := send(nativeRequest(t, "POST", "/auth/login", "", fields))
		token := send(tokenRequest(t, fields))
		nativeExpect(t, web, status)
		nativeExpect(t, token, status)
		if web.Body.String() != token.Body.String() || web.Header().Get("Retry-After") != token.Header().Get("Retry-After") {
			t.Fatalf("login answers %s (%v), token %s (%v)", web.Body, web.Header(), token.Body, token.Header())
		}
		return nativeErrorCode(t, token, status)
	}
	if code := both(map[string]any{"username": "root", "password": "example-wrong"}, 401); code != CodeUnauthorized {
		t.Fatal(code)
	}
	if code := both(map[string]any{"username": "nobody", "password": "example-wrong"}, 401); code != CodeUnauthorized {
		t.Fatal(code)
	}
	if code := both(map[string]any{"username": "root", "password": "example-root"}, 401); code != CodeTOTPRequired {
		t.Fatal(code)
	}
	if code := both(map[string]any{"username": "root", "password": "example-root", "code": "000000"}, 401); code != CodeTOTPInvalid {
		t.Fatal(code)
	}
	code := testTOTP(t, enr.Secret, 1)
	fields := map[string]any{"username": "root", "password": "example-root", "code": code}
	if got := nativeJSON[tokenResponse](t, send(tokenRequest(t, fields)), 201); !got.User.TwoFactor {
		t.Fatalf("signed in: %+v", got)
	}
	// A code spent for a token does not sign in on the web, nor the other way around.
	if got := both(fields, 401); got != CodeTOTPInvalid {
		t.Fatal(got)
	}

	// Five failures each way lock the username both ways.
	for range 5 {
		both(map[string]any{"username": "shared", "password": "example-wrong"}, 401)
	}
	if got := both(map[string]any{"username": "shared", "password": "example-wrong"}, 429); got != CodeRateLimited {
		t.Fatal(got)
	}
}

// A request with a bearer token stands or falls with it: the cookie next to it neither helps an
// invalid token nor changes whose request it is.
func TestBearerTokenBeatsTheCookie(t *testing.T) {
	e := newNativeEnv(t)
	c := e.webSignIn("alice")
	key := nativeJSON[map[string]string](t, e.do("POST", "/me/apikey", e.bobTok, nil), 200)["apiKey"]
	for name, tc := range map[string]struct{ authorization, user string }{
		"cookie alone":         {"", "alice"},
		"another session":      {"Bearer " + e.bobTok, "bob"},
		"lower case scheme":    {"bearer " + e.bobTok, "bob"},
		"an API key":           {"Bearer " + key, "bob"},
		"an invalid token":     {"Bearer nope", ""},
		"no token":             {"Bearer", ""},
		"the cookie, reversed": {"Bearer " + strings.ToUpper(c.Value), ""},
		"basic of a proxy":     {"Basic cHJveHk6c2VjcmV0", "alice"},
	} {
		status := nativeJSON[authStatusResponse](t, e.withCookie("GET", "/auth/status", nil, c, tc.authorization), 200)
		if tc.user == "" {
			if status.User != nil {
				t.Errorf("%s: status shows %s", name, status.User.Username)
			}
			for _, path := range []string{"/me", "/stream/" + e.id("tone"), "/cover/al-" + e.blueSkies, "/events", "/admin/users"} {
				nativeErrorCode(t, e.withCookie("GET", path, nil, c, tc.authorization), 401)
			}
			nativeErrorCode(t, e.withCookie("DELETE", "/v1/me/sessions", nil, c, tc.authorization), 401)
			continue
		}
		if status.User == nil || status.User.Username != tc.user {
			t.Errorf("%s: status shows %+v", name, status.User)
		}
		nativeExpect(t, e.withCookie("GET", "/stream/"+e.id("tone"), nil, c, tc.authorization), 200)
	}
}

// Only what a browser never adds on its own, a bearer token, does without the origin check.
func TestCrossOriginCheckWithAuthorizationHeaders(t *testing.T) {
	e := newNativeEnv(t)
	c := e.webSignIn("alice")
	post := func(authorization, site, origin string) *httptest.ResponseRecorder {
		req := nativeWithCookie(nativeRequest(t, "PUT", "/me", "", map[string]string{"displayName": "Changed"}), c)
		req.Host = "rainy.example:7650"
		req.Header.Set("Origin", origin)
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		return nativeServe(t, e.h, req)
	}
	for _, authorization := range []string{"", "Basic cHJveHk6c2VjcmV0", "Bearer", "Bearer  ", "Digest x"} {
		for _, site := range []string{"cross-site", "same-site", ""} {
			if code := nativeErrorCode(t, post(authorization, site, "https://evil.example"), 403); code != CodeForbidden {
				t.Errorf("%q from %q: %s", authorization, site, code)
			}
		}
	}
	nativeExpect(t, post("Basic cHJveHk6c2VjcmV0", "same-origin", "http://rainy.example:7650"), 200)
	// Past the origin check with an invalid token, the cookie does not sign the request in.
	nativeErrorCode(t, post("Bearer nope", "cross-site", "https://evil.example"), 401)
	if me, err := e.app.Store.GetUser(t.Context(), e.alice.ID); err != nil || me.DisplayName != "Changed" {
		t.Fatalf("alice = %+v, %v", me, err)
	}
}

func TestSignOutEndsTheSessionOfTheRequest(t *testing.T) {
	e := newNativeEnv(t)
	c := e.webSignIn("alice")
	token := signInForToken(t, e.h, nil)

	rec := e.withCookie("POST", "/auth/logout", nil, c, "Bearer "+token)
	if nativeExpect(t, rec, 204); rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie %q", rec.Header().Get("Set-Cookie"))
	}
	nativeErrorCode(t, e.do("GET", "/me", token, nil), 401)
	nativeExpect(t, e.withCookie("GET", "/me", nil, c, ""), 200)

	for _, authorization := range []string{"Bearer nope", "Bearer"} {
		rec = e.withCookie("POST", "/auth/logout", nil, c, authorization)
		if rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("%s: Set-Cookie %q", authorization, rec.Header().Get("Set-Cookie"))
		}
		nativeExpect(t, e.withCookie("GET", "/me", nil, c, ""), 200)
	}

	rec = e.withCookie("POST", "/auth/logout", nil, c, "Basic cHJveHk6c2VjcmV0")
	nativeExpect(t, rec, 204)
	if cleared := nativeSessionCookie(rec); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", cleared)
	}
	nativeErrorCode(t, e.withCookie("GET", "/me", nil, c, ""), 401)
}

// Changing the password and turning two-factor sign-in on keep the session of the request, which
// with a bearer token is not the one of the cookie.
func TestCredentialChangesKeepTheSessionOfTheRequest(t *testing.T) {
	e := newNativeEnv(t)
	bearer := "Bearer " + e.aliceTok
	only := func(what string) {
		t.Helper()
		nativeExpect(t, e.do("GET", "/me", e.aliceTok, nil), 200)
		if list := nativeJSON[[]model.SessionInfo](t, e.do("GET", "/v1/me/sessions", e.aliceTok, nil), 200); len(list) != 1 {
			t.Fatalf("%s left %+v", what, list)
		}
	}
	c := e.webSignIn("alice")
	nativeExpect(t, e.withCookie("PUT", "/me/password", map[string]string{"currentPassword": fixturePassword("alice"), "newPassword": fixturePassword("alice")}, c, bearer), 204)
	nativeErrorCode(t, e.withCookie("GET", "/me", nil, c, ""), 401)
	only("the password change")

	c = e.webSignIn("alice")
	enr := nativeJSON[totpSetupResponse](t, e.do("POST", "/me/totp/setup", e.aliceTok, nil), 200)
	nativeExpect(t, e.withCookie("PUT", "/me/totp", map[string]string{"password": fixturePassword("alice"), "code": testTOTP(t, enr.Secret, 0)}, c, bearer), 200)
	nativeErrorCode(t, e.withCookie("GET", "/me", nil, c, ""), 401)
	only("turning two-factor sign-in on")
}

func TestSessionList(t *testing.T) {
	e := newNativeEnv(t)
	nativeErrorCode(t, e.do("GET", "/v1/me/sessions", "", nil), 401)
	nativeErrorCode(t, e.do("DELETE", "/v1/me/sessions", "", nil), 401)
	nativeErrorCode(t, e.do("DELETE", "/v1/me/sessions/x", "", nil), 401)

	const agent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"
	req := nativeRequest(t, "POST", "/auth/login", "", map[string]string{"username": "alice", "password": fixturePassword("alice")})
	req.Header.Set("User-Agent", agent)
	req.RemoteAddr = "192.0.2.7:4000"
	c := nativeSessionCookie(nativeServe(t, e.h, req))
	phone := signInForToken(t, e.h, map[string]any{"device": "Example phone"})
	bobs := signInForToken(t, e.h, map[string]any{"username": "bob", "password": fixturePassword("bob"), "device": "Example tablet"})

	rec := e.withCookie("GET", "/v1/me/sessions", nil, c, "")
	list := nativeJSON[[]model.SessionInfo](t, rec, 200)
	for _, secret := range []string{agent, "Gecko", c.Value, auth.HashToken(c.Value), phone, auth.HashToken(phone), "Example tablet"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("the list contains %q: %s", secret, rec.Body)
		}
	}
	byName := map[string]model.SessionInfo{}
	for _, s := range list {
		byName[s.Name] = s
	}
	// The third is the session of the fixture, with a user agent that names nothing.
	web := byName["Firefox · Windows"]
	if len(list) != 3 || len(byName) != 3 || !web.Current || web.IP != "192.0.2.7" || byName["Example phone"].Current || byName[""].Current {
		t.Fatalf("sessions = %+v", list)
	}

	// Another user's session, a token and a hash are all unknown.
	for _, id := range []string{auth.SessionID(auth.HashToken(bobs)), "nope", phone, auth.HashToken(phone)} {
		if code := nativeErrorCode(t, e.withCookie("DELETE", "/v1/me/sessions/"+id, nil, c, ""), 404); code != CodeNotFound {
			t.Fatal(code)
		}
	}
	nativeExpect(t, e.do("GET", "/me", bobs, nil), 200)

	// Ending another session leaves this one and its cookie alone.
	rec = e.withCookie("DELETE", "/v1/me/sessions/"+byName["Example phone"].ID, nil, c, "")
	if nativeExpect(t, rec, 204); rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie %q", rec.Header().Get("Set-Cookie"))
	}
	nativeErrorCode(t, e.do("GET", "/me", phone, nil), 401)
	nativeErrorCode(t, e.withCookie("DELETE", "/v1/me/sessions/"+byName["Example phone"].ID, nil, c, ""), 404)

	// Ending the own session is signing out.
	rec = e.withCookie("DELETE", "/v1/me/sessions/"+web.ID, nil, c, "")
	nativeExpect(t, rec, 204)
	if cleared := nativeSessionCookie(rec); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", cleared)
	}
	nativeErrorCode(t, e.withCookie("GET", "/me", nil, c, ""), 401)
}

func TestEndSessionWithATokenKeepsTheCookie(t *testing.T) {
	e := newNativeEnv(t)
	c := e.webSignIn("alice")
	token := signInForToken(t, e.h, nil)
	for _, ended := range []string{token, c.Value} {
		rec := e.withCookie("DELETE", "/v1/me/sessions/"+auth.SessionID(auth.HashToken(ended)), nil, c, "Bearer "+e.aliceTok)
		if nativeExpect(t, rec, 204); rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("Set-Cookie %q", rec.Header().Get("Set-Cookie"))
		}
		nativeErrorCode(t, e.do("GET", "/me", ended, nil), 401)
	}
	own := auth.SessionID(auth.HashToken(e.aliceTok))
	rec := e.withCookie("DELETE", "/v1/me/sessions/"+own, nil, c, "Bearer "+e.aliceTok)
	if nativeExpect(t, rec, 204); rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie %q", rec.Header().Get("Set-Cookie"))
	}
	nativeErrorCode(t, e.do("GET", "/me", e.aliceTok, nil), 401)
}

func TestEndOtherSessions(t *testing.T) {
	e := newNativeEnv(t)
	c := e.webSignIn("alice")
	token := signInForToken(t, e.h, nil)
	key := nativeJSON[map[string]string](t, e.do("POST", "/me/apikey", token, nil), 200)["apiKey"]

	nativeExpect(t, e.withCookie("DELETE", "/v1/me/sessions", nil, c, ""), 204)
	nativeExpect(t, e.withCookie("GET", "/me", nil, c, ""), 200)
	nativeErrorCode(t, e.do("GET", "/me", token, nil), 401)
	nativeErrorCode(t, e.do("GET", "/me", e.aliceTok, nil), 401)
	nativeExpect(t, e.do("GET", "/me", e.bobTok, nil), 200)

	// An API key has no session of its own, so none is current and all of them end.
	list := nativeJSON[[]model.SessionInfo](t, e.do("GET", "/v1/me/sessions", key, nil), 200)
	if len(list) != 1 || slices.ContainsFunc(list, func(s model.SessionInfo) bool { return s.Current }) {
		t.Fatalf("sessions seen with an API key = %+v", list)
	}
	nativeExpect(t, e.do("DELETE", "/v1/me/sessions", key, nil), 204)
	nativeErrorCode(t, e.withCookie("GET", "/me", nil, c, ""), 401)
	if rec := e.do("GET", "/v1/me/sessions", key, nil); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("no sessions = %s", rec.Body)
	}
}

func TestDemoShowsNoSessions(t *testing.T) {
	e := newDemoEnv(t)
	if _, err := e.app.Auth.CreateSession(t.Context(), e.app.DemoUserID, "test", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if rec := e.do("GET", "/v1/me/sessions", ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("demo sessions: %d %s", rec.Code, rec.Body)
	}
}

// An event stream ends with the session that opened it, whatever cookie came along.
func TestEventsEndWithTheirSession(t *testing.T) {
	e := newNativeEnv(t)
	old := sseKeepAlive
	sseKeepAlive = 50 * time.Millisecond
	t.Cleanup(func() { sseKeepAlive = old })
	srv := httptest.NewServer(e.h)
	defer srv.Close()

	c := e.webSignIn("alice")
	token := signInForToken(t, e.h, nil)
	req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(nativeWithCookie(req, c))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	pinged, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		seen := false
		for sc := bufio.NewScanner(resp.Body); sc.Scan(); {
			if !seen && sc.Text() == ": ping" {
				seen = true
				close(pinged)
			}
		}
	}()
	wait := func(what string, ch chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			t.Fatalf("no %s", what)
		}
	}
	wait("ping", pinged)
	nativeExpect(t, e.do("DELETE", "/v1/me/sessions/"+auth.SessionID(auth.HashToken(token)), e.aliceTok, nil), 204)
	wait("end of the stream", ended)
}

// wantRetryAfter checks for a 429 whose Retry-After lies in [from, to] seconds.
func wantRetryAfter(t *testing.T, rec *httptest.ResponseRecorder, from, to int) {
	t.Helper()
	if code := nativeErrorCode(t, rec, 429); code != CodeRateLimited {
		t.Fatal(code)
	}
	if s, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || s < from || s > to {
		t.Fatalf("Retry-After %q, want %d to %d", rec.Header().Get("Retry-After"), from, to)
	}
}

func TestSignInRetryAfter(t *testing.T) {
	e := newNativeEnv(t)
	login := func(path, username, ip string) *httptest.ResponseRecorder {
		req := nativeRequest(t, "POST", path, "", map[string]string{"username": username, "password": "example-wrong", "device": "Example phone"})
		req.RemoteAddr = ip + ":4000"
		return nativeServe(t, e.h, req)
	}
	for i, username := range []string{"alice", "nobody"} {
		ip := fmt.Sprintf("192.0.2.%d", 10+i)
		for range 10 {
			rec := login("/auth/login", username, ip)
			if nativeExpect(t, rec, 401); rec.Header().Get("Retry-After") != "" {
				t.Fatalf("Retry-After %q on a 401", rec.Header().Get("Retry-After"))
			}
		}
		for _, path := range []string{"/auth/login", "/v1/auth/token"} {
			wantRetryAfter(t, login(path, username, "192.0.2.99"), 290, 300)
			wantRetryAfter(t, login(path, "somebody", ip), 290, 300)
		}
	}
}

func TestSetupRetryAfter(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	setup := func() *httptest.ResponseRecorder {
		return nativeServe(t, h, nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "root", "password": "example-root", "setupCode": "wrong"}))
	}
	for range 5 {
		nativeErrorCode(t, setup(), 401)
	}
	wantRetryAfter(t, setup(), 890, 900)
}

// The wait is what is left of the lock, rounded up, and never 0. Turning two-factor sign-in off
// waits for the longer of its two locks.
func TestAccountRetryAfter(t *testing.T) {
	e := newNativeEnv(t)
	now := time.Unix(1_800_000_000, 0)
	shared := passwordChangeLimiter
	passwordChangeLimiter = newPasswordChangeLimiter(func() time.Time { return now })
	t.Cleanup(func() { passwordChangeLimiter = shared })
	const wrong = "example-wrong"
	spend := func(what string, try func() *httptest.ResponseRecorder) {
		t.Helper()
		for range 5 {
			nativeErrorCode(t, try(), 403)
		}
		for _, s := range []struct {
			pass time.Duration
			want int
		}{{0, 900}, {time.Second / 2, 900}, {time.Second / 2, 899}, {898 * time.Second, 1}, {999 * time.Millisecond, 1}} {
			now = now.Add(s.pass)
			if rec := try(); rec.Header().Get("Retry-After") != strconv.Itoa(s.want) {
				t.Fatalf("%s: %d, Retry-After %q, want %d", what, rec.Code, rec.Header().Get("Retry-After"), s.want)
			}
		}
		now = now.Add(time.Hour)
	}
	spend("password change", func() *httptest.ResponseRecorder {
		return e.do("PUT", "/me/password", e.aliceTok, map[string]string{"currentPassword": wrong, "newPassword": "example-new"})
	})
	enr := nativeJSON[totpSetupResponse](t, e.do("POST", "/me/totp/setup", e.aliceTok, nil), 200)
	enable := func(pass string) *httptest.ResponseRecorder {
		return e.do("PUT", "/me/totp", e.aliceTok, map[string]string{"password": pass, "code": testTOTP(t, enr.Secret, 0)})
	}
	spend("turning two-factor sign-in on", func() *httptest.ResponseRecorder { return enable(wrong) })
	nativeExpect(t, enable("secret-alice"), 200)
	disable := func(pass string) *httptest.ResponseRecorder {
		return e.do("DELETE", "/me/totp", e.aliceTok, map[string]string{"password": pass, "code": "000000"})
	}
	spend("turning two-factor sign-in off", func() *httptest.ResponseRecorder { return disable(wrong) })

	// Five wrong codes spend both limits; the codes stay locked when the other lock has only a minute left.
	for range 5 {
		nativeErrorCode(t, disable("secret-alice"), 400)
	}
	now = now.Add(14 * time.Minute)
	wantRetryAfter(t, disable("secret-alice"), 890, 900)
	now = now.Add(time.Hour)
	wantRetryAfter(t, disable("secret-alice"), 890, 900)
	wantRetryAfter(t, nativeServe(t, e.h, tokenRequest(t, map[string]any{"code": "000000"})), 890, 900)
	if rec := nativeServe(t, e.h, tokenRequest(t, map[string]any{"password": wrong, "code": "000000"})); rec.Code != 401 || rec.Header().Get("Retry-After") != "" {
		t.Fatalf("wrong password while the codes are locked: %d %v", rec.Code, rec.Header())
	}
}

func TestEventsRetryAfter(t *testing.T) {
	e := newNativeEnv(t)
	req := httptest.NewRequest("GET", "/events", nil)
	rec := httptest.NewRecorder()
	a := New(e.app)
	a.streams.perKey["user:"+e.alice.ID] = maxSSEPerKey
	a.eventsStream(rec, req.WithContext(auth.WithUser(req.Context(), e.alice)))
	wantRetryAfter(t, rec, 30, 30)
}

func TestEveryRateLimitErrorHasRetryAfter(t *testing.T) {
	for _, err := range []error{auth.ErrRateLimited, auth.ErrTOTPLocked, newError(429, CodeRateLimited, "busy"), rateLimited(-time.Minute, "busy")} {
		rec := httptest.NewRecorder()
		writeErr(rec, httptest.NewRequest("GET", "/", nil), err)
		wantRetryAfter(t, rec, 1, 1)
	}
}
