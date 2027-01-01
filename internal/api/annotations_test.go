package api

import (
	"testing"
	"time"

	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/nowplaying"
	"rainy/internal/util"
)

func TestNativeStarAndRating(t *testing.T) {
	e := newNativeEnv(t)
	nativeErrorCode(t, e.do("POST", "/star", "", map[string]any{"type": "track", "ids": []string{"x"}, "starred": true}), 401)
	nativeErrorCode(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "song", "ids": []string{"x"}, "starred": true}), 400)
	nativeErrorCode(t, e.do("POST", "/star", e.aliceTok, "[]"), 400)

	nativeExpect(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "track", "ids": []string{e.id("one"), " ", e.id("tone")}, "starred": true}), 204)
	tr := nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("one"), e.aliceTok, nil), 200)
	if !tr.Starred || tr.StarredAt == nil {
		t.Fatalf("not starred: %+v", tr)
	}
	if tr = nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("one"), e.bobTok, nil), 200); tr.Starred {
		t.Fatal("stars are per user")
	}
	nativeExpect(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "album", "ids": []string{e.blueSkies}, "starred": true}), 204)
	nativeExpect(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "artist", "ids": []string{e.sineWave}, "starred": true}), 204)
	nativeExpect(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "track", "ids": []string{e.id("one")}, "starred": false}), 204)
	if tr = nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("one"), e.aliceTok, nil), 200); tr.Starred {
		t.Fatal("still starred")
	}
	if al := nativeJSON[model.Album](t, e.do("GET", "/albums/"+e.blueSkies, e.aliceTok, nil), 200); !al.Starred {
		t.Fatal("album not starred")
	}
	// Empty id list is a no-op.
	nativeExpect(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "track", "ids": []string{}, "starred": true}), 204)
	ids := make([]string, maxIDsPerRequest+1)
	for i := range ids {
		ids[i] = "x"
	}
	nativeErrorCode(t, e.do("POST", "/star", e.aliceTok, map[string]any{"type": "track", "ids": ids, "starred": true}), 400)

	// Ratings.
	nativeExpect(t, e.do("POST", "/rating", e.aliceTok, map[string]any{"type": "track", "id": e.id("tone"), "rating": 4}), 204)
	if tr = nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("tone"), e.aliceTok, nil), 200); tr.Rating != 4 {
		t.Fatalf("rating %d", tr.Rating)
	}
	nativeExpect(t, e.do("POST", "/rating", e.aliceTok, map[string]any{"type": "track", "id": e.id("tone"), "rating": 0}), 204)
	if tr = nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("tone"), e.aliceTok, nil), 200); tr.Rating != 0 {
		t.Fatal("rating not cleared")
	}
	nativeErrorCode(t, e.do("POST", "/rating", e.aliceTok, map[string]any{"type": "track", "id": e.id("tone"), "rating": 6}), 400)
	nativeErrorCode(t, e.do("POST", "/rating", e.aliceTok, map[string]any{"type": "track", "id": e.id("tone"), "rating": -1}), 400)
	nativeErrorCode(t, e.do("POST", "/rating", e.aliceTok, map[string]any{"type": "genre", "id": "x", "rating": 1}), 400)
	nativeErrorCode(t, e.do("POST", "/rating", e.aliceTok, map[string]any{"type": "album", "rating": 1}), 400)
}

// A star or a rating from a device that was offline does not replace a later one; the old path takes one without an age as made now.
func TestV1StarsAndRatingsKeepTheLastChange(t *testing.T) {
	e := newNativeEnv(t)
	const minute = 60_000
	one, tone := e.id("one"), e.id("tone")
	send := func(path string, body map[string]any, status int) {
		t.Helper()
		rec := e.do("POST", path, e.aliceTok, body)
		if status != 409 {
			nativeExpect(t, rec, status)
		} else if code := nativeErrorCode(t, rec, status); code != CodeOutdated {
			t.Errorf("%s %v: %s", path, body, code)
		}
	}
	star := func(starred bool, ageMs int64, status int, ids ...string) {
		t.Helper()
		send(onV1+"/star", map[string]any{"type": "track", "ids": ids, "starred": starred, "ageMs": ageMs}, status)
	}
	rate := func(rating int, ageMs int64, status int) {
		t.Helper()
		send(onV1+"/rating", map[string]any{"type": "track", "id": one, "rating": rating, "ageMs": ageMs}, status)
	}
	expect := func(id string, starred bool, rating int) model.Track {
		t.Helper()
		tr := nativeJSON[model.Track](t, e.do("GET", onV1+"/tracks/"+id, e.aliceTok, nil), 200)
		if tr.Starred != starred || tr.Rating != rating {
			t.Errorf("%s: starred %v, rating %d; want %v, %d", tr.Title, tr.Starred, tr.Rating, starred, rating)
		}
		return tr
	}

	star(true, 10*minute, 204, one)
	rate(4, 10*minute, 204)
	tr := expect(one, true, 4)
	if ago := util.NowMs() - *tr.StarredAt; ago < 10*minute || ago > 11*minute {
		t.Errorf("starred %d ms ago, want ten minutes", ago)
	}
	star(false, 20*minute, 409, one)
	star(true, 20*minute, 409, tone, one)
	rate(0, 20*minute, 409)
	expect(one, true, 4)
	expect(tone, false, 0)
	star(false, -1, 400, one)
	rate(0, -1, 400)
	star(false, 0, 204, one)
	rate(0, 0, 204)
	expect(one, false, 0)

	send("/star", map[string]any{"type": "track", "ids": []string{one}, "starred": true}, 204)
	send("/rating", map[string]any{"type": "track", "id": one, "rating": 3}, 204)
	star(false, minute, 409, one)
	rate(1, minute, 409)
	expect(one, true, 3)
}

