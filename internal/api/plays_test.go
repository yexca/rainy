package api

import (
	"context"
	"slices"
	"strings"
	"testing"

	"rainy/internal/model"
	"rainy/internal/recommend"
	"rainy/internal/util"
)

func (e *nativeEnv) plays(token string, plays ...map[string]any) []string {
	e.t.Helper()
	got := nativeJSON[playsResponse](e.t, e.do("POST", "/plays", token, map[string]any{"player": "Phone app", "plays": plays}), 200)
	out := make([]string, len(got.Results))
	for i, r := range got.Results {
		if r.ID != plays[i]["id"] {
			e.t.Fatalf("result %d is for %q, want %q", i, r.ID, plays[i]["id"])
		}
		out[i] = r.Result
	}
	return out
}

func (e *nativeEnv) historyOf(userID string) []model.Play {
	e.t.Helper()
	plays, _, err := e.app.Store.ListPlays(context.Background(), userID, 0, 0, 0, 100)
	if err != nil {
		e.t.Fatal(err)
	}
	return plays
}

// A batch sent after a while offline: every play is judged by itself and answered in order, at the
// time the song was playing. A song that is gone or out of the user's reach is no reason to refuse
// the others, and the whole batch may be sent again.
func TestNativePlays(t *testing.T) {
	e := newAccessEnv(t) // alice cannot read the library of trk-secret
	at := util.NowMs() - 3_600_000
	batch := []map[string]any{
		{"id": "p1", "trackId": e.id("one"), "startedAt": at, "listened": 175.5, "end": "finished", "origin": "mix"},
		{"id": "p2", "trackId": "nope", "startedAt": at + 200_000, "listened": 100},
		{"id": "p3", "trackId": e.id("umbrella"), "startedAt": at + 400_000, "listened": 4, "end": "next", "origin": "auto"},
		{"id": "p4", "trackId": "trk-secret", "startedAt": at + 500_000, "listened": 170, "end": "finished"},
		{"id": "p5", "trackId": e.id("puddles"), "startedAt": at + 600_000, "listened": 0},
	}
	want := []string{"played", "notFound", "skipped", "notFound", "none"}
	for range 2 {
		if got := e.plays(e.aliceTok, batch...); !slices.Equal(got, want) {
			t.Fatalf("results %v, want %v", got, want)
		}
	}
	if h := e.historyOf(e.alice.ID); len(h) != 1 || h[0].TrackID != e.id("one") || h[0].PlayedAt != at || h[0].Client != "Phone app" {
		t.Fatalf("history %+v", h)
	}
	skips, err := e.app.Store.SkipsSincePlayed(context.Background(), e.alice.ID, 0)
	if err != nil || len(skips) != 1 || skips[0].TrackID != e.id("umbrella") || skips[0].SkippedAt != at+400_000 {
		t.Fatalf("skips %+v, %v", skips, err)
	}
	if got := e.plays(e.aliceTok, map[string]any{"id": "p5", "trackId": e.id("puddles"), "startedAt": at, "listened": 90}); got[0] != "played" {
		t.Fatalf("the undecided play became %s", got[0])
	}

	// No start, or one ahead of the server's clock, means now.
	before := util.NowMs()
	e.plays(e.bobTok, map[string]any{"id": "b1", "trackId": e.id("one"), "listened": 100},
		map[string]any{"id": "b2", "trackId": e.id("one"), "startedAt": before + 3_600_000, "listened": 100})
	h := e.historyOf(e.bob.ID)
	if len(h) != 2 {
		t.Fatalf("history %+v", h)
	}
	for _, p := range h {
		if p.PlayedAt < before || p.PlayedAt > util.NowMs() {
			t.Fatalf("played at %d, want now (%d)", p.PlayedAt, before)
		}
	}
}

func TestNativePlaysRejects(t *testing.T) {
	e := newNativeEnv(t)
	play := func(change map[string]any) map[string]any {
		p := map[string]any{"id": "p", "trackId": e.id("one"), "startedAt": 1, "listened": 100}
		for k, v := range change {
			p[k] = v
			if v == nil {
				delete(p, k)
			}
		}
		return p
	}
	body := func(player any, plays ...map[string]any) map[string]any {
		return map[string]any{"player": player, "plays": plays}
	}
	nativeErrorCode(t, e.do("POST", "/plays", "", body("web", play(nil))), 401)
	many := make([]map[string]any, maxPlayReports+1)
	for i := range many {
		many[i] = play(nil)
	}
	for name, b := range map[string]map[string]any{
		"no player":         body("", play(nil)),
		"long player":       body(strings.Repeat("é", 33), play(nil)),
		"no plays":          body("web"),
		"too many plays":    body("web", many...),
		"no id":             body("web", play(map[string]any{"id": ""})),
		"long id":           body("web", play(map[string]any{"id": strings.Repeat("x", 65)})),
		"no song":           body("web", play(map[string]any{"trackId": ""})),
		"no listened":       body("web", play(map[string]any{"listened": nil})),
		"negative listened": body("web", play(map[string]any{"listened": -1})),
		"listened text":     body("web", play(map[string]any{"listened": "NaN"})),
		"unknown end":       body("web", play(map[string]any{"end": "stopped"})),
		"unknown origin":    body("web", play(map[string]any{"origin": "radio"})),
		"one of two wrong":  body("web", play(nil), play(map[string]any{"end": "stopped"})),
	} {
		t.Run(name, func(t *testing.T) { nativeErrorCode(t, e.do("POST", "/plays", e.aliceTok, b), 400) })
	}
	if h := e.historyOf(e.alice.ID); len(h) != 0 {
		t.Fatalf("a refused request recorded %+v", h)
	}
}

