package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rainy/internal/auth"
	"rainy/internal/events"
	"rainy/internal/scanner"
)

func TestCSRFBlocksCrossOriginAndSameSiteCookiePosts(t *testing.T) {
	e := newNativeEnv(t)

	// Create a real session cookie directly via Auth.
	sessTok, err := e.app.Auth.CreateSession(t.Context(), e.admin.ID, "test", "203.0.113.1")
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: auth.CookieName, Value: sessTok}}

	postWith := func(headers map[string]string, useBearer bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/me/apikey", nil)
		req.Host = "rainy.example:7650"
		if useBearer {
			req.Header.Set("Authorization", "Bearer "+e.adminTok)
		} else {
			for _, c := range cookies {
				req.AddCookie(c)
			}
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return nativeServe(t, e.h, req)
	}

	// Same-site cross-origin (sibling port or sibling subdomain) must be blocked.
	nativeErrorCode(t, postWith(map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://rainy.example:8080"}, false), 403)
	// Cross-site must be blocked.
	nativeErrorCode(t, postWith(map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, false), 403)
	// Missing Sec-Fetch-Site with mismatched Origin must be blocked.
	nativeErrorCode(t, postWith(map[string]string{"Origin": "http://rainy.example:8080"}, false), 403)
	// Same-origin cookie POST succeeds.
	nativeExpect(t, postWith(map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://rainy.example:7650"}, false), 200)
	// Bearer token without cookie is exempt from browser CSRF checks.
	nativeExpect(t, postWith(map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://client.example"}, true), 200)
}

func TestVisibleEventHidesScanFromNonAdmins(t *testing.T) {
	e := newNativeEnv(t)
	a := New(e.app)
	ev := events.Event{Type: events.TypeScan, Data: scanner.Status{LastError: "open /srv/private/music: permission denied"}}

	if _, send := a.visibleEvent(context.Background(), e.alice, ev); send {
		t.Fatal("non-admin listener received scan event containing LastError")
	}
	if got, send := a.visibleEvent(context.Background(), e.admin, ev); !send || got.Data.(scanner.Status).LastError == "" {
		t.Fatalf("admin should receive full scan event, got send=%v ev=%+v", send, got)
	}
}

func TestLoginSuccessDoesNotResetIPLimiter(t *testing.T) {
	e := newNativeEnv(t)
	const ip = "203.0.113.55"
	// Fail 9 times against an unknown account, then succeed once as alice; 1 more failure must still lock ip.
	for range 9 {
		if _, _, err := e.app.Auth.Login(t.Context(), "victim", "wrong", "", ip); err != auth.ErrInvalidCredentials {
			t.Fatalf("expected ErrInvalidCredentials, got %v", err)
		}
	}
	if _, _, err := e.app.Auth.Login(t.Context(), "alice", "secret-alice", "", ip); err != nil {
		t.Fatalf("valid login failed: %v", err)
	}
	if _, _, err := e.app.Auth.Login(t.Context(), "victim", "wrong", "", ip); err != auth.ErrInvalidCredentials {
		t.Fatalf("10th failure: %v", err)
	}
	if _, _, err := e.app.Auth.Login(t.Context(), "alice", "secret-alice", "", ip); !errors.Is(err, auth.ErrRateLimited) {
		t.Fatalf("expected IP lockout after 10 failures across valid login, got %v", err)
	}
	// Oversized usernames are rejected cleanly.
	if _, _, err := e.app.Auth.Login(t.Context(), strings.Repeat("a", 5000), "pass", "", "203.0.113.99"); err != auth.ErrInvalidCredentials {
		t.Fatalf("oversized username: %v", err)
	}
}
