package recommend

import (
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"rainy/internal/db/dbtest"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

var ctx = context.Background()

type env struct {
	t   *testing.T
	st  *store.Store
	svc *Service
	now time.Time
	u   *model.User
	ids map[string]string // title → track id
}

// newEnv builds a synthetic library: for each artist, songs titled "<artist> <n>" in the
// given genre. The service's clock is fixed and its random part is zero.
func newEnv(t *testing.T, artists map[string]struct {
	genre string
	songs int
}) *env {
	t.Helper()
	st := store.New(dbtest.New(t))
	lib := &model.Library{Name: "Music", Path: t.TempDir()}
	if err := st.CreateLibrary(ctx, lib); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, now: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC), ids: map[string]string{}}
	var tracks []model.Track
	for name, a := range artists {
		for n := 1; n <= a.songs; n++ {
			title := fmt.Sprintf("%s %d", name, n)
			tr := model.Track{ID: util.NewID(), LibraryID: lib.ID, Path: name + "/" + title + ".flac", Mtime: 1000,
				Title: title, Artist: name, Album: name + " Album", AlbumArtist: name,
				AlbumID: util.AlbumID(name, name+" Album"), ArtistID: util.ArtistID(name), AlbumArtistID: util.ArtistID(name),
				TrackNumber: n, Genre: a.genre, Duration: 180}
			tracks = append(tracks, tr)
			e.ids[title] = tr.ID
		}
	}
	if err := st.UpsertTracks(ctx, tracks); err != nil {
		t.Fatal(err)
	}
	if err := st.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	e.u = &model.User{Username: "listener", PasswordEnc: "synthetic"}
	if err := st.CreateUser(ctx, e.u); err != nil {
		t.Fatal(err)
	}
	e.svc = New(st)
	e.svc.now = func() time.Time { return e.now }
	e.svc.rand = func() float64 { return 0 }
	return e
}

func (e *env) play(title string, ago time.Duration) {
	e.t.Helper()
	if err := e.st.RecordPlay(ctx, e.u.ID, e.ids[title], e.now.Add(-ago).UnixMilli(), "web", ""); err != nil {
		e.t.Fatal(err)
	}
}

func artistsOf(ts []model.Track) map[string]int {
	out := map[string]int{}
	for _, t := range ts {
		out[t.Artist]++
	}
	return out
}

func trackIDs(ts []model.Track) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}

var library = map[string]struct {
	genre string
	songs int
}{
	"Alpha": {"Rock", 6}, "Beta": {"Rock", 4}, "Gamma": {"Rock", 4},
	"Delta": {"Jazz", 4}, "Epsilon": {"Jazz", 4}, "Zeta": {"Folk", 4},
}

// A mix follows the seeds: the seed artist and artists sharing its genres come first, at most
// two songs per artist, never a seed, an excluded song or a song rated one star.
func TestMixFollowsSeeds(t *testing.T) {
	e := newEnv(t, library)
	if err := e.st.SetRating(ctx, e.u.ID, "track", e.ids["Alpha 2"], 1); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Exclude: []string{e.ids["Alpha 3"]}, Limit: 6})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 {
		t.Fatalf("got %d songs, want 6", len(got))
	}
	for _, tr := range got {
		if tr.ID == e.ids["Alpha 1"] || tr.ID == e.ids["Alpha 2"] || tr.ID == e.ids["Alpha 3"] {
			t.Fatalf("picked a seed, an excluded or a one-star song: %s", tr.Title)
		}
	}
	by := artistsOf(got)
	if by["Alpha"] != 2 || by["Beta"] != 2 || by["Gamma"] != 2 {
		t.Fatalf("want two each of Alpha, Beta, Gamma (same artist, then same genre), got %v", by)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Artist == got[i-1].Artist {
			t.Fatalf("same artist twice in a row: %v", trackTitles(got))
		}
	}
}

