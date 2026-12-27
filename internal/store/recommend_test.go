package store_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// Similar artists share genres with any of the given artists and are never one of them.
func TestSimilarArtistIDs(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "A1", artist: "Alpha", album: "A", genre: "Rock; Pop"},
		trk{path: "b/1.flac", title: "B1", artist: "Beta", album: "B", genre: "Jazz"},
		trk{path: "c/1.flac", title: "C1", artist: "Gamma", album: "C", genre: "Rock; Pop"},
		trk{path: "d/1.flac", title: "D1", artist: "Delta", album: "D", genre: "Pop"},
		trk{path: "e/1.flac", title: "E1", artist: "Epsilon", album: "E", genre: "Jazz"},
		trk{path: "f/1.flac", title: "F1", artist: "Phi", album: "F", genre: "Folk"},
	)
	alpha, beta := util.ArtistID("Alpha"), util.ArtistID("Beta")

	got, err := s.SimilarArtistIDs(ctx, []string{alpha}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{util.ArtistID("Gamma"), util.ArtistID("Delta")}; !slices.Equal(got, want) {
		t.Fatalf("similar to Alpha %v, want Gamma (2 genres) then Delta (1)", got)
	}
	got, err = s.SimilarArtistIDs(ctx, []string{alpha, beta, ""}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || slices.Contains(got, alpha) || slices.Contains(got, beta) || slices.Contains(got, util.ArtistID("Phi")) {
		t.Fatalf("similar to Alpha and Beta %v", got)
	}
	if got, err := s.SimilarArtistIDs(ctx, nil, 10); err != nil || len(got) != 0 {
		t.Fatalf("no artists: %v %v", got, err)
	}
}

// A shared genre counts by how rare it is among the artists the user can see, and an artist
// with many songs is not more similar for it. A library with nothing but a common genre still
// gives similar artists, in the same order every time.
func TestSimilarArtistIDsWeighsGenres(t *testing.T) {
	s := newStore(t)
	lib, other := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	songs := func(artist, genre string, n int) []trk {
		out := make([]trk, n)
		for i := range out {
			out[i] = trk{path: fmt.Sprintf("%s/%s %d.flac", artist, genre, i), title: fmt.Sprintf("%s %s %d", artist, genre, i),
				artist: artist, album: artist, genre: genre}
		}
		return out
	}
	var xs []trk
	xs = append(xs, songs("Seed", "Pop", 3)...)
	xs = append(xs, songs("Seed", "Shoegaze", 1)...)
	xs = append(xs, songs("Prolific", "Pop", 40)...)
	xs = append(xs, songs("Kindred", "Shoegaze", 1)...)
	xs = append(xs, songs("Dabbler", "Shoegaze", 1)...)
	xs = append(xs, songs("Dabbler", "Metal", 30)...)
	for i := range 12 {
		xs = append(xs, songs(fmt.Sprintf("Pop Act %d", i), "Pop", 1+i%3)...)
	}
	upsert(t, s, lib.ID, xs...)
	// In the other library Shoegaze is what everybody plays and Pop is rare.
	xs = nil
	for i := range 80 {
		xs = append(xs, songs(fmt.Sprintf("Gazer %d", i), "Shoegaze", 1)...)
	}
	upsert(t, s, other.ID, xs...)

	similar := func(ctx context.Context, artist string) []string {
		t.Helper()
		got, err := s.SimilarArtistIDs(ctx, []string{util.ArtistID(artist)}, 100)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	at := func(ids []string, artist string) int { return slices.Index(ids, util.ArtistID(artist)) }

	scoped := store.WithLibraryScope(ctx, []int64{lib.ID})
	got := similar(scoped, "Seed")
	if len(got) != 15 || at(got, "Kindred") != 0 {
		t.Fatalf("similar to Seed: %d artists, Kindred (the rare genre) at %d, want 15 and first", len(got), at(got, "Kindred"))
	}
	if d := at(got, "Dabbler"); d < 1 {
		t.Fatalf("Dabbler (one song of 31 in the rare genre) at %d, want behind Kindred", d)
	}
	if !slices.Equal(got, similar(scoped, "Seed")) {
		t.Fatal("the order changes between calls")
	}
	// Of the artists with Pop only, the one with the most songs is no better than the others.
	ahead := 0
	for i := range 12 {
		act := fmt.Sprintf("Pop Act %d", i)
		order := similar(scoped, act)
		if len(order) != 13 || at(order, "Seed") != 12 {
			t.Fatalf("similar to %s: %d artists, Seed at %d, want 13 and last (a quarter of its songs aren't Pop)", act, len(order), at(order, "Seed"))
		}
		if at(order, "Prolific") == 0 {
			ahead++
		}
	}
	if ahead > 6 {
		t.Fatalf("the artist with the most songs leads for %d of 12 artists", ahead)
	}
	// How common a genre is depends on what the user sees.
	if got := similar(ctx, "Seed"); at(got, "Kindred") == 0 || at(got, "Prolific") > at(got, "Kindred") {
		t.Fatalf("with both libraries Prolific is at %d and Kindred at %d, want Pop ahead of Shoegaze", at(got, "Prolific"), at(got, "Kindred"))
	}
}

// Candidates carry the user's own signals and honour the filters; missing tracks never show.
func TestRecommendCandidates(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "A1", artist: "Alpha", album: "A", genre: "Rock"},
		trk{path: "a/2.flac", title: "A2", artist: "Alpha", album: "A", genre: "Rock"},
		trk{path: "b/1.flac", title: "B1", artist: "Beta", album: "B", genre: "Jazz"},
		trk{path: "c/1.flac", title: "C1", artist: "Gamma", album: "C", genre: "Folk"},
		trk{path: "c/2.flac", title: "C2", artist: "Gamma", album: "C", genre: "Folk"},
	)
	u, other := listener(t, s, "u"), listener(t, s, "other")
	play(t, s, u.ID, ts[0].ID, 1000, "web")
	play(t, s, u.ID, ts[0].ID, 2000, "web")
	play(t, s, u.ID, ts[2].ID, 9000, "web")
	play(t, s, other.ID, ts[3].ID, 1000, "web")
	if err := s.SetStarred(ctx, u.ID, "track", []string{ts[3].ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRating(ctx, u.ID, "track", ts[1].ID, 4); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkTracksMissing(ctx, []string{ts[4].ID}, true); err != nil {
		t.Fatal(err)
	}

	cands := func(q store.CandidateQuery) map[string]store.Candidate {
		t.Helper()
		cs, err := s.RecommendCandidates(ctx, u.ID, q)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]store.Candidate{}
		for _, c := range cs {
			out[c.ID] = c
		}
		return out
	}
	all := cands(store.CandidateQuery{})
	if len(all) != 4 {
		t.Fatalf("whole library %d candidates, want 4 (the missing track left out)", len(all))
	}
	if c := all[ts[0].ID]; c.Plays != 2 || c.PlayedAt != 2000 || c.Starred || c.ArtistID != util.ArtistID("Alpha") {
		t.Fatalf("A1 signals %+v", c)
	}
	if c := all[ts[3].ID]; !c.Starred || c.Plays != 0 {
		t.Fatalf("C1 signals %+v (the other user's play must not count)", c)
	}
	if all[ts[1].ID].Rating != 4 {
		t.Fatalf("A2 rating %+v", all[ts[1].ID])
	}

	genres, err := s.TrackGenreIDs(ctx, []string{ts[2].ID})
	if err != nil || len(genres) != 1 {
		t.Fatalf("genres of B1 %v %v", genres, err)
	}
	byArtistOrGenre := cands(store.CandidateQuery{ArtistIDs: []string{util.ArtistID("Alpha")}, GenreIDs: genres})
	if len(byArtistOrGenre) != 3 || byArtistOrGenre[ts[3].ID].ID != "" {
		t.Fatalf("Alpha or Jazz: %v", byArtistOrGenre)
	}
	never := cands(store.CandidateQuery{Played: store.PlayedNever})
	if len(never) != 2 || never[ts[1].ID].ID == "" || never[ts[3].ID].ID == "" {
		t.Fatalf("never played: %v", never)
	}
	before := cands(store.CandidateQuery{Played: store.PlayedBefore, Before: 5000})
	if len(before) != 1 || before[ts[0].ID].ID == "" {
		t.Fatalf("played before 5000: %v", before)
	}
	favorites := cands(store.CandidateQuery{Favorites: true})
	if len(favorites) != 2 || favorites[ts[0].ID].ID == "" || favorites[ts[3].ID].ID == "" {
		t.Fatalf("favorites (starred or played twice): %v", favorites)
	}
	if len(cands(store.CandidateQuery{Limit: 2})) != 2 {
		t.Fatal("limit not applied")
	}
	if _, err := s.RecommendCandidates(ctx, u.ID, store.CandidateQuery{Played: "sometimes"}); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("unknown played filter: %v", err)
	}
}

