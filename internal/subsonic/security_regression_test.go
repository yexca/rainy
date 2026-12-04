package subsonic

import (
	"net/url"
	"strings"
	"testing"

	"rainy/internal/nowplaying"
)

func TestAPIKeyCannotChangePasswordAndPasswordChangeRevokesCredentials(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	apiKey, err := f.app.Auth.GenerateAPIKey(ctx, f.alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	sessTok, err := f.app.Auth.CreateSession(ctx, f.alice.ID, "test", "203.0.113.1")
	if err != nil {
		t.Fatal(err)
	}

	// API-key auth must not be allowed to change passwords (would bypass current-password check).
	keyAuth := url.Values{"apiKey": {apiKey}, "v": {"1.16.1"}, "c": {"test"}}
	if code := f.failCode("changePassword", keyAuth, "username", "alice", "password", "hijacked-pass"); code != codeNotAuthorized {
		t.Fatalf("apiKey changePassword code = %d, want %d", code, codeNotAuthorized)
	}

	// Nor may an administrator's API key set its own account's password through updateUser.
	adminKey, err := f.app.Auth.GenerateAPIKey(ctx, f.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	adminKeyAuth := url.Values{"apiKey": {adminKey}, "v": {"1.16.1"}, "c": {"test"}}
	if code := f.failCode("updateUser", adminKeyAuth, "username", "admin", "password", "hijacked-pass"); code != codeNotAuthorized {
		t.Fatalf("apiKey updateUser of own password code = %d, want %d", code, codeNotAuthorized)
	}
	f.ok("ping", f.adminParams())

	// Password-authenticated changePassword succeeds and revokes existing sessions + API key.
	f.ok("changePassword", f.aliceParams(), "username", "alice", "password", "new-alice-pass")
	if _, err := f.app.Auth.SessionUser(ctx, sessTok); err == nil {
		t.Fatal("existing session survived Subsonic changePassword")
	}
	if _, err := f.app.Auth.UserByAPIKey(ctx, apiKey); err == nil {
		t.Fatal("existing API key survived Subsonic changePassword")
	}
}

func TestGetNowPlayingUsesCallerAnnotations(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	// Alice rates and stars track1, then plays it.
	if err := f.app.Store.SetRating(ctx, f.alice.ID, "track", "track1", 5); err != nil {
		t.Fatal(err)
	}
	if err := f.app.Store.SetStarred(ctx, f.alice.ID, "track", []string{"track1"}, true); err != nil {
		t.Fatal(err)
	}
	f.app.NowPlaying.Set(nowplaying.Entry{UserID: f.alice.ID, Username: f.alice.Username, TrackID: "track1", Player: "test"})

	// Bob calls getNowPlaying and must NOT see Alice's private rating or star.
	env := f.ok("getNowPlaying", creds("bob", "bobpass"))
	entry := jpath(t, env, "nowPlaying", "entry", 0).(map[string]any)
	if entry["userRating"] != nil {
		t.Fatalf("bob saw alice's userRating: %v", entry["userRating"])
	}
	if entry["starred"] != nil {
		t.Fatalf("bob saw alice's starred timestamp: %v", entry["starred"])
	}
}

func TestGetCoverArtCacheControlIsPrivate(t *testing.T) {
	f := newFixture(t)
	rec := f.get("getCoverArt", merge(f.aliceParams(), "id", "al-"+albumWet))
	if rec.Code != 200 {
		t.Fatalf("getCoverArt status %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.HasPrefix(cc, "private") {
		t.Fatalf("Cache-Control = %q, want private", cc)
	}
}