// spread separates songs by the same artist even when they all come last: with nothing
// later to swap in, a trailing repeat moves back between two other artists (a regression:
// "A B A B G G" used to stay as it was).
func TestSpreadMovesTrailingRepeatsBack(t *testing.T) {
	p := &picker{cands: map[string]*scored{}}
	for id, artist := range map[string]string{"a1": "A", "a2": "A", "b1": "B", "b2": "B", "g1": "G", "g2": "G", "g3": "G"} {
		p.cands[id] = &scored{Candidate: store.Candidate{ArtistID: artist}}
	}
	for _, in := range [][]string{
		{"a1", "b1", "a2", "b2", "g1", "g2"},
		{"g1", "g2", "a1", "b1"},
		{"a1", "b1", "a2", "g1", "g2", "g3"},
	} {
		got := p.spread(slices.Clone(in))
		if len(got) != len(in) {
			t.Fatalf("spread(%v) = %v: lost songs", in, got)
		}
		for i := 1; i < len(got); i++ {
			if p.cands[got[i]].artist() == p.cands[got[i-1]].artist() {
				t.Fatalf("spread(%v) = %v: same artist twice in a row", in, got)
			}
		}
	}
	// One artist only: nothing can go in between, and nothing is lost.
	if got := p.spread([]string{"g1", "g2", "g3"}); len(got) != 3 {
		t.Fatalf("spread of one artist = %v", got)
	}
}

// A small library still fills the mix by lifting the per-artist cap; without seeds or plays
// a mix is random songs.
func TestMixFallbacks(t *testing.T) {
	e := newEnv(t, map[string]struct {
		genre string
		songs int
	}{"Solo": {"Rock", 5}})
	got, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Solo 1"]}, Limit: 10})
	if err != nil || len(got) != 4 {
		t.Fatalf("one-artist library: %d songs, err %v; want the 4 other songs", len(got), err)
	}
	got, err = e.svc.Mix(ctx, e.u.ID, MixQuery{Limit: 3})
	if err != nil || len(got) != 3 {
		t.Fatalf("no seeds: %d songs, err %v", len(got), err)
	}
	if _, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Limit: MaxMixSize + 1}); err == nil {
		t.Fatal("limit above the maximum accepted")
	}
	if _, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: make([]string, MaxSeeds+1)}); err == nil {
		t.Fatal("too many seeds accepted")
	}
}

// With Similar, a favorite from another genre never takes the place of a song that has something
// in common with the seeds; other songs only fill a mix the library cannot fill otherwise.
func TestMixSimilar(t *testing.T) {
	e := newEnv(t, library)
	for n := 1; n <= 4; n++ {
		id := e.ids[fmt.Sprintf("Zeta %d", n)] // Folk
		if err := e.st.SetStarred(ctx, e.u.ID, "track", []string{id}, true); err != nil {
			t.Fatal(err)
		}
		if err := e.st.SetRating(ctx, e.u.ID, "track", id, 5); err != nil {
			t.Fatal(err)
		}
	}
	mix := func(similar bool, limit int) map[string]int {
		t.Helper()
		got, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: limit, Similar: similar})
		if err != nil || len(got) != limit {
			t.Fatalf("mix of %d songs, err %v; want %d", len(got), err, limit)
		}
		return artistsOf(got)
	}
	if by := mix(false, 8); by["Zeta"] == 0 {
		t.Fatalf("a mix leaves the favorites of another genre out: %v", by)
	}
	// Rock has 13 songs besides the seed.
	if by := mix(true, 13); by["Alpha"] != 5 || by["Beta"] != 4 || by["Gamma"] != 4 {
		t.Fatalf("a similar mix has songs of other genres: %v", by)
	}
	if by := mix(true, 16); by["Alpha"]+by["Beta"]+by["Gamma"] != 13 {
		t.Fatalf("a similar mix filled up before the similar songs ran out: %v", by)
	}
}

func TestMixSimilarPutsOtherSongsLast(t *testing.T) {
	e := newEnv(t, map[string]struct {
		genre string
		songs int
	}{"Alpha": {"Rock", 4}, "Delta": {"Jazz", 3}, "Zeta": {"Folk", 3}})
	got, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 8, Similar: true})
	if err != nil || len(got) != 8 {
		t.Fatalf("mix of %d songs, err %v", len(got), err)
	}
	// Alpha has three songs besides the seed: they play in a row rather than after a song of another genre.
	if by := artistsOf(got[:3]); by["Alpha"] != 3 {
		t.Fatalf("a song of another genre comes before a similar one: %v", trackTitles(got))
	}
	for i := 4; i < len(got); i++ {
		if got[i].Artist == got[i-1].Artist {
			t.Fatalf("an artist plays twice in a row: %v", trackTitles(got))
		}
	}
}