func TestNativeNowPlaying(t *testing.T) {
	e := newNativeEnv(t)
	body := map[string]any{"trackId": e.id("one"), "player": "Phone app"}
	nativeErrorCode(t, e.do("POST", "/now-playing", "", body), 401)
	nativeErrorCode(t, e.do("POST", "/now-playing", e.aliceTok, map[string]any{"trackId": e.id("one")}), 400)
	nativeErrorCode(t, e.do("POST", "/now-playing", e.aliceTok, map[string]any{"player": "Phone app"}), 400)
	nativeErrorCode(t, e.do("POST", "/now-playing", e.aliceTok, map[string]any{"trackId": "nope", "player": "Phone app"}), 404)
	nativeExpect(t, e.do("POST", "/now-playing", e.aliceTok, body), 204)
	list := e.app.NowPlaying.List()
	if len(list) != 1 || list[0].TrackID != e.id("one") || list[0].Player != "Phone app" || list[0].UserID != e.alice.ID {
		t.Fatalf("now playing %+v", list)
	}
	if h := e.historyOf(e.alice.ID); len(h) != 0 {
		t.Fatalf("history %+v", h)
	}
}

// A completed play that names its start counts once however often it is sent; one without a time
// is always a new play.
func TestNativeScrobbleRepeats(t *testing.T) {
	e := newNativeEnv(t)
	at := util.NowMs() - 600_000
	for _, tc := range []struct {
		time  int64
		plays int
	}{{at, 1}, {at, 1}, {at + 1, 2}, {at + 1e9, 3}, {at + 1e9, 3}, {0, 4}, {0, 5}} {
		nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": e.id("one"), "submission": true, "time": tc.time}), 204)
		if h := e.historyOf(e.alice.ID); len(h) != tc.plays {
			t.Fatalf("after a play at %d: %d plays, want %d", tc.time, len(h), tc.plays)
		}
	}
}

func TestNativeRecommendNext(t *testing.T) {
	e := newNativeEnv(t)
	entry := func(key string) map[string]any { return map[string]any{"trackId": e.id(key), "origin": "user"} }
	queue := []map[string]any{entry("one"), {"trackId": "nope", "origin": "auto", "listened": 0}, entry("umbrella")}
	nativeErrorCode(t, e.do("POST", "/recommend/next", "", map[string]any{"queue": queue, "current": 0}), 401)
	next := func(body map[string]any) []string {
		t.Helper()
		got := nativeJSON[nextResponse](t, e.do("POST", "/recommend/next", e.aliceTok, body), 200)
		if got.Tracks == nil {
			t.Fatal("tracks is null")
		}
		ids := nativeTrackIDs(got.Tracks)
		slices.Sort(ids)
		return ids
	}
	all := []string{e.id("feature"), e.id("guestTrack"), e.id("puddles"), e.id("tone")}
	if got := next(map[string]any{"queue": queue, "current": 2, "similarTo": nil}); !slices.Equal(got, all) {
		t.Fatalf("next %v, want every other song", got)
	}
	if got := next(map[string]any{"queue": queue, "current": 0, "similarTo": e.id("one"), "limit": 2}); len(got) != 2 || slices.Contains(got, e.id("tone")) {
		t.Fatalf("similar songs %v", got)
	}
	if got := next(map[string]any{"queue": queue, "current": 2, "filter": map[string]any{"skipLongTracks": true, "longTrackMinutes": 3}}); !slices.Equal(got, []string{e.id("tone")}) {
		t.Fatalf("songs under 3 minutes: %v", got)
	}
	if got := next(map[string]any{"queue": queue, "current": 2, "filter": model.Preferences{LongTrackMinutes: 3}}); !slices.Equal(got, all) {
		t.Fatalf("preferences that keep long songs: %v", got)
	}
	if got := next(map[string]any{"queue": []any{}, "current": -1}); len(got) != 6 {
		t.Fatalf("for an empty queue: %v", got)
	}

	many := make([]map[string]any, recommend.MaxQueue+1)
	for i := range many {
		many[i] = entry("one")
	}
	for name, body := range map[string]map[string]any{
		"no current":           {"queue": queue},
		"current past the end": {"queue": queue, "current": 3},
		"no current song":      {"queue": queue, "current": -1},
		"empty queue":          {"queue": []any{}, "current": 0},
		"long queue":           {"queue": many, "current": 0},
		"limit":                {"queue": queue, "current": 0, "limit": recommend.MaxMixSize + 1},
		"no minutes":           {"queue": queue, "current": 0, "filter": map[string]any{"longTrackMinutes": 0}},
		"too many minutes":     {"queue": queue, "current": 0, "filter": map[string]any{"longTrackMinutes": 601}},
		"long without minutes": {"queue": queue, "current": 0, "filter": map[string]any{"skipLongTracks": true}},
		"no song":              {"queue": []any{map[string]any{"origin": "user"}}, "current": 0},
		"unknown origin":       {"queue": []any{map[string]any{"trackId": "x", "origin": "radio"}}, "current": 0},
		"unknown end":          {"queue": []any{map[string]any{"trackId": "x", "end": "stopped"}}, "current": 0},
		"negative listened":    {"queue": []any{map[string]any{"trackId": "x", "listened": -1}}, "current": 0},
	} {
		t.Run(name, func(t *testing.T) { nativeErrorCode(t, e.do("POST", "/recommend/next", e.aliceTok, body), 400) })
	}
}