// The first daily mix of a day wins; old mixes are pruned; users never share mixes.
func TestDailyMixes(t *testing.T) {
	s := newStore(t)
	u, other := listener(t, s, "u"), listener(t, s, "other")
	if _, err := s.GetDailyMix(ctx, u.ID, "2026-10-01"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("no mix yet: %v", err)
	}
	if _, err := s.SaveDailyMix(ctx, u.ID, store.DailyMixRow{Day: "2026-09-01", TrackIDs: []string{"old"}, CreatedAt: 100}, 0); err != nil {
		t.Fatal(err)
	}
	got, err := s.SaveDailyMix(ctx, u.ID, store.DailyMixRow{Day: "2026-10-01", TrackIDs: []string{"a", "b"}, CreatedAt: 5000}, 0)
	if err != nil || !slices.Equal(got.TrackIDs, []string{"a", "b"}) || got.CreatedAt != 5000 {
		t.Fatalf("saved %+v %v", got, err)
	}
	got, err = s.SaveDailyMix(ctx, u.ID, store.DailyMixRow{Day: "2026-10-01", TrackIDs: []string{"c"}, CreatedAt: 6000}, 1000)
	if err != nil || !slices.Equal(got.TrackIDs, []string{"a", "b"}) || got.CreatedAt != 5000 {
		t.Fatalf("second save of the day must keep the first: %+v %v", got, err)
	}
	if _, err := s.GetDailyMix(ctx, u.ID, "2026-09-01"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("old mix not pruned: %v", err)
	}
	if _, err := s.GetDailyMix(ctx, other.ID, "2026-10-01"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another user's mix: %v", err)
	}
	empty, err := s.SaveDailyMix(ctx, other.ID, store.DailyMixRow{Day: "2026-10-01", CreatedAt: 5000}, 0)
	if err != nil || empty.TrackIDs == nil || len(empty.TrackIDs) != 0 {
		t.Fatalf("empty mix %+v %v", empty, err)
	}
}