// Songs played in the last day go to the back of a mix.
func TestMixAvoidsRecentPlays(t *testing.T) {
	e := newEnv(t, library)
	e.play("Beta 1", time.Hour)
	e.play("Beta 2", time.Hour)
	got, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 6})
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range got {
		if tr.ID == e.ids["Beta 1"] || tr.ID == e.ids["Beta 2"] {
			t.Fatalf("picked %s, played an hour ago, while other songs were available", tr.Title)
		}
	}
}

// The daily mix stays the same all day, changes the next day, leaves out removed songs and
// mixes favorites to rediscover with songs never played.
func TestDailyMix(t *testing.T) {
	big := map[string]struct {
		genre string
		songs int
	}{}
	for name, a := range library {
		big[name] = struct {
			genre string
			songs int
		}{a.genre, 8} // 48 songs: more than a mix holds
	}
	e := newEnv(t, big)
	day := 24 * time.Hour
	for range 3 {
		e.play("Alpha 1", 60*day) // a favorite not heard for two months
	}
	e.play("Alpha 2", 2*day)
	e.play("Delta 1", 2*day)

	first, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if first.Date != "2026-10-01" || len(first.Tracks) != DailySize {
		t.Fatalf("first mix %s with %d songs", first.Date, len(first.Tracks))
	}
	ids := trackIDs(first.Tracks)
	if !slices.Contains(ids, e.ids["Alpha 1"]) {
		t.Fatal("the favorite to rediscover is missing")
	}
	if slices.Contains(ids, e.ids["Alpha 2"]) || slices.Contains(ids, e.ids["Delta 1"]) {
		t.Fatal("a song played two days ago is in the mix")
	}
	if by := artistsOf(first.Tracks); len(by) != 6 {
		t.Fatalf("artists %v", by)
	}

	e.play("Gamma 1", time.Hour)
	if err := e.st.MarkTracksMissing(ctx, []string{first.Tracks[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(6 * time.Hour)
	again, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if again.CreatedAt != first.CreatedAt || !slices.Equal(trackIDs(again.Tracks), trackIDs(first.Tracks)[1:]) {
		t.Fatal("the mix changed during the day (beyond leaving out the removed song)")
	}

	// Asia/Tokyo is already on the next day.
	tokyo := time.FixedZone("UTC+9", 9*60*60)
	next, err := e.svc.Daily(ctx, e.u.ID, tokyo)
	if err != nil || next.Date != "2026-10-02" || next.CreatedAt == first.CreatedAt {
		t.Fatalf("next day's mix %+v %v", next, err)
	}
}

// sized is the test library with n songs per artist.
func sized(n int) map[string]struct {
	genre string
	songs int
} {
	out := maps.Clone(library)
	for name, a := range out {
		a.songs = n
		out[name] = a
	}
	return out
}

// daily returns the ids of today's mix, which must hold n songs.
func (e *env) daily(n int) []string {
	e.t.Helper()
	mix, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil {
		e.t.Fatal(err)
	}
	if len(mix.Tracks) != n {
		e.t.Fatalf("mix of %s has %d songs, want %d", mix.Date, len(mix.Tracks), n)
	}
	return trackIDs(mix.Tracks)
}

// shared counts the ids that are in both lists.
func shared(a, b []string) int {
	n := 0
	for _, id := range a {
		if slices.Contains(b, id) {
			n++
		}
	}
	return n
}

// A new daily mix takes songs the mixes of the last days did not offer first, then those
// offered longest ago, whatever the random part says; mixes kept in memory count the same. A
// mix made again during its day is not held back by the one it replaces, only by the days before.
func TestDailyMixAvoidsOffered(t *testing.T) {
	for _, tc := range []struct {
		name   string
		memory bool
	}{{"stored", false}, {"in memory", true}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, sized(16)) // 96 songs: three mixes and six songs more
			if tc.memory {
				e.svc.KeepMixesInMemory()
			}
			e.svc.rand = rand.Float64
			first := e.daily(DailySize)
			e.now = e.now.Add(24 * time.Hour)
			second := e.daily(DailySize)
			if n := shared(second, first); n != 0 {
				t.Fatalf("%d songs of yesterday's mix are back", n)
			}

			// Most of today's mix is gone; the user likes the songs left of it.
			gone, left := second[:DailySize/2+1], second[DailySize/2+1:]
			if err := e.st.MarkTracksMissing(ctx, gone, true); err != nil {
				t.Fatal(err)
			}
			for _, id := range left {
				if err := e.st.SetRating(ctx, e.u.ID, "track", id, 5); err != nil {
					t.Fatal(err)
				}
			}
			e.svc.rand = func() float64 { return 0 }
			e.now = e.now.Add(time.Hour)
			again := e.daily(DailySize)
			if n := shared(again, left); n != len(left) {
				t.Fatalf("%d of the %d liked songs of the replaced mix are in the new one", n, len(left))
			}
			if n := shared(again, first); n != 0 {
				t.Fatalf("%d songs of yesterday's mix are in the mix made again", n)
			}
			if err := e.st.MarkTracksMissing(ctx, gone, false); err != nil {
				t.Fatal(err)
			}
			for _, id := range left {
				if err := e.st.SetRating(ctx, e.u.ID, "track", id, 0); err != nil {
					t.Fatal(err)
				}
			}

			// 36 songs were not offered yet; the day after, those run out.
			e.now = e.now.Add(24 * time.Hour)
			third := e.daily(DailySize)
			if n := shared(third, slices.Concat(first, again)); n != 0 {
				t.Fatalf("%d songs of the last two mixes are back while others are left", n)
			}
			e.now = e.now.Add(24 * time.Hour)
			fourth := e.daily(DailySize)
			if n := shared(fourth, slices.Concat(again, third)); n != 0 {
				t.Fatalf("%d songs of the last two mixes are back before older ones", n)
			}
		})
	}
}

