package recommend

import (
	"math"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// skip records a skip straight in the database: the test's clock is fixed, and RecordSkip
// prunes by the real one.
func (e *env) skip(title string, ago time.Duration) {
	e.t.Helper()
	if _, err := e.st.DB().W.ExecContext(ctx, `INSERT INTO track_skips (user_id, track_id, skipped_at) VALUES (?, ?, ?)`,
		e.u.ID, e.ids[title], e.now.Add(-ago).UnixMilli()); err != nil {
		e.t.Fatal(err)
	}
}

// One skip costs a song less than a rating of two stars, more skips cost more up to a limit
// below the penalty of a recent play, and all of it fades. A play after the skips makes up
// for them, one before does not.
func TestSkipPenalties(t *testing.T) {
	e := newEnv(t, library)
	e.skip("Alpha 1", time.Hour)
	for i := range 3 {
		e.skip("Alpha 2", time.Duration(i+1)*time.Hour)
	}
	e.skip("Alpha 3", 30*day)
	for range 40 {
		e.skip("Alpha 4", time.Hour)
	}
	e.skip("Beta 1", 2*day)
	e.play("Beta 1", day)
	e.play("Beta 2", 2*day)
	e.skip("Beta 2", day)
	taste, err := e.svc.taste(ctx, e.u.ID, e.now)
	if err != nil {
		t.Fatal(err)
	}
	near := func(title string, want float64) {
		t.Helper()
		if got := taste.skipPenalty(e.ids[title]); math.Abs(got-want) > 0.003 {
			t.Errorf("%s loses %.3f, want %.3f", title, got, want)
		}
	}
	near("Alpha 1", 0.1)
	near("Alpha 2", 0.3)
	near("Alpha 3", 0.05)
	near("Alpha 4", 0.5)
	near("Beta 1", 0)
	near("Beta 2", 0.098)
	if skipCost >= 0.15 {
		t.Error("one skip costs as much as a rating of two stars")
	}
	if skipCostMax >= dailyPlan.offered[0] || skipCostMax >= 1 {
		t.Error("skips outweigh a song played or offered yesterday")
	}
}

// Skipped songs come after songs like them that were not, in a mix and in Rediscover, but a
// library with nothing else still offers them.
func TestSkippedSongsComeLater(t *testing.T) {
	e := newEnv(t, library)
	for _, title := range []string{"Beta 1", "Beta 2", "Gamma 1", "Gamma 2"} {
		e.skip(title, time.Hour)
	}
	mix, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 6})
	if err != nil || len(mix) != 6 {
		t.Fatalf("mix %v %v", trackTitles(mix), err)
	}
	for _, tr := range mix {
		if tr.Title == "Beta 1" || tr.Title == "Beta 2" || tr.Title == "Gamma 1" || tr.Title == "Gamma 2" {
			t.Errorf("the mix %v picked %s, skipped an hour ago, over the artist's other songs", trackTitles(mix), tr.Title)
		}
	}
	if mix, err = e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 25}); err != nil || len(mix) != 25 {
		t.Fatalf("a mix of the whole library has %d songs, want 25, %v", len(mix), err)
	}

	for _, title := range []string{"Delta 1", "Delta 2", "Delta 3"} {
		e.play(title, 60*day)
		e.play(title, 61*day)
	}
	e.skip("Delta 2", time.Hour)
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil || len(picks.Rediscover) != 3 {
		t.Fatalf("rediscover %v %v", trackTitles(picks.Rediscover), err)
	}
	if last := picks.Rediscover[2].Title; last != "Delta 2" {
		t.Errorf("rediscover %v, want the skipped Delta 2 last", trackTitles(picks.Rediscover))
	}
}

func (e *env) rate(itemType, id string, stars int) {
	e.t.Helper()
	if err := e.st.SetRating(ctx, e.u.ID, itemType, id, stars); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) star(itemType string, ids ...string) {
	e.t.Helper()
	if err := e.st.SetStarred(ctx, e.u.ID, itemType, ids, true); err != nil {
		e.t.Fatal(err)
	}
}

