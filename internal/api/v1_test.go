package api

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/loudness"
	"rainy/internal/model"
	"rainy/internal/transcode"
)

const (
	onOld = ""
	onV1  = v1Prefix
)

// v1Refuses fails the test unless rec is a 400 whose message names what is wrong.
func v1Refuses(t *testing.T, what string, rec *httptest.ResponseRecorder, name string) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Errorf("v1 %s: status %d, want 400; body %s", what, rec.Code, rec.Body)
		return
	}
	if code := nativeErrorCode(t, rec, http.StatusBadRequest); code != CodeBadRequest || !strings.Contains(rec.Body.String(), name) {
		t.Errorf("v1 %s: %s, want a message about %q", what, rec.Body, name)
	}
}

func withQuery(path, query string) string {
	if query == "" {
		return path
	}
	return path + "?" + query
}

// What the old /api ignores, lowers or takes for something else is refused by v1, for every kind of parameter.
// `same` is the query that the old path answers alike; "-" compares only the status, for answers that vary.
func TestV1RefusesValuesTheOldPathForgives(t *testing.T) {
	e := newNativeEnv(t)
	for i := range 3 {
		if _, err := e.app.Store.SetBookmarkPosition(t.Context(), e.admin.ID, e.id([]string{"one", "umbrella", "tone"}[i]), 1000, 0); err != nil {
			t.Fatal(err)
		}
	}
	one := e.id("one")
	for _, c := range []struct{ path, query, same string }{
		{"/home", "reshuffle=maybe", "-"},

		{"/albums", "sort=bogus", ""},
		{"/albums", "sort=Year", ""},
		{"/albums", "order=up", ""},
		{"/albums", "starred=maybe", ""},
		{"/albums", "programs=all", ""},
		{"/albums", "libraryId=x", ""},
		{"/albums", "libraryId=0", ""},
		{"/albums", "libraryId=-1", "-"},
		{"/albums", "fromYear=recent", ""},
		{"/albums", "fromYear=0", ""},
		{"/albums", "toYear=10000", ""},
		{"/albums", "offset=-1", ""},
		{"/albums", "offset=1.5", ""},
		{"/albums", "limit=ten", ""},
		{"/albums", "limit=0", ""},
		{"/albums", "limit=-1", ""},
		{"/albums", "limit=1001", "limit=1000"},
		{"/albums", "sort=name&sort=year", "sort=name"},
		{"/albums", "limit=2&limit=3", "limit=2"},

		{"/artists", "sort=bogus", ""},
		{"/artists", "order=up", ""},
		{"/artists", "all=maybe", ""},
		{"/artists", "starred=maybe", ""},
		{"/artists", "programs=only", ""},
		{"/artists", "libraryId=x", ""},
		{"/artists", "limit=1001", "limit=1000"},
		{"/artists/index", "order=up", ""},
		{"/artists/index", "programs=only", ""},
		{"/artists/" + e.rainyDays + "/similar", "limit=x", ""},
		{"/artists/" + e.rainyDays + "/similar", "limit=0", "limit=-1"},
		{"/artists/" + e.rainyDays + "/similar", "limit=51", "limit=50"},

		{"/tracks", "sort=bogus", ""},
		{"/tracks", "order=up", ""},
		{"/tracks", "starred=2", ""},
		{"/tracks", "missing=yes", ""},
		{"/tracks", "programs=none", ""},
		{"/tracks", "libraryId=x", ""},
		{"/tracks", "fromYear=x", ""},
		{"/tracks", "toYear=x", ""},
		{"/tracks", "offset=x", ""},
		{"/tracks", "limit=1001", "limit=1000"},

		{"/search", "q=rain&artists=-1", "q=rain&artists=0"},
		{"/search", "q=rain&albums=501", "q=rain&albums=500"},
		{"/search", "q=rain&tracks=x", "q=rain"},
		{"/search", "q=rain&libraryId=x", "q=rain"},
		{"/search", "tracks=x", ""},

		{"/random", "size=0", "-"},
		{"/random", "size=501", "-"},
		{"/random", "size=x", "-"},
		{"/random", "fromYear=x", "-"},
		{"/recent-tracks", "limit=0", ""},
		{"/recent-tracks", "limit=501", ""},
		{"/recent-tracks", "limit=x", ""},

		{"/stream/" + one, "format=ogg", ""},
		{"/stream/" + one, "bitrate=high", ""},
		{"/stream/" + one, "bitrate=0", ""},
		{"/stream/" + one, "bitrate=321", ""},
		{"/stream/" + one, "offset=-1", ""},
		{"/stream/" + one, "offset=NaN", ""},
		{"/stream/" + one, "offset=Inf", ""},
		{"/cover/al-" + e.blueSkies, "size=big", ""},
		{"/cover/al-" + e.blueSkies, "size=-1", ""},

		{"/listening/report", "period=2025&tz=Mars/Base", "period=2025&tz=UTC"},
		{"/listening/report", "tz=Local", "-"},
		{"/listening/report", "limit=0", "-"},
		{"/listening/report", "period=2025&limit=51", "period=2025&limit=50"},
		{"/listening/report", "from=x", "-"},
		{"/listening/history", "tz=Mars/Base", ""},
		{"/listening/history", "to=x", ""},
		{"/listening/history", "limit=501", "limit=500"},
		{"/listening/history", "offset=-1", ""},
		{"/recommend/daily", "tz=Mars/Base", "-"},
		{"/recommend/weekly", "tz=Mars/Base", "-"},
	} {
		bad := withQuery(c.path, c.query)
		name, _, _ := strings.Cut(c.query[strings.LastIndex(c.query, "&")+1:], "=")
		v1Refuses(t, bad, e.do(http.MethodGet, onV1+bad, e.adminTok, nil), name)
		old := e.do(http.MethodGet, onOld+bad, e.adminTok, nil)
		if old.Code != http.StatusOK {
			t.Errorf("old %s: status %d, want 200; body %s", bad, old.Code, old.Body)
			continue
		}
		if c.same == "-" {
			continue
		}
		if same := e.do(http.MethodGet, onOld+withQuery(c.path, c.same), e.adminTok, nil); old.Body.String() != same.Body.String() {
			t.Errorf("old %s answers unlike ?%s:\n%s\n%s", bad, c.same, old.Body, same.Body)
		}
	}

	// Refused on both.
	for _, path := range []string{"/albums?sort=random&seed=0", "/tracks?ids=" + strings.Repeat("x,", maxIDsPerRequest+1),
		"/bookmarks?trackIds=" + strings.Repeat("x,", maxBookmarkIDs+1), "/lyrics/" + one + "?segment=0", "/listening/report?period=fortnight",
		"/listening/report?period=7d&from=5", "/listening/history?from=5&to=5"} {
		for _, prefix := range []string{onV1, onOld} {
			nativeExpect(t, e.do(http.MethodGet, prefix+path, e.adminTok, nil), http.StatusBadRequest)
		}
	}
	malformed := e.do(http.MethodGet, onV1+"/albums?q=%zz", e.adminTok, nil)
	v1Refuses(t, "a malformed query", malformed, "query")
	nativeExpect(t, e.do(http.MethodGet, "/albums?q=%zz", e.adminTok, nil), http.StatusOK)
}