// Songs offered before are pushed back, not left out: a small library fills its mix every day
// with the same artist cap, and a small source keeps its share of it.
func TestDailyMixRepeatsWhenNeeded(t *testing.T) {
	small := newEnv(t, sized(6)) // 36 songs, 6 more than a mix
	first := small.daily(DailySize)
	small.now = small.now.Add(24 * time.Hour)
	if n := shared(small.daily(DailySize), first); n != DailySize-6 {
		t.Fatalf("%d songs repeated, want %d: the six others and the rest again", n, DailySize-6)
	}
	tiny := newEnv(t, sized(2))
	for range 3 {
		tiny.daily(12) // the whole library
		tiny.now = tiny.now.Add(24 * time.Hour)
	}

	many := map[string]struct {
		genre string
		songs int
	}{}
	for i := range 20 {
		many[fmt.Sprintf("Artist %02d", i)] = struct {
			genre string
			songs int
		}{"Rock", 3}
	}
	e := newEnv(t, many) // 60 songs
	var favorites []string
	for i := range 4 {
		for n := 1; n <= 2; n++ {
			title := fmt.Sprintf("Artist %02d %d", i, n)
			e.play(title, 40*24*time.Hour)
			e.play(title, 41*24*time.Hour)
			favorites = append(favorites, e.ids[title])
		}
	}
	for range 3 {
		ids := e.daily(DailySize)
		if n := shared(favorites, ids); n != len(favorites) {
			t.Fatalf("%d of the %d favorites to rediscover, which fill just their share of the mix", n, len(favorites))
		}
		tracks, err := e.st.GetTracks(ctx, ids, e.u.ID)
		if err != nil {
			t.Fatal(err)
		}
		for artist, n := range artistsOf(tracks) {
			if n > 2 {
				t.Fatalf("%d songs by %s", n, artist)
			}
		}
		e.now = e.now.Add(24 * time.Hour)
	}
}

// A new user with no plays still gets a mix; an empty library gives an empty one.
func TestDailyMixColdStart(t *testing.T) {
	e := newEnv(t, library)
	mix, err := e.svc.Daily(ctx, e.u.ID, nil)
	if err != nil || len(mix.Tracks) != 26 { // the whole library
		t.Fatalf("new user: %d songs, err %v", len(mix.Tracks), err)
	}
	if by := artistsOf(mix.Tracks); len(by) != 6 {
		t.Fatalf("artists %v", by)
	}

	empty := newEnv(t, nil)
	mix, err = empty.svc.Daily(ctx, empty.u.ID, nil)
	if err != nil || mix.Tracks == nil || len(mix.Tracks) != 0 {
		t.Fatalf("empty library: %+v %v", mix, err)
	}
}