// Weekly mixes follow the same rules as daily ones and are stored apart from them.
func TestWeeklyMixes(t *testing.T) {
	s := newStore(t)
	u, other := listener(t, s, "u"), listener(t, s, "other")
	if _, err := s.GetWeeklyMix(ctx, u.ID, "2026-09-28"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("no mix yet: %v", err)
	}
	if _, err := s.SaveWeeklyMix(ctx, u.ID, store.WeeklyMixRow{Week: "2026-06-29", TrackIDs: []string{"old"}, CreatedAt: 100}, 0); err != nil {
		t.Fatal(err)
	}
	got, err := s.SaveWeeklyMix(ctx, u.ID, store.WeeklyMixRow{Week: "2026-09-28", TrackIDs: []string{"a", "b"}, CreatedAt: 5000}, 0)
	if err != nil || got.Week != "2026-09-28" || !slices.Equal(got.TrackIDs, []string{"a", "b"}) || got.CreatedAt != 5000 {
		t.Fatalf("saved %+v %v", got, err)
	}
	got, err = s.SaveWeeklyMix(ctx, u.ID, store.WeeklyMixRow{Week: "2026-09-28", TrackIDs: []string{"c"}, CreatedAt: 6000}, 1000)
	if err != nil || !slices.Equal(got.TrackIDs, []string{"a", "b"}) || got.CreatedAt != 5000 {
		t.Fatalf("second save of the week must keep the first: %+v %v", got, err)
	}
	if _, err := s.GetWeeklyMix(ctx, u.ID, "2026-06-29"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("old mix not pruned: %v", err)
	}
	if _, err := s.GetWeeklyMix(ctx, other.ID, "2026-09-28"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another user's mix: %v", err)
	}
	if _, err := s.GetDailyMix(ctx, u.ID, "2026-09-28"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a weekly mix was stored as a daily one: %v", err)
	}
}