// Likes and dislikes of an artist's songs offset each other, together with what the user says
// about the artist. One song rated one star is enough to dislike an artist nothing else
// speaks for; one rated two stars, or one among several liked songs, is not.
func TestArtistLiking(t *testing.T) {
	for _, tc := range []struct {
		name     string
		do       func(e *env)
		net      float64
		dislikes bool
	}{
		{"nothing", func(*env) {}, 0, false},
		{"one song rated one star", func(e *env) { e.rate("track", e.ids["Alpha 1"], 1) }, -2, true},
		{"rated one star after playing it", func(e *env) {
			e.play("Alpha 1", day)
			e.play("Alpha 1", 2*day)
			e.rate("track", e.ids["Alpha 1"], 1)
		}, -2, true},
		{"one song rated two stars", func(e *env) { e.rate("track", e.ids["Alpha 1"], 2) }, -1, false},
		{"two songs rated two stars", func(e *env) {
			e.rate("track", e.ids["Alpha 1"], 2)
			e.rate("track", e.ids["Alpha 2"], 2)
		}, -2, true},
		{"three starred songs and one rated one star", func(e *env) {
			e.star("track", e.ids["Alpha 1"], e.ids["Alpha 2"], e.ids["Alpha 3"])
			e.rate("track", e.ids["Alpha 4"], 1)
		}, 1, false},
		{"often played, one song rated one star", func(e *env) {
			for i := range 20 {
				e.play("Alpha 2", time.Duration(i+1)*day)
			}
			e.rate("track", e.ids["Alpha 1"], 1)
		}, -1.1, false},
		{"rated three stars", func(e *env) { e.rate("track", e.ids["Alpha 1"], 3) }, 0, false},
		{"rated four and five stars", func(e *env) {
			e.rate("track", e.ids["Alpha 1"], 4)
			e.rate("track", e.ids["Alpha 2"], 5)
		}, 1.5, false},
		{"one skip", func(e *env) { e.skip("Alpha 1", 0) }, -0.2, false},
		{"one song skipped all the time", func(e *env) {
			for range 30 {
				e.skip("Alpha 1", 0)
			}
		}, -1, false},
		{"many songs skipped", func(e *env) {
			for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
				e.skip("Alpha "+n, 0)
				e.skip("Alpha "+n, 0)
			}
		}, -2.4, true},
		{"the artist starred", func(e *env) { e.star("artist", util.ArtistID("Alpha")) }, 3, false},
		{"the artist rated two stars despite a starred song", func(e *env) {
			e.star("track", e.ids["Alpha 1"])
			e.rate("artist", util.ArtistID("Alpha"), 2)
		}, -2, true},
	} {
		e := newEnv(t, library)
		tc.do(e)
		taste, err := e.svc.taste(ctx, e.u.ID, e.now)
		if err != nil {
			t.Fatal(err)
		}
		alpha := util.ArtistID("Alpha")
		if got := taste.artists[alpha]; math.Abs(got-tc.net) > 0.01 || taste.dislikes(alpha) != tc.dislikes {
			t.Errorf("%s: net %.2f, disliked %v, want %.2f, %v", tc.name, got, taste.dislikes(alpha), tc.net, tc.dislikes)
		}
		if b := taste.artistBonus(alpha); b > likedMax || b < -dislikedMax || b*tc.net < 0 || (tc.net == 0) != (b == 0) {
			t.Errorf("%s: a net liking of %.2f changes the score by %.3f", tc.name, tc.net, b)
		}
		if b := taste.artistBonus(util.ArtistID("Beta")); b != 0 {
			t.Errorf("%s: another artist's score changes by %.3f", tc.name, b)
		}
	}
	if yesterday, oldest := dailyPlan.offered[0], dailyPlan.offered[len(dailyPlan.offered)-1]; likedMax >= oldest || likedMax >= 0.25 || dislikedMax >= yesterday {
		t.Error("liking an artist outweighs a recent play or a mix of the last days")
	}
}