// The weekly mix stays the same from Monday to Sunday of the viewer's time zone, changes on
// Monday, and keeps last week's plays out while the library has other songs.
func TestWeeklyMix(t *testing.T) {
	big := map[string]struct {
		genre string
		songs int
	}{}
	for name, a := range library {
		big[name] = struct {
			genre string
			songs int
		}{a.genre, 12} // 72 songs: more than a mix holds
	}
	e := newEnv(t, big) // Thursday 2026-10-01
	day := 24 * time.Hour
	for range 3 {
		e.play("Alpha 1", 60*day) // a favorite not heard for two months
	}
	e.play("Alpha 2", 2*day)
	e.play("Delta 1", 2*day)

	first, err := e.svc.Weekly(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if first.Week != "2026-09-28" || len(first.Tracks) != WeeklySize {
		t.Fatalf("first mix of week %s with %d songs", first.Week, len(first.Tracks))
	}
	ids := trackIDs(first.Tracks)
	if !slices.Contains(ids, e.ids["Alpha 1"]) {
		t.Fatal("the favorite to rediscover is missing")
	}
	if slices.Contains(ids, e.ids["Alpha 2"]) || slices.Contains(ids, e.ids["Delta 1"]) {
		t.Fatal("a song played two days ago is in the mix")
	}
	if by := artistsOf(first.Tracks); len(by) != 6 {
		t.Fatalf("artists %v", by)
	}

	e.now = time.Date(2026, 10, 4, 20, 0, 0, 0, time.UTC) // Sunday evening
	again, err := e.svc.Weekly(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if again.Week != first.Week || again.CreatedAt != first.CreatedAt || !slices.Equal(trackIDs(again.Tracks), ids) {
		t.Fatal("the mix changed during the week")
	}

	// Asia/Tokyo is already on Monday.
	tokyo := time.FixedZone("UTC+9", 9*60*60)
	next, err := e.svc.Weekly(ctx, e.u.ID, tokyo)
	if err != nil || next.Week != "2026-10-05" || next.CreatedAt == first.CreatedAt {
		t.Fatalf("next week's mix %+v %v", next, err)
	}
}

// The home page's song shelves: the songs on repeat, favorites to rediscover, and quick picks
// that repeat neither. A new user only gets quick picks.
func TestSongPicks(t *testing.T) {
	e := newEnv(t, library)
	day := 24 * time.Hour
	for _, ago := range []time.Duration{2, 3, 4} {
		e.play("Alpha 1", ago*day)
	}
	e.play("Beta 1", 5*day)
	e.play("Beta 1", 6*day)
	e.play("Gamma 1", 3*day) // once: not on repeat
	e.play("Delta 1", 60*day)
	e.play("Delta 1", 61*day)

	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := trackTitles(picks.OnRepeat); !slices.Equal(got, []string{"Alpha 1", "Beta 1"}) {
		t.Fatalf("on repeat %v", got)
	}
	if got := trackTitles(picks.Rediscover); !slices.Equal(got, []string{"Delta 1"}) {
		t.Fatalf("rediscover %v", got)
	}
	if len(picks.Quick) != PicksSize {
		t.Fatalf("quick picks: %d songs", len(picks.Quick))
	}
	for _, title := range trackTitles(picks.Quick) {
		if title == "Alpha 1" || title == "Beta 1" || title == "Delta 1" {
			t.Fatalf("quick picks repeat %s from another shelf", title)
		}
	}

	fresh := newEnv(t, library)
	picks, err = fresh.svc.Picks(ctx, fresh.u.ID)
	if err != nil || len(picks.Quick) != PicksSize || picks.OnRepeat == nil || len(picks.OnRepeat) != 0 ||
		picks.Rediscover == nil || len(picks.Rediscover) != 0 {
		t.Fatalf("new user: %+v %v", picks, err)
	}
}

// Rediscover puts the favorites the user likes most and has not heard for longest first: a
// starred five-star song before one only played twice long ago, and that before one played
// twice a month ago; a two-star rating pushes a favorite back.
func TestRediscoverRanking(t *testing.T) {
	e := newEnv(t, library)
	day := 24 * time.Hour
	for _, ago := range []time.Duration{60, 61, 62} {
		e.play("Alpha 1", ago*day)
	}
	if err := e.st.SetStarred(ctx, e.u.ID, "track", []string{e.ids["Alpha 1"]}, true); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRating(ctx, e.u.ID, "track", e.ids["Alpha 1"], 5); err != nil {
		t.Fatal(err)
	}
	e.play("Beta 1", 200*day)
	e.play("Beta 1", 201*day)
	e.play("Gamma 1", 31*day)
	e.play("Gamma 1", 32*day)
	e.play("Delta 1", 100*day)
	e.play("Delta 1", 101*day)
	if err := e.st.SetRating(ctx, e.u.ID, "track", e.ids["Delta 1"], 2); err != nil {
		t.Fatal(err)
	}
	e.play("Zeta 1", 10*day) // heard recently: not offered
	e.play("Zeta 1", 11*day)

	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := trackTitles(picks.Rediscover); !slices.Equal(got, []string{"Alpha 1", "Beta 1", "Gamma 1", "Delta 1"}) {
		t.Fatalf("rediscover %v", got)
	}
}

// Try new picks never played songs, one per artist, from artists and genres the user rarely
// hears, each with its reason; it leaves out what the user plays most, artists they rated
// low and untagged songs, and stays empty until the user has played enough to tell.
func TestTryNew(t *testing.T) {
	e := newEnv(t, library)
	untagged := model.Track{ID: util.NewID(), LibraryID: 1, Path: "loose/track01.flac", Mtime: 1000, Title: "track01",
		Artist: "[Unknown Artist]", AlbumArtist: "[Unknown Artist]", Album: "[Unknown Album]",
		ArtistID: util.ArtistID("[Unknown Artist]"), AlbumArtistID: util.ArtistID("[Unknown Artist]"),
		AlbumID: util.AlbumID("[Unknown Artist]", "[Unknown Album]"), Duration: 180}
	if err := e.st.UpsertTracks(ctx, []model.Track{untagged}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}

	for i := range 19 {
		e.play(fmt.Sprintf("Alpha %d", i%3+1), time.Duration(i+1)*time.Hour)
	}
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil || picks.TryNew == nil || len(picks.TryNew) != 0 || len(picks.Reasons) != 0 {
		t.Fatalf("19 plays: %+v %v", picks, err)
	}

	e.play("Beta 1", 20*time.Hour) // Beta: heard once
	if err := e.st.SetRating(ctx, e.u.ID, "track", e.ids["Gamma 4"], 1); err != nil {
		t.Fatal(err)
	}
	picks, err = e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]PickReason{
		"Beta":    {Kind: ReasonRareArtist},
		"Delta":   {Kind: ReasonNewGenre, Name: "Jazz"},
		"Epsilon": {Kind: ReasonNewGenre, Name: "Jazz"},
		"Zeta":    {Kind: ReasonNewGenre, Name: "Folk"},
	}
	if len(picks.TryNew) != len(want) || len(picks.Reasons) != len(want) {
		t.Fatalf("try new %v, reasons %v", trackTitles(picks.TryNew), picks.Reasons)
	}
	for _, tr := range picks.TryNew {
		if tr.PlayCount > 0 || tr.ID == e.ids["Beta 1"] {
			t.Fatalf("try new picked the played %s", tr.Title)
		}
		if got := picks.Reasons[tr.ID]; got != want[tr.Artist] {
			t.Fatalf("%s: reason %+v, want %+v", tr.Title, got, want[tr.Artist])
		}
	}
	for _, tr := range picks.Quick {
		if _, ok := picks.Reasons[tr.ID]; ok {
			t.Fatalf("quick picks repeat %s from try new", tr.Title)
		}
	}
}

// addTracks indexes n extra songs titled "<prefix> <i>" in folder dir, each by its own artist
// "<prefix> Artist <i>" (or artist when set) under albumArtist, in genre.
func (e *env) addTracks(dir, prefix, artist, albumArtist, genre string, n int) {
	e.t.Helper()
	var tracks []model.Track
	for i := 1; i <= n; i++ {
		title := fmt.Sprintf("%s %d", prefix, i)
		a := artist
		if a == "" {
			a = fmt.Sprintf("%s Artist %d", prefix, i)
		}
		tr := model.Track{ID: util.NewID(), LibraryID: 1, Path: dir + "/" + title + ".flac", Mtime: 1000, Title: title,
			Artist: a, AlbumArtist: albumArtist, Album: prefix, ArtistID: util.ArtistID(a),
			AlbumArtistID: util.ArtistID(albumArtist), AlbumID: util.AlbumID(albumArtist, prefix), Genre: genre, Duration: 180}
		tracks = append(tracks, tr)
		e.ids[title] = tr.ID
	}
	if err := e.st.UpsertTracks(ctx, tracks); err != nil {
		e.t.Fatal(err)
	}
	if err := e.st.RefreshAll(ctx); err != nil {
		e.t.Fatal(err)
	}
}

// The novelty scale is the user's most played track artist: plays of a compilation, which
// all go to one album artist, and of untagged songs never make the artist the user plays
// most look rarely heard, so Try new never offers that artist's other songs.
func TestTryNewArtistScale(t *testing.T) {
	for _, tc := range []struct {
		name, artist, albumArtist string
	}{
		{"compilation", "", "Various Artists"},
		{"untagged", "[Unknown Artist]", "[Unknown Artist]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, library)
			e.addTracks("other", "Other", tc.artist, tc.albumArtist, "Pop", 10)
			for i := range 12 {
				e.play(fmt.Sprintf("Alpha %d", i%3+1), time.Duration(i+1)*time.Hour)
			}
			for i := range 100 {
				e.play(fmt.Sprintf("Other %d", i%10+1), time.Duration(i+20)*time.Hour)
			}
			picks, err := e.svc.Picks(ctx, e.u.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(picks.TryNew) == 0 {
				t.Fatal("try new is empty")
			}
			for _, tr := range picks.TryNew {
				if tr.Artist == "Alpha" {
					t.Fatalf("try new offers %s, by the artist the user plays most (picks %v)", tr.Title, trackTitles(picks.TryNew))
				}
			}
		})
	}
}

// Plays of program episodes are not music listening: a user who only listens to programs
// has no Try new songs, rather than random music offered as a new genre.
func TestTryNewIgnoresPrograms(t *testing.T) {
	e := newEnv(t, library)
	e.addTracks("Shows/Example Show", "Episode", "Host", "Host", "Podcast", 5)
	if err := e.st.AddProgramFolder(ctx, 1, "Shows"); err != nil {
		t.Fatal(err)
	}
	for i := range 30 {
		e.play(fmt.Sprintf("Episode %d", i%5+1), time.Duration(i+1)*time.Hour)
	}
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil || picks.TryNew == nil || len(picks.TryNew) != 0 || len(picks.Reasons) != 0 {
		t.Fatalf("program-only listening: try new %v, reasons %v, %v", trackTitles(picks.TryNew), picks.Reasons, err)
	}
}

// Another user's plays never change what the user has heard: with them alone, the user still
// has too few plays for Try new.
func TestTryNewOwnPlaysOnly(t *testing.T) {
	e := newEnv(t, library)
	other := &model.User{Username: "other", PasswordEnc: "synthetic"}
	if err := e.st.CreateUser(ctx, other); err != nil {
		t.Fatal(err)
	}
	for i := range 30 {
		if err := e.st.RecordPlay(ctx, other.ID, e.ids[fmt.Sprintf("Alpha %d", i%3+1)], e.now.Add(-time.Duration(i+1)*time.Hour).UnixMilli(), "web", ""); err != nil {
			t.Fatal(err)
		}
	}
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil || len(picks.TryNew) != 0 {
		t.Fatalf("another user's plays: try new %v, %v", trackTitles(picks.TryNew), err)
	}
}

func trackTitles(ts []model.Track) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Title
	}
	return out
}