// An enum value and a limit that v1 declares are ones that the handlers know, so none is refused or silently replaced.
func TestV1TakesWhatItDeclares(t *testing.T) {
	e := newNativeEnv(t)
	ok := func(path, query string) {
		t.Helper()
		if w := e.do(http.MethodGet, onV1+withQuery(path, query), e.adminTok, nil); w.Code != http.StatusOK {
			t.Errorf("v1 %s?%s: %d %s", path, query, w.Code, w.Body)
		}
	}
	for _, d := range v1Declared(t) {
		if d.method != http.MethodGet || strings.Contains(d.path, "{") || d.path == "/events" {
			continue
		}
		for _, p := range d.query {
			switch p.kind {
			case kindEnum:
				for _, v := range p.values {
					ok(d.path, p.name+"="+v)
				}
			case kindInteger:
				ok(d.path, p.name+"="+strconv.FormatInt(p.lo, 10))
				ok(d.path, p.name+"="+strconv.FormatInt(p.hi, 10))
			case kindFlag:
				for _, v := range []string{"1", "true", "YES", "on", "0", "false", "No", "off"} {
					ok(d.path, p.name+"="+v)
				}
			case kindTimeZone:
				ok(d.path, p.name+"=Asia/Shanghai")
				ok(d.path, p.name+"=UTC")
			case kindPeriod:
				for _, v := range []string{"7d", "30d", "90d", "12m", "all", "2025", "2025-02"} {
					ok(d.path, p.name+"="+v)
				}
			}
			ok(d.path, p.name+"=") // no value is as good as no parameter
		}
	}
	ok("/albums", "order=DESC&limit=+")
	ok("/tracks", "somethingNew=1&sort=title")
	ok("/search", "q=rain&artists=0&albums=0&tracks=0")
	ok("/listening/history", "from=1&to=2")
	if got := nativeJSON[Page[model.Track]](t, e.do(http.MethodGet, onV1+"/tracks?genre=Nope", e.adminTok, nil), http.StatusOK); got.Total != 0 {
		t.Errorf("an unknown genre lists %d tracks", got.Total)
	}
	if got := nativeJSON[Page[model.Track]](t, e.do(http.MethodGet, onV1+"/tracks?ids=", e.adminTok, nil), http.StatusOK); got.Total == 0 {
		t.Error("empty ids narrow the list")
	}
	want := e.do(http.MethodGet, "/tracks?sort=title&order=desc&limit=3", e.adminTok, nil).Body.String()
	if got := e.do(http.MethodGet, onV1+"/tracks?sort=title&order=desc&limit=3", e.adminTok, nil).Body.String(); got != want {
		t.Errorf("v1 lists %s\nthe old path %s", got, want)
	}
}

