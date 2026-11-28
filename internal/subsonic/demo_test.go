package subsonic

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"rainy/internal/auth"
	"rainy/internal/config"
)

// subsonicWrites are the methods that change something. Demo mode refuses them, so a new
// method must be classified here as well as in routes: the test fails until it is.
var subsonicWrites = []string{
	"startScan",
	"createPlaylist", "updatePlaylist", "deletePlaylist",
	"star", "unstar", "setRating", "scrobble",
	"createBookmark", "deleteBookmark", "savePlayQueue", "savePlayQueueByIndex",
	"createUser", "updateUser", "deleteUser", "changePassword",
	"createInternetRadioStation", "updateInternetRadioStation", "deleteInternetRadioStation",
	"refreshPodcasts", "createPodcastChannel", "deletePodcastChannel", "deletePodcastEpisode", "downloadPodcastEpisode",
	"createShare", "updateShare", "deleteShare", "addChatMessage", "jukeboxControl",
}

func TestEndpointsAreClassified(t *testing.T) {
	a := New(nil)
	for name, ep := range a.endpoints {
		if want := !slices.Contains(subsonicWrites, name); ep.read != want {
			t.Errorf("%s: read = %v, want %v", name, ep.read, want)
		}
	}
	for _, name := range subsonicWrites {
		if _, ok := a.endpoints[name]; !ok {
			t.Errorf("subsonicWrites lists %s, which is not a method", name)
		}
	}
}

// demoFixture switches the fixture to RAINY_MODE=demo with its demo account.
func demoFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.app.Cfg.Mode = config.ModeDemo
	u, err := f.app.Auth.EnsureDemoUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f.app.DemoUserID = u.ID
	return f
}

func failedCode(env jsonEnvelope) float64 {
	if env["status"] != "failed" {
		return -1
	}
	code, _ := env["error"].(map[string]any)["code"].(float64)
	return code
}

func TestDemoSignsInOnlyTheDemoAccount(t *testing.T) {
	f := demoFixture(t)

	// Any password or token signs in as demo, so a Subsonic client can be pointed at it.
	for _, p := range []url.Values{creds(auth.DemoUsername, "anything"), creds("DEMO", "")} {
		if env := f.callJSON("getAlbumList2", p, "type", "newest"); env["status"] != "ok" {
			t.Fatalf("demo read with %v: %v", p, env)
		}
	}
	tok := url.Values{"u": {auth.DemoUsername}, "t": {"0123456789abcdef0123456789abcdef"}, "s": {"salt"}, "v": {"1.16.1"}, "c": {"test"}}
	if env := f.callJSON("ping", tok); env["status"] != "ok" {
		t.Fatalf("demo token auth: %v", env)
	}
	// Real accounts and API keys open nothing, even with the right password.
	if code := failedCode(f.callJSON("ping", f.adminParams())); code != codeWrongCredentials {
		t.Fatalf("admin in demo: code %v, want %d", code, codeWrongCredentials)
	}
	if code := failedCode(f.callJSON("ping", url.Values{"apiKey": {"key"}, "v": {"1.16.1"}, "c": {"test"}})); code != codeInvalidAPIKey {
		t.Fatalf("api key in demo: code %v, want %d", code, codeInvalidAPIKey)
	}
}

func TestDemoRefusesWrites(t *testing.T) {
	f := demoFixture(t)
	demo := creds(auth.DemoUsername, "x")

	for _, name := range subsonicWrites {
		if code := failedCode(f.callJSON(name, demo, "id", "track1", "name", "x", "username", "x", "password", "secret123")); code != codeNotAuthorized {
			t.Errorf("%s: code %v, want %d", name, code, codeNotAuthorized)
		}
	}
	var annotations int
	if err := f.app.DB.R.Get(&annotations, `SELECT COUNT(*) FROM annotations`); err != nil || annotations != 0 {
		t.Fatalf("annotations after the refused writes: %d %v", annotations, err)
	}
	// Downloads stay off although the demo account reads like an administrator.
	if code := failedCode(f.callJSON("download", demo, "id", "track1")); code != codeNotAuthorized {
		t.Fatalf("download: code %v, want %d", code, codeNotAuthorized)
	}
	// Reading does not record the demo account as seen.
	u, err := f.app.Store.GetUser(context.Background(), f.app.DemoUserID)
	if err != nil || u.LastSeenAt != 0 {
		t.Fatalf("demo account touched: %v %+v", err, u)
	}
	// Other accounts' email addresses are left out.
	env := f.callJSON("getUsers", demo)
	for _, raw := range env["users"].(map[string]any)["user"].([]any) {
		if email := raw.(map[string]any)["email"]; email != nil && email != "" {
			t.Fatalf("getUsers shows an email address: %v", raw)
		}
	}
}