// Similar artists count only present tracks, and in a scoped context only readable ones.
func TestSimilarArtistIDsSkipsMissingAndHidden(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, a.ID,
		trk{path: "a/1.flac", title: "A1", artist: "Alpha", album: "A", genre: "Rock"},
		trk{path: "b/1.flac", title: "B1", artist: "Beta", album: "B", genre: "Rock"},
		trk{path: "b/2.flac", title: "B2", artist: "Beta", album: "B", genre: "Rock"},
		trk{path: "c/1.flac", title: "C1", artist: "Gamma", album: "C", genre: "Rock"},
	)
	upsert(t, s, b.ID, trk{path: "d/1.flac", title: "D1", artist: "Delta", album: "D", genre: "Rock"})
	if err := s.MarkTracksMissing(ctx, []string{ts[1].ID, ts[2].ID}, true); err != nil {
		t.Fatal(err)
	}
	alpha := util.ArtistID("Alpha")
	got, err := s.SimilarArtistIDs(ctx, []string{alpha}, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{util.ArtistID("Delta"), util.ArtistID("Gamma")}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("similar to Alpha %v, want Delta and Gamma (Beta's songs are missing)", got)
	}
	got, err = s.SimilarArtistIDs(store.WithLibraryScope(ctx, []int64{a.ID}), []string{alpha}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{util.ArtistID("Gamma")}) {
		t.Fatalf("similar to Alpha in library a %v, want only Gamma", got)
	}
}