// A song counts for all of its artists, a part each; songs without an artist tag say nothing,
// and neither does another user.
func TestArtistLikingShared(t *testing.T) {
	e := newEnv(t, library)
	add := func(title, artist string) {
		t.Helper()
		tr := model.Track{ID: util.NewID(), LibraryID: 1, Path: "more/" + title + ".flac", Mtime: 1000, Title: title, Artist: artist,
			AlbumArtist: artist, Album: title, ArtistID: util.ArtistID(artist), AlbumArtistID: util.ArtistID(artist),
			AlbumID: util.AlbumID(artist, title), Duration: 180}
		if artist == "Alpha, Beta" {
			tr.ArtistID = util.ArtistID("Alpha")
			tr.Artists = []model.ArtistRef{{ID: util.ArtistID("Alpha"), Name: "Alpha"}, {ID: util.ArtistID("Beta"), Name: "Beta"}}
		}
		if err := e.st.UpsertTracks(ctx, []model.Track{tr}); err != nil {
			t.Fatal(err)
		}
		e.ids[title] = tr.ID
	}
	add("Duet", "Alpha, Beta")
	add("track01", "[Unknown Artist]")
	e.rate("track", e.ids["Duet"], 1)
	e.rate("track", e.ids["track01"], 1)
	e.skip("Duet", 0)
	other := &model.User{Username: "other", PasswordEnc: "synthetic"}
	if err := e.st.CreateUser(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRating(ctx, other.ID, "track", e.ids["Gamma 1"], 1); err != nil {
		t.Fatal(err)
	}
	taste, err := e.svc.taste(ctx, e.u.ID, e.now)
	if err != nil {
		t.Fatal(err)
	}
	for artist, want := range map[string]float64{"Alpha": -1.1, "Beta": -1.1, "Gamma": 0, "[Unknown Artist]": 0} {
		if got := taste.artists[util.ArtistID(artist)]; math.Abs(got-want) > 0.01 {
			t.Errorf("net liking of %s %.2f, want %.2f", artist, got, want)
		}
	}
}

// In a mix, songs of an artist the user dislikes come after the others and those of a liked
// artist before them, but never songs played lately or offered by the last days' mixes.
func TestMixFollowsArtistLiking(t *testing.T) {
	e := newEnv(t, library)
	e.rate("track", e.ids["Beta 1"], 1)
	e.rate("track", e.ids["Beta 2"], 2)
	e.star("track", e.ids["Gamma 1"], e.ids["Gamma 2"])
	e.play("Gamma 3", time.Hour)

	mix, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Exclude: []string{e.ids["Gamma 1"], e.ids["Gamma 2"]}, Limit: 14})
	if err != nil || len(mix) != 14 {
		t.Fatalf("mix %v %v", trackTitles(mix), err)
	}
	titles := trackTitles(mix)
	for _, tr := range mix {
		if tr.Title == "Beta 1" {
			t.Fatalf("the mix %v has a song rated one star", titles)
		}
	}
	p := newPicker(e.svc, e.now, nil)
	if err := p.load(ctx, e.u.ID, []source{{weight: 0.8, q: store.CandidateQuery{}}}); err != nil {
		t.Fatal(err)
	}
	score := func(title string) float64 { return p.cands[e.ids[title]].score }
	if !(score("Gamma 4") > score("Delta 1") && score("Delta 1") > score("Beta 3")) {
		t.Errorf("scores: liked artist %.2f, unknown %.2f, disliked %.2f", score("Gamma 4"), score("Delta 1"), score("Beta 3"))
	}
	if score("Gamma 3") >= score("Beta 3") {
		t.Errorf("a song of a liked artist played an hour ago scores %.2f, a disliked artist's %.2f", score("Gamma 3"), score("Beta 3"))
	}

	p.offered = map[string]float64{e.ids["Gamma 4"]: 0.2}
	c := p.cands[e.ids["Gamma 4"]].Candidate
	if got, neutral := p.score(c, 0.8), p.score(p.cands[e.ids["Delta 1"]].Candidate, 0.8); got >= neutral {
		t.Errorf("a liked artist's song offered four days ago scores %.2f, a new one of an unknown artist %.2f", got, neutral)
	}
}

// Try new leaves an artist out only when the user dislikes them on the whole.
func TestTryNewWeighsLikesAndDislikes(t *testing.T) {
	e := newEnv(t, library)
	for i := range 20 {
		e.play([]string{"Alpha 1", "Alpha 2"}[i%2], time.Duration(i+1)*time.Hour)
	}
	e.rate("track", e.ids["Beta 1"], 2) // mild, and nothing else known
	e.star("track", e.ids["Gamma 1"], e.ids["Gamma 2"])
	e.rate("track", e.ids["Gamma 3"], 1) // one bad song of a liked artist
	e.rate("track", e.ids["Delta 1"], 1) // all that is known of the artist
	e.rate("artist", util.ArtistID("Epsilon"), 1)
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := artistsOf(picks.TryNew)
	for artist, want := range map[string]int{"Beta": 1, "Gamma": 1, "Zeta": 1, "Delta": 0, "Epsilon": 0} {
		if got[artist] != want {
			t.Errorf("try new has %d songs by %s, want %d", got[artist], artist, want)
		}
	}
	for _, tr := range picks.TryNew {
		if tr.Title == "Gamma 3" {
			t.Error("try new picked a song rated one star")
		}
	}
}