// A stored mix whose songs are mostly gone is made again, once: a device that read the old
// mix cannot replace the new one.
func TestStoredMixesHeal(t *testing.T) {
	big := map[string]struct {
		genre string
		songs int
	}{}
	for name, a := range library {
		big[name] = struct {
			genre string
			songs int
		}{a.genre, 12} // 72 songs
	}
	e := newEnv(t, big)
	daily, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	weekly, err := e.svc.Weekly(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	// Half the songs gone: the daily mix stays.
	gone := trackIDs(daily.Tracks)[:DailySize/2]
	if err := e.st.MarkTracksMissing(ctx, gone, true); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(time.Hour)
	if again, _ := e.svc.Daily(ctx, e.u.ID, time.UTC); again.CreatedAt != daily.CreatedAt {
		t.Fatal("a daily mix with half its songs left was made again")
	}
	// More than half gone: both are made again from what is left.
	gone = append(trackIDs(daily.Tracks)[:DailySize/2+1], trackIDs(weekly.Tracks)[:WeeklySize/2+1]...)
	if err := e.st.MarkTracksMissing(ctx, gone, true); err != nil {
		t.Fatal(err)
	}
	healed, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if healed.Date != daily.Date || healed.CreatedAt == daily.CreatedAt || len(healed.Tracks) != DailySize {
		t.Fatalf("healed daily mix %s %d with %d songs", healed.Date, healed.CreatedAt, len(healed.Tracks))
	}
	for _, tr := range healed.Tracks {
		if slices.Contains(gone, tr.ID) {
			t.Fatalf("a gone song in the new mix: %s", tr.ID)
		}
	}
	healedWeek, err := e.svc.Weekly(ctx, e.u.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if healedWeek.Week != weekly.Week || healedWeek.CreatedAt == weekly.CreatedAt || len(healedWeek.Tracks) < WeeklySize/2 {
		t.Fatalf("healed weekly mix %s %d with %d songs", healedWeek.Week, healedWeek.CreatedAt, len(healedWeek.Tracks))
	}
	// A replacement based on the old mix loses to the one already made.
	row, err := e.st.ReplaceDailyMix(ctx, e.u.ID, store.DailyMixRow{Day: daily.Date, TrackIDs: []string{"stale"}, CreatedAt: e.now.UnixMilli() + 1},
		daily.CreatedAt)
	if err != nil || row.CreatedAt != healed.CreatedAt || !slices.Equal(row.TrackIDs, trackIDs(healed.Tracks)) {
		t.Fatalf("stale replace = %+v, %v", row, err)
	}
	if again, _ := e.svc.Daily(ctx, e.u.ID, time.UTC); again.CreatedAt != healed.CreatedAt {
		t.Fatal("the healed mix changed again")
	}
}

// A read-only server (demo mode) keeps its mixes in memory: they stay the same during the
// day and heal like stored ones, and nothing is written to the database.
func TestMixesInMemory(t *testing.T) {
	big := map[string]struct {
		genre string
		songs int
	}{}
	for name, a := range library {
		big[name] = struct {
			genre string
			songs int
		}{a.genre, 12}
	}
	e := newEnv(t, big)
	e.svc.KeepMixesInMemory()
	daily, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil || len(daily.Tracks) != DailySize {
		t.Fatalf("daily mix %+v %v", daily, err)
	}
	weekly, err := e.svc.Weekly(ctx, e.u.ID, time.UTC)
	if err != nil || len(weekly.Tracks) != WeeklySize {
		t.Fatalf("weekly mix %+v %v", weekly, err)
	}
	e.now = e.now.Add(time.Hour)
	if again, _ := e.svc.Daily(ctx, e.u.ID, time.UTC); again.CreatedAt != daily.CreatedAt ||
		!slices.Equal(trackIDs(again.Tracks), trackIDs(daily.Tracks)) {
		t.Fatal("the in-memory daily mix changed during the day")
	}
	if err := e.st.MarkTracksMissing(ctx, trackIDs(daily.Tracks)[:DailySize/2+1], true); err != nil {
		t.Fatal(err)
	}
	healed, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil || healed.CreatedAt == daily.CreatedAt || len(healed.Tracks) != DailySize {
		t.Fatalf("healed in-memory mix %+v %v", healed, err)
	}
	for _, table := range []string{"daily_mixes", "weekly_mixes"} {
		var n int
		if err := e.st.DB().R.GetContext(ctx, &n, `SELECT COUNT(*) FROM `+table); err != nil || n != 0 {
			t.Fatalf("%s rows = %d, %v", table, n, err)
		}
	}
}