// A body that v1 refuses changes nothing; the old path still takes it.
func TestV1RequiredAndStrictBodies(t *testing.T) {
	e := newNativeEnv(t)
	one, umbrella := e.id("one"), e.id("umbrella")
	pl := nativeJSON[model.Playlist](t, e.do(http.MethodPost, onV1+"/playlists", e.aliceTok, map[string]any{"name": "Mine", "trackIds": []string{one, umbrella}}), http.StatusCreated)
	nativeExpect(t, e.do(http.MethodPut, onV1+"/queue", e.aliceTok, map[string]any{"trackIds": []string{one}, "currentId": one, "positionMs": 7000, "ageMs": 0}), http.StatusOK)
	nativeExpect(t, e.do(http.MethodPut, onV1+"/bookmarks/"+one, e.aliceTok, map[string]any{"positionMs": 61_000, "ageMs": 0}), http.StatusOK)
	nativeExpect(t, e.do(http.MethodPost, onV1+"/star", e.aliceTok, map[string]any{"type": "track", "ids": []string{one}, "starred": true, "ageMs": 0}), http.StatusNoContent)
	nativeExpect(t, e.do(http.MethodPost, onV1+"/rating", e.aliceTok, map[string]any{"type": "track", "id": one, "rating": 4, "ageMs": 0}), http.StatusNoContent)

	queue := func(more map[string]any) map[string]any {
		b := map[string]any{"trackIds": []string{one, umbrella}, "currentId": umbrella, "positionMs": 1000, "ageMs": 0}
		for k, v := range more {
			if b[k] = v; v == nil {
				delete(b, k)
			}
		}
		return b
	}
	tracks := "/playlists/" + pl.ID + "/tracks"
	version := nativeJSON[playlistDetail](t, e.do(http.MethodGet, onV1+"/playlists/"+pl.ID, e.aliceTok, nil), http.StatusOK).Version
	state := func() string {
		return e.do(http.MethodGet, "/queue", e.aliceTok, nil).Body.String() + e.do(http.MethodGet, "/bookmarks?trackIds="+one, e.aliceTok, nil).Body.String() +
			e.do(http.MethodGet, "/playlists/"+pl.ID, e.aliceTok, nil).Body.String() + e.do(http.MethodGet, "/listening/history", e.aliceTok, nil).Body.String() +
			e.do(http.MethodGet, "/tracks/"+one, e.aliceTok, nil).Body.String()
	}
	before := state()
	cases := []struct {
		method, path string
		body         any
		about        string
	}{
		{http.MethodPut, "/queue", queue(map[string]any{"ageMs": nil}), "ageMs"},
		{http.MethodPut, "/queue", `{"trackIds":["` + one + `"],"currentId":"","positionMs":0,"ageMs":null}`, "ageMs"},
		{http.MethodPut, "/queue", "", "trackIds"},
		{http.MethodPut, "/queue", queue(map[string]any{"positionMs": -5}), "positionMs"},
		{http.MethodPut, "/queue", queue(map[string]any{"currentIndex": 2}), "currentIndex"},
		{http.MethodPut, "/queue", queue(map[string]any{"currentIndex": -2}), "currentIndex"},
		{http.MethodPut, "/queue", queue(map[string]any{"segments": []int{0, -1}}), "segments"},
		{http.MethodPut, "/bookmarks/" + one, map[string]any{"positionMs": 5}, "ageMs"},
		{http.MethodPut, tracks, map[string]any{"trackIds": []string{one}}, "ifVersion"},
		{http.MethodPut, tracks, map[string]any{"trackIds": []string{one}, "ifVersion": nil}, "ifVersion"},
		{http.MethodDelete, tracks, map[string]any{"positions": []int{0}}, "ifVersion"},
		{http.MethodPost, "/plays", map[string]any{"player": "Phone app", "plays": []map[string]any{{"id": "p1", "trackId": one, "startedAt": -1, "listened": 175}}}, "startedAt"},
		{http.MethodPost, "/recommend/next", map[string]any{"current": -1, "similarTo": one, "limit": 0}, "limit"},
		{http.MethodDelete, "/bookmarks/" + one, nil, "ageMs"},
	}
	for _, c := range cases {
		v1Refuses(t, c.method+" "+c.path, e.do(c.method, onV1+c.path, e.aliceTok, c.body), c.about)
	}
	for _, c := range []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodPost, "/star", map[string]any{"type": "track", "ids": []string{one}, "starred": false, "ageMs": 0}},
		{http.MethodPost, "/rating", map[string]any{"type": "track", "id": one, "rating": 0, "ageMs": 0}},
		{http.MethodPut, "/queue", queue(nil)},
		{http.MethodPost, tracks, map[string]any{"trackIds": []string{one}}},
		{http.MethodPut, tracks, map[string]any{"trackIds": []string{one}, "ifVersion": version}},
		{http.MethodDelete, tracks, map[string]any{"positions": []int{0}, "ifVersion": version}},
	} {
		for name := range c.body {
			without := maps.Clone(c.body)
			delete(without, name)
			v1Refuses(t, c.method+" "+c.path+" without "+name, e.do(c.method, onV1+c.path, e.aliceTok, without), name)
			without[name] = nil
			v1Refuses(t, c.method+" "+c.path+" with no "+name, e.do(c.method, onV1+c.path, e.aliceTok, without), name)
		}
	}
	nativeExpect(t, e.do(http.MethodPut, onV1+tracks, e.aliceTok, map[string]any{"trackIds": []string{one}, "ifVersion": ""}), http.StatusConflict)
	for _, positions := range [][]int{{0, 2}, {-1}} {
		v1Refuses(t, "a position outside the list", e.do(http.MethodDelete, onV1+tracks, e.aliceTok, map[string]any{"positions": positions, "ifVersion": version}), "positions")
	}
	for _, age := range []string{"-1", "soon", ""} {
		v1Refuses(t, "ageMs="+age, e.do(http.MethodDelete, onV1+"/bookmarks/"+one+"?ageMs="+age, e.aliceTok, nil), "ageMs")
	}
	if after := state(); after != before {
		t.Fatalf("a refused request changed something:\n%s\n%s", before, after)
	}
	left := nativeJSON[model.Playlist](t, e.do(http.MethodDelete, tracks, e.aliceTok, map[string]any{"positions": []int{0, 2, -1}, "ifVersion": version}), http.StatusOK)
	if left.SongCount != 1 {
		t.Errorf("the old path leaves %d songs, want 1", left.SongCount)
	}
	for _, c := range cases {
		if w := e.do(c.method, onOld+c.path, e.aliceTok, c.body); w.Code >= http.StatusBadRequest {
			t.Errorf("old %s %s with %v: %d %s", c.method, c.path, c.body, w.Code, w.Body)
		}
	}

	nativeExpect(t, e.do(http.MethodPut, onV1+"/queue", e.aliceTok, queue(map[string]any{"currentIndex": -1, "segments": []int{0, 1}, "somethingNew": true})), http.StatusOK)
	nativeExpect(t, e.do(http.MethodPut, onV1+tracks, e.aliceTok, map[string]any{"trackIds": []string{one}, "ifVersion": version}), http.StatusConflict)
	nativeExpect(t, e.do(http.MethodDelete, onV1+"/bookmarks/"+one+"?ageMs=0", e.aliceTok, nil), http.StatusNoContent)
}