// A completed play keeps the origin the player reports; one without it, or with a value this
// version does not know, is of unknown origin. A skip is stored for its user and is no play.
func TestNativePlayOriginAndSkip(t *testing.T) {
	e := newNativeEnv(t)
	submit := func(body map[string]any) string {
		t.Helper()
		body["trackId"], body["submission"] = e.id("tone"), true
		nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, body), 204)
		var origin string
		if err := e.app.DB.R.Get(&origin, `SELECT origin FROM play_history ORDER BY id DESC LIMIT 1`); err != nil {
			t.Fatal(err)
		}
		return origin
	}
	for _, tc := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"origin": "user"}, "user"}, {map[string]any{"origin": "auto"}, "auto"},
		{map[string]any{"origin": "mix"}, "mix"}, {map[string]any{"origin": "picks"}, "picks"},
		{map[string]any{"origin": "elsewhere"}, ""}, {map[string]any{}, ""},
	} {
		if got := submit(tc.body); got != tc.want {
			t.Errorf("%v: origin %q, want %q", tc.body, got, tc.want)
		}
	}

	nativeErrorCode(t, e.do("POST", "/skip", "", map[string]any{"trackId": e.id("one")}), 401)
	nativeErrorCode(t, e.do("POST", "/skip", e.aliceTok, map[string]any{}), 400)
	nativeErrorCode(t, e.do("POST", "/skip", e.aliceTok, map[string]any{"trackId": "nope"}), 404)
	nativeExpect(t, e.do("POST", "/skip", e.aliceTok, map[string]any{"trackId": e.id("one")}), 204)
	var skips []struct {
		UserID  string `db:"user_id"`
		TrackID string `db:"track_id"`
	}
	if err := e.app.DB.R.Select(&skips, `SELECT user_id, track_id FROM track_skips`); err != nil {
		t.Fatal(err)
	}
	if len(skips) != 1 || skips[0].UserID != e.alice.ID || skips[0].TrackID != e.id("one") {
		t.Fatalf("skips %+v", skips)
	}
	if tr := nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("one"), e.aliceTok, nil), 200); tr.PlayCount != 0 || tr.PlayedAt != 0 {
		t.Fatalf("the skipped song has %d plays", tr.PlayCount)
	}
}

func TestNativeScrobble(t *testing.T) {
	e := newNativeEnv(t)
	ch, cancel := e.app.Bus.Subscribe()
	defer cancel()

	nativeErrorCode(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"submission": false}), 400)
	nativeErrorCode(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": "nope", "submission": false}), 404)
	nativeErrorCode(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": "nope", "submission": true}), 404)

	// Now playing.
	nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": e.id("tone"), "submission": false}), 204)
	list := e.app.NowPlaying.List()
	if len(list) != 1 || list[0].TrackID != e.id("tone") || list[0].Username != "alice" || list[0].Player != "web" {
		t.Fatalf("now playing %+v", list)
	}
	select {
	case ev := <-ch:
		entries, ok := ev.Data.([]nowplaying.Entry)
		if ev.Type != events.TypeNowPlaying || !ok || len(entries) != 1 {
			t.Fatalf("event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no nowPlaying event")
	}
	if tr := nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("tone"), e.aliceTok, nil), 200); tr.PlayCount != 0 {
		t.Fatal("now playing must not count as a play")
	}
	// A second player of the same user is listed separately.
	nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": e.id("one"), "player": "phone"}), 204)
	if n := len(e.app.NowPlaying.List()); n != 2 {
		t.Fatalf("players %d", n)
	}

	// Submissions.
	at := time.Now().Add(-time.Hour).UnixMilli()
	nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": e.id("tone"), "submission": true, "time": at}), 204)
	nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": e.id("tone"), "submission": true}), 204)
	tr := nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("tone"), e.aliceTok, nil), 200)
	if tr.PlayCount != 2 || tr.PlayedAt <= at {
		t.Fatalf("plays %d at %d", tr.PlayCount, tr.PlayedAt)
	}
	// Future timestamps are clamped to now.
	future := time.Now().Add(24 * time.Hour).UnixMilli()
	nativeExpect(t, e.do("POST", "/scrobble", e.aliceTok, map[string]any{"trackId": e.id("one"), "submission": true, "time": future}), 204)
	if tr = nativeJSON[model.Track](t, e.do("GET", "/tracks/"+e.id("one"), e.aliceTok, nil), 200); tr.PlayedAt >= future || tr.PlayCount != 1 {
		t.Fatalf("future play %+v", tr.PlayedAt)
	}
	if al := nativeJSON[model.Album](t, e.do("GET", "/albums/"+e.tones, e.aliceTok, nil), 200); al.PlayCount != 2 {
		t.Fatalf("album plays %d", al.PlayCount)
	}
}
