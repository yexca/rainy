package subsonic

import (
	"encoding/hex"
	"net/url"
	"strings"
	"testing"

	"rainy/internal/nowplaying"
)

// Account changes need password authentication. A token or API key is a value clients put
// in stream URLs, which reach casting devices and proxy logs: replaying an administrator's
// must not create an administrator, and replaying anyone's must not take their account.
func TestAccountChangesNeedPasswordAuth(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	adminKey, err := f.app.Auth.GenerateAPIKey(ctx, f.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	aliceKey, err := f.app.Auth.GenerateAPIKey(ctx, f.alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	apiKeyAuth := func(key string) url.Values { return url.Values{"apiKey": {key}, "v": {"1.16.1"}, "c": {"test"}} }
	encAuth := func(user, pass string) url.Values {
		return url.Values{"u": {user}, "p": {"enc:" + hex.EncodeToString([]byte(pass))}, "v": {"1.16.1"}, "c": {"test"}}
	}

	cases := []struct {
		method     string
		kv         []string
		token, key url.Values // the caller's token and API key sign-ins
		password   url.Values // the caller's password sign-in, plain or enc:
	}{
		{"createUser", []string{"username", "carol", "password", "carolpass", "email", "carol@example.com", "adminRole", "true"},
			tokenCreds("admin", "adminpass", "s1"), apiKeyAuth(adminKey), f.adminParams()},
		{"updateUser", []string{"username", "alice", "adminRole", "true"},
			tokenCreds("admin", "adminpass", "s2"), apiKeyAuth(adminKey), encAuth("admin", "adminpass")},
		{"changePassword", []string{"username", "alice", "password", "new-alice-pass"},
			tokenCreds("alice", "alicepass", "s3"), apiKeyAuth(aliceKey), encAuth("alice", "alicepass")},
		{"deleteUser", []string{"username", "bob"},
			tokenCreds("admin", "adminpass", "s4"), apiKeyAuth(adminKey), f.adminParams()},
	}
	for _, c := range cases {
		for name, p := range map[string]url.Values{"token": c.token, "api key": c.key} {
			if code := f.failCode(c.method, p, c.kv...); code != codeAuthNotSupported {
				t.Errorf("%s with a %s: code %d, want %d", c.method, name, code, codeAuthNotSupported)
			}
		}
	}
	if _, err := f.app.Store.GetUserByUsername(ctx, "carol"); err == nil {
		t.Error("a token or API key created carol")
	}
	if u, _ := f.app.Store.GetUserByUsername(ctx, "alice"); u == nil || u.IsAdmin {
		t.Error("a token or API key made alice an administrator")
	}
	if _, err := f.app.Store.GetUserByUsername(ctx, "bob"); err != nil {
		t.Error("a token or API key deleted bob")
	}
	f.ok("ping", f.aliceParams())

	for _, c := range cases {
		f.ok(c.method, c.password, c.kv...)
	}
	if u, err := f.app.Store.GetUserByUsername(ctx, "carol"); err != nil || !u.IsAdmin {
		t.Errorf("createUser with a password: %+v, %v", u, err)
	}
	if u, _ := f.app.Store.GetUserByUsername(ctx, "alice"); u == nil || !u.IsAdmin {
		t.Error("updateUser with an enc: password did not apply")
	}
	f.ok("ping", creds("alice", "new-alice-pass"))
	if _, err := f.app.Store.GetUserByUsername(ctx, "bob"); err == nil {
		t.Error("deleteUser with a password did not delete bob")
	}
}

func TestPasswordChangeRevokesCredentials(t *testing.T) {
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