// Everything around the handlers treats both paths alike: sign-in, roles, cross-site requests, and JSON errors.
func TestV1GuardsLikeTheOldPath(t *testing.T) {
	e := newNativeEnv(t)
	public := []string{"/auth/status", "/auth/setup", "/auth/login", "/auth/logout", "/auth/token"}
	onlyV1 := []string{"/auth/token", "/me/sessions", "/me/sessions/{id}", "/me/preferences"}
	prefixes := []string{onV1, onOld}
	same := func(what string, status int, send func(prefix string) *httptest.ResponseRecorder) {
		t.Helper()
		for _, prefix := range prefixes {
			if w := send(prefix); w.Code != status || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Errorf("%s under %q: %d %s", what, prefix, w.Code, w.Body)
			}
		}
	}
	for _, d := range v1Declared(t) {
		path := routeParam.ReplaceAllString(d.path, "x")
		prefixes = []string{onV1, onOld}
		if slices.Contains(onlyV1, d.path) {
			prefixes = []string{onV1}
			nativeErrorCode(t, e.do(d.method, onOld+path, e.adminTok, "{}"), http.StatusNotFound)
		}
		if !slices.Contains(public, d.path) {
			same(d.method+" "+d.path+" without a sign-in", http.StatusUnauthorized, func(prefix string) *httptest.ResponseRecorder {
				return e.do(d.method, prefix+path, "", nil)
			})
		}
		if d.method == http.MethodGet || d.method == http.MethodHead {
			continue
		}
		same(d.method+" "+d.path+" from another site", http.StatusForbidden, func(prefix string) *httptest.ResponseRecorder {
			req := nativeRequest(t, d.method, prefix+path, "", "{}")
			req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: e.adminTok})
			req.Header.Set("Sec-Fetch-Site", "cross-site")
			return nativeServe(t, e.h, req)
		})
	}
	prefixes = []string{onV1, onOld}
	radio := map[string]any{"name": "Radio", "streamUrl": "https://radio.example.org/live"}
	for _, c := range [][2]string{{http.MethodPost, "/radios"}, {http.MethodPut, "/radios/x"}, {http.MethodDelete, "/radios/x"}} {
		same(c[0]+" "+c[1]+" without the role", http.StatusForbidden, func(prefix string) *httptest.ResponseRecorder {
			return e.do(c[0], prefix+c[1], e.aliceTok, radio)
		})
	}
	same("an unknown path", http.StatusNotFound, func(prefix string) *httptest.ResponseRecorder {
		return e.do(http.MethodGet, prefix+"/nope", e.adminTok, nil)
	})
	same("a wrong method", http.StatusMethodNotAllowed, func(prefix string) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, prefix+"/albums", e.adminTok, nil)
	})

	for _, c := range [][2]string{{http.MethodPost, "/scrobble"}, {http.MethodPost, "/skip"}, {http.MethodPost, "/recommend/mix"},
		{http.MethodGet, "/manage/program-folders"}, {http.MethodGet, "/admin/users"}, {http.MethodGet, "/health"}} {
		if code := nativeErrorCode(t, e.do(c[0], onV1+c[1], e.adminTok, "{}"), http.StatusNotFound); code != CodeNotFound {
			t.Errorf("v1 %s: %s", c[1], code)
		}
		if w := e.do(c[0], onOld+c[1], e.adminTok, "{}"); w.Code == http.StatusNotFound && strings.Contains(w.Body.String(), "no such endpoint") {
			t.Errorf("the old path lost %s", c[1])
		}
	}
}