// An artist's opinion adds up the user's own songs of the artist, a part of each when it has
// several artists, also while a song is missing. Plays of songs rated low say nothing good.
func TestArtistOpinions(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "A1", artist: "Alpha", album: "A"},
		trk{path: "a/2.flac", title: "A2", artist: "Alpha", album: "A"},
		trk{path: "a/3.flac", title: "A3", artist: "Alpha", album: "A"},
		trk{path: "c/1.flac", title: "C1", artist: "Gamma", album: "Hits", albumArtist: "Various"},
	)
	duet := trk{path: "d/1.flac", title: "Duet", artist: "Alpha & Beta", album: "D"}.build(lib.ID)
	duet.Artists = []model.ArtistRef{{ID: util.ArtistID("Alpha"), Name: "Alpha"}, {ID: util.ArtistID("Beta"), Name: "Beta"}}
	if err := s.UpsertTracks(ctx, []model.Track{duet}); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	u, other := listener(t, s, "u"), listener(t, s, "other")
	rate := func(userID, itemType, id string, stars int) {
		t.Helper()
		if err := s.SetRating(ctx, userID, itemType, id, stars); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3 {
		play(t, s, u.ID, ts[0].ID, int64(1000+i), "web")
		play(t, s, u.ID, ts[1].ID, int64(1000+i), "web")
	}
	play(t, s, u.ID, duet.ID, 5000, "web")
	rate(u.ID, "track", ts[1].ID, 1)
	rate(u.ID, "track", ts[2].ID, 5)
	rate(u.ID, "artist", util.ArtistID("Gamma"), 2)
	rate(other.ID, "track", ts[3].ID, 1)
	if err := s.SetStarred(ctx, u.ID, "track", []string{ts[2].ID, duet.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStarred(ctx, u.ID, "artist", []string{util.ArtistID("Alpha")}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkTracksMissing(ctx, []string{ts[2].ID}, true); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ArtistOpinions(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]store.ArtistOpinion{}
	for _, o := range rows {
		got[o.ArtistID] = o
	}
	want := map[string]store.ArtistOpinion{}
	for _, o := range []store.ArtistOpinion{
		{ArtistID: util.ArtistID("Alpha"), Starred: true, Stars: 1.5, Rated: [6]float64{1: 1, 5: 1}, Plays: 3.5},
		{ArtistID: util.ArtistID("Beta"), Stars: 0.5, Plays: 0.5},
		{ArtistID: util.ArtistID("Gamma"), Rating: 2},
	} {
		want[o.ArtistID] = o
	}
	if !maps.Equal(got, want) {
		t.Fatalf("opinions %+v\nwant %+v", got, want)
	}
}

// Large enough to sample by rowid (with a gap between the rowids of the two libraries): a
// sample is full, holds distinct candidates only (never a missing track, a program episode,
// a track outside the scope or one the filters leave out), and reaches the whole selection
// over many calls; a selection smaller than the sample comes back whole.
func TestRecommendCandidatesSampling(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	var xa, xb []trk
	for i := range 300 {
		dir, genre := "music", "Rock"
		if i%2 == 1 {
			genre = "Jazz"
		}
		if i >= 260 {
			dir = "talk"
		}
		xa = append(xa, trk{path: fmt.Sprintf("%s/%03d.flac", dir, i), title: fmt.Sprintf("A%03d", i),
			artist: fmt.Sprintf("Artist %d", i%15), album: fmt.Sprintf("Album %d", i/12), genre: genre})
	}
	for i := range 100 {
		dir := "out"
		if i < 10 {
			dir = "in"
		}
		xb = append(xb, trk{path: fmt.Sprintf("%s/%03d.flac", dir, i), title: fmt.Sprintf("B%03d", i),
			artist: "Other", album: "Other", genre: "Rock"})
	}
	ta, tb := upsert(t, s, a.ID, xa...), upsert(t, s, b.ID, xb...)
	if _, err := s.DB().W.ExecContext(ctx, `UPDATE tracks SET rowid = rowid + 600 WHERE library_id = ?`, b.ID); err != nil {
		t.Fatal(err)
	}
	gone := map[string]bool{}
	for i := 0; i < 300; i += 13 {
		gone[ta[i].ID] = true
	}
	if err := s.MarkTracksMissing(ctx, slices.Collect(maps.Keys(gone)), true); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProgramFolder(ctx, a.ID, "talk"); err != nil {
		t.Fatal(err)
	}
	u := listener(t, s, "u")
	var starred []string
	for i := 0; i < 300; i += 5 {
		starred = append(starred, ta[i].ID)
	}
	starred = append(starred, tb[0].ID, tb[50].ID)
	if err := s.SetStarred(ctx, u.ID, "track", starred, true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i += 4 {
		play(t, s, u.ID, ta[i].ID, 1000, "web")
	}

	// The candidates of library a (outside program folders, not missing) and of b.
	type info struct {
		lib            int64
		dir, genre     string
		artist         string
		starred, plays bool
	}
	present := map[string]info{}
	for i, x := range xa {
		if !gone[ta[i].ID] && !strings.HasPrefix(x.path, "talk/") {
			present[ta[i].ID] = info{lib: a.ID, genre: x.genre, artist: x.artist, starred: i%5 == 0, plays: i%4 == 0}
		}
	}
	for i, x := range xb {
		present[tb[i].ID] = info{lib: b.ID, dir: strings.Split(x.path, "/")[0], genre: x.genre, starred: i%50 == 0}
	}
	selection := func(keep func(info) bool) map[string]bool {
		out := map[string]bool{}
		for id, in := range present {
			if keep(in) {
				out[id] = true
			}
		}
		return out
	}
	// check samples q calls times and returns how many of the selection it reached.
	check := func(name string, c context.Context, q store.CandidateQuery, sel map[string]bool, calls int) int {
		t.Helper()
		seen := map[string]bool{}
		for range calls {
			cs, err := s.RecommendCandidates(c, u.ID, q)
			if err != nil {
				t.Fatal(err)
			}
			if want := min(q.Limit, len(sel)); len(cs) != want {
				t.Fatalf("%s: %d candidates, want %d", name, len(cs), want)
			}
			ids := map[string]bool{}
			for _, cd := range cs {
				if !sel[cd.ID] || ids[cd.ID] {
					t.Fatalf("%s: candidate %s is outside the selection or repeated", name, cd.ID)
				}
				ids[cd.ID], seen[cd.ID] = true, true
			}
		}
		return len(seen)
	}
	all := selection(func(info) bool { return true })
	if n := check("whole library", ctx, store.CandidateQuery{Limit: 20}, all, 60); n < len(all)*9/10 {
		t.Fatalf("whole library: 60 samples reached %d of %d tracks", n, len(all))
	}
	libA := selection(func(in info) bool { return in.lib == a.ID })
	inA := store.WithLibraryScope(ctx, []int64{a.ID})
	if n := check("library a", inA, store.CandidateQuery{Limit: 20}, libA, 60); n < len(libA)*9/10 {
		t.Fatalf("library a: 60 samples reached %d of %d tracks", n, len(libA))
	}
	folder := store.WithLibraryScope(ctx, nil, model.LibraryFolder{LibraryID: b.ID, Path: "in"})
	check("folder", folder, store.CandidateQuery{Limit: 20}, selection(func(in info) bool { return in.dir == "in" }), 3)
	check("everything", ctx, store.CandidateQuery{Limit: 1000}, all, 1)

	rock := selection(func(in info) bool { return in.genre == "Rock" })
	rockID := []string{util.GenreID("rock")}
	check("rock", ctx, store.CandidateQuery{GenreIDs: rockID, Limit: 10}, rock, 30)
	check("rock never played", ctx, store.CandidateQuery{GenreIDs: rockID, Played: store.PlayedNever, Limit: 10},
		selection(func(in info) bool { return in.genre == "Rock" && !in.plays }), 30)
	check("rock in library a", inA, store.CandidateQuery{GenreIDs: rockID, Limit: 10},
		selection(func(in info) bool { return in.genre == "Rock" && in.lib == a.ID }), 30)
	check("artist", ctx, store.CandidateQuery{ArtistIDs: []string{util.ArtistID("Artist 3")}, Limit: 5},
		selection(func(in info) bool { return in.artist == "Artist 3" }), 10)
	check("favorites in library a", inA, store.CandidateQuery{Favorites: true, Limit: 100},
		selection(func(in info) bool { return in.lib == a.ID && in.starred }), 3)
}

// Exposure counts the user's own plays of music: per track artist (a compilation's album
// artist gains nothing), per genre, and never program episodes or another user's plays.
func TestListeningExposure(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "Music/Alpha/1.flac", title: "A1", artist: "Alpha", album: "A", genre: "Rock"},
		trk{path: "Music/Hits/1.flac", title: "H1", artist: "Beta", albumArtist: "Various Artists", album: "Hits", genre: "Pop"},
		trk{path: "Music/Hits/2.flac", title: "H2", artist: "Gamma", albumArtist: "Various Artists", album: "Hits", genre: "Pop"},
		trk{path: "Music/loose/track01.flac", title: "track01", artist: "[Unknown Artist]", album: "[Unknown Album]"},
		trk{path: "Shows/Example Show/Episode 01.mp3", title: "Episode 01", artist: "Host", album: "Example Show", genre: "Podcast"},
	)
	if err := s.AddProgramFolder(ctx, lib.ID, "Shows"); err != nil {
		t.Fatal(err)
	}
	u, other := listener(t, s, "u"), listener(t, s, "other")
	at := int64(1000)
	plays := func(userID, trackID string, n int) {
		t.Helper()
		for range n {
			at++
			play(t, s, userID, trackID, at, "web")
		}
	}
	plays(u.ID, ts[0].ID, 3)
	plays(u.ID, ts[1].ID, 2)
	plays(u.ID, ts[2].ID, 2)
	plays(u.ID, ts[3].ID, 4)
	plays(u.ID, ts[4].ID, 30)
	plays(other.ID, ts[0].ID, 50)
	plays(other.ID, ts[1].ID, 50)

	exp, err := s.ListeningExposure(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if exp.Plays != 11 {
		t.Fatalf("plays %d, want 11 (no episodes, no other user's plays)", exp.Plays)
	}
	wantArtists := map[string]int{
		util.ArtistID("Alpha"): 3, util.ArtistID("Beta"): 2, util.ArtistID("Gamma"): 2,
		util.ArtistID("[Unknown Artist]"): 4,
	}
	if !maps.Equal(exp.Artists, wantArtists) {
		t.Fatalf("artists %v, want %v (track artists only: no Various Artists, no Host)", exp.Artists, wantArtists)
	}
	if want := map[string]int{util.GenreID("Rock"): 3, util.GenreID("Pop"): 4}; !maps.Equal(exp.Genres, want) {
		t.Fatalf("genres %v, want Rock 3 and Pop 4 (no Podcast)", exp.Genres)
	}

	if exp, err := s.ListeningExposure(ctx, listener(t, s, "quiet").ID); err != nil || exp.Plays != 0 || len(exp.Artists) != 0 || len(exp.Genres) != 0 {
		t.Fatalf("a user without plays: %+v %v", exp, err)
	}
}