func TestV1InDevelopmentMode(t *testing.T) {
	e := newNativeEnv(t)
	dev, err := e.app.Auth.EnsureDevelopmentUser(t.Context(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	e.app.DevUserID = dev.ID
	e.h = New(e.app).Routes()
	for _, prefix := range []string{onV1, onOld} {
		if u := nativeJSON[model.User](t, e.do(http.MethodGet, prefix+"/me", "", nil), http.StatusOK); u.Username != "dev" {
			t.Errorf("%q: signed in as %q", prefix, u.Username)
		}
	}
}

// v1 listens to `programs` wherever it is given; the old path has places where it doesn't.
func TestV1ProgramsAlwaysCount(t *testing.T) {
	e := newNativeEnv(t)
	if err := e.app.Store.AddProgramFolder(t.Context(), e.lib.ID, "Sine Wave/Tones"); err != nil {
		t.Fatal(err)
	}
	one, tone := e.id("one"), e.id("tone")
	for _, id := range []string{one, tone} {
		nativeExpect(t, e.do(http.MethodPost, "/star", e.bobTok, map[string]any{"type": "track", "ids": []string{id}, "starred": true}), http.StatusNoContent)
	}
	for _, id := range []string{e.tones, e.blueSkies} {
		nativeExpect(t, e.do(http.MethodPost, "/star", e.bobTok, map[string]any{"type": "album", "ids": []string{id}, "starred": true}), http.StatusNoContent)
	}
	ids := func(prefix, path string) []string {
		t.Helper()
		type item struct{ ID string }
		var out []string
		for _, it := range nativeJSON[Page[item]](t, e.do(http.MethodGet, prefix+path, e.bobTok, nil), http.StatusOK).Items {
			out = append(out, it.ID)
		}
		slices.Sort(out)
		return out
	}
	both := []string{one, tone}
	slices.Sort(both)
	albums := []string{e.tones, e.blueSkies}
	slices.Sort(albums)
	for _, c := range []struct {
		path      string
		v1, onOld []string
	}{
		{"/tracks?starred=true", both, both},
		{"/tracks?starred=true&programs=only", []string{tone}, both},
		{"/tracks?ids=" + one + "," + tone, both, both},
		{"/tracks?programs=only&ids=" + one + "," + tone, []string{tone}, both},
		{"/tracks?programs=only&albumId=" + e.blueSkies + "", nil, []string{one, e.id("puddles"), e.id("umbrella")}},
		{"/tracks?programs=only&dir=" + "Sine%20Wave/Tones", []string{tone}, []string{tone}},
		{"/tracks?programs=only&sort=random", []string{tone}, nil},
		{"/albums?starred=true&programs=only", []string{e.tones}, albums},
		{"/albums?programs=only&sort=random", []string{e.tones}, nil},
	} {
		if got := ids(onV1, c.path); !slices.Equal(got, c.v1) {
			t.Errorf("v1 %s: %v, want %v", c.path, got, c.v1)
		}
		if got := ids(onOld, c.path); c.onOld != nil && !slices.Equal(got, c.onOld) {
			t.Errorf("old %s: %v, want %v", c.path, got, c.onOld)
		} else if c.onOld == nil && (slices.Contains(got, tone) || slices.Contains(got, e.tones)) {
			t.Errorf("old %s lists the program: %v", c.path, got)
		}
	}
	if got := ids(onV1, "/tracks?programs=include&sort=random"); !slices.Contains(got, tone) || !slices.Contains(got, one) {
		t.Errorf("v1 random with programs: %v", got)
	}
}

func TestV1MissingNeedsAManager(t *testing.T) {
	e := newNativeEnv(t)
	for _, mode := range []string{"include", "only"} {
		nativeErrorCode(t, e.do(http.MethodGet, onV1+"/tracks?missing="+mode, e.aliceTok, nil), http.StatusForbidden)
		old := nativeJSON[Page[model.Track]](t, e.do(http.MethodGet, "/tracks?missing="+mode, e.aliceTok, nil), http.StatusOK)
		if slices.Contains(nativeTrackIDs(old.Items), e.id("gone")) {
			t.Errorf("the old path lists a missing track with missing=%s", mode)
		}
	}
	got := nativeJSON[Page[model.Track]](t, e.do(http.MethodGet, onV1+"/tracks?missing=only", e.adminTok, nil), http.StatusOK)
	if !slices.Equal(nativeTrackIDs(got.Items), []string{e.id("gone")}) {
		t.Errorf("a manager gets %v", nativeTrackIDs(got.Items))
	}
}

// Without trackIds v1 lists every bookmark that the user can read, the old path none.
func TestV1ListsAllBookmarks(t *testing.T) {
	e := newAccessEnv(t) // alice cannot read the library of trk-secret
	ctx := context.Background()
	for i, id := range []string{e.id("one"), "trk-secret", e.id("tone")} {
		if _, err := e.app.Store.SetBookmarkPosition(ctx, e.alice.ID, id, 1000, int64(100_000-i*1000)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.app.Store.SetBookmarkPosition(ctx, e.bob.ID, e.id("puddles"), 1000, 0); err != nil {
		t.Fatal(err)
	}
	list := func(target string) []string {
		out := []string{}
		for _, b := range nativeJSON[[]model.Bookmark](t, e.do(http.MethodGet, target, e.aliceTok, nil), http.StatusOK) {
			out = append(out, b.TrackID)
		}
		return out
	}
	for _, query := range []string{"", "?trackIds="} {
		if got := list(onV1 + "/bookmarks" + query); !slices.Equal(got, []string{e.id("tone"), e.id("one")}) {
			t.Errorf("v1 %q: %v", query, got)
		}
		if got := list("/bookmarks" + query); len(got) != 0 {
			t.Errorf("old %q: %v", query, got)
		}
	}
	if got := list(onV1 + "/bookmarks?trackIds=" + e.id("one") + ",trk-secret"); !slices.Equal(got, []string{e.id("one")}) {
		t.Errorf("v1 by id: %v", got)
	}
}

// A format that was asked for is not swapped for the file as it is. A bitrate alone is a ceiling that may not be reached.
func TestV1StreamWithoutFFmpeg(t *testing.T) {
	e := newNativeEnv(t)
	e.app.Transcoder = transcode.New(filepath.Join(t.TempDir(), "no-ffmpeg"))
	tone := "/stream/" + e.id("tone")
	for _, c := range []struct {
		path string
		v1   int
	}{
		{tone + "?format=mp3", http.StatusServiceUnavailable},
		{tone + "?format=MP3&bitrate=128", http.StatusServiceUnavailable},
		{"/stream/" + e.id("one") + "?format=mp3&offset=30", http.StatusServiceUnavailable},
		{"/stream/" + e.id("one") + "?format=mp3", http.StatusOK}, // it is one already
		{tone, http.StatusOK},
		{tone + "?format=raw", http.StatusOK},
		{tone + "?bitrate=128", http.StatusOK},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			w := e.do(method, onV1+c.path, e.aliceTok, nil)
			nativeExpect(t, w, c.v1)
			if c.v1 != http.StatusOK && method == http.MethodGet {
				if code := nativeErrorCode(t, w, c.v1); code != CodeUnavailable {
					t.Errorf("%s: code %q", c.path, code)
				}
			}
			nativeExpect(t, e.do(method, onOld+c.path, e.aliceTok, nil), http.StatusOK)
		}
	}
}

// What an app needs to know before it asks, on both paths. Without a sign-in it says nothing about the server's tools.
func TestAuthStatusSaysWhatTheServerCanDo(t *testing.T) {
	e := newNativeEnv(t)
	ffmpeg := func(path string) {
		e.app.Transcoder = transcode.New(path)
		e.app.Loudness = loudness.New(loudness.Options{Store: e.app.Store, Transcoder: e.app.Transcoder})
	}
	check := func(token string, formats []string, measures bool) {
		t.Helper()
		for _, prefix := range []string{onV1, onOld} {
			w := e.do(http.MethodGet, prefix+"/auth/status", token, nil)
			st := nativeJSON[authStatusResponse](t, w, http.StatusOK)
			if st.APIRevision != apiRevision || !slices.Equal(st.TranscodeFormats, formats) || st.TranscodeFormats == nil || st.Loudness != measures {
				t.Errorf("%q: %s", prefix, w.Body)
			}
		}
	}
	ffmpeg(filepath.Join(t.TempDir(), "no-ffmpeg"))
	check("", []string{}, false)
	check(e.aliceTok, []string{}, false)

	anyProgram, err := os.Executable() // it only has to be there
	if err != nil {
		t.Fatal(err)
	}
	ffmpeg(anyProgram)
	check("", []string{}, false)
	check(e.aliceTok, []string{"mp3", "opus", "aac"}, true)

	e.app.Loudness = loudness.New(loudness.Options{Store: e.app.Store, Transcoder: e.app.Transcoder, ReadOnly: true})
	check(e.aliceTok, []string{"mp3", "opus", "aac"}, false)
}

// The streams of a user count together, whichever path they were opened on.
func TestEventStreamsShareTheirLimit(t *testing.T) {
	e := newNativeEnv(t)
	a := New(e.app)
	e.h = a.Routes()
	for range maxSSEPerKey {
		if _, ok := a.streams.acquire("user:" + e.alice.ID); !ok {
			t.Fatal("the limit is lower than it says")
		}
	}
	for _, prefix := range []string{onV1, onOld} {
		nativeExpect(t, e.do(http.MethodGet, prefix+"/events", e.aliceTok, nil), http.StatusTooManyRequests)
	}
}

// Demo mode's lists of what it still allows and what it refuses hold on both paths.
func TestDemoModeOnBothPaths(t *testing.T) {
	e := newDemoEnv(t)
	routes, ok := e.h.(chi.Routes)
	if !ok {
		t.Fatalf("Routes returned %T", e.h)
	}
	for _, prefix := range []string{onV1, onOld} {
		for _, path := range []string{"/recommend/next", "/playlists/import/preview"} {
			if w := e.do(http.MethodPost, prefix+path, `{"current":-1,"text":"#EXTM3U"}`); w.Code == http.StatusForbidden {
				t.Errorf("%s%s is refused: %s", prefix, path, w.Body)
			}
		}
		for _, c := range [][2]string{{http.MethodPut, "/queue"}, {http.MethodPost, "/plays"}, {http.MethodPost, "/auth/login"}, {http.MethodDelete, "/me/apikey"}} {
			if !routes.Match(chi.NewRouteContext(), c[0], prefix+c[1]) {
				t.Fatalf("no route %s %s%s", c[0], prefix, c[1])
			}
			if code := nativeErrorCode(t, e.do(c[0], prefix+c[1], "{}"), http.StatusForbidden); code != CodeDemoReadOnly {
				t.Errorf("%s %s%s: %s", c[0], prefix, c[1], code)
			}
		}
		st := nativeJSON[authStatusResponse](t, e.do(http.MethodGet, prefix+"/auth/status", ""), http.StatusOK)
		if !st.Demo || st.Loudness || st.APIRevision != apiRevision {
			t.Errorf("%s: status %+v", prefix, st)
		}
	}
}

func TestV1TimeZoneNamesNeedNoZoneInfo(t *testing.T) {
	p := timeZone("tz")
	for name, ok := range map[string]bool{"Europe/Berlin": true, "UTC": true, "Etc/GMT+5": true, "Local": false, "Etc/Unknown": false,
		"+08:00": false, "../etc/passwd": false, strings.Repeat("x", 65): false} {
		if _, err := p.value([]string{name}); (err == nil) != ok {
			t.Errorf("%q: %v", name, err)
		}
	}
}
