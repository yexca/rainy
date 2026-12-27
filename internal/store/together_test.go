package store_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

// togetherEnv is a library where every song has its own artist and album, unless its title
// says otherwise ("Artist/Song"), and one user.
type togetherEnv struct {
	t   *testing.T
	s   *store.Store
	lib *model.Library
	u   *model.User
	ids map[string]string // title → track id
}

func newTogether(t *testing.T, titles ...string) *togetherEnv {
	t.Helper()
	s := newStore(t)
	e := &togetherEnv{t: t, s: s, lib: newLibrary(t, s, t.TempDir()), u: listener(t, s, "u"), ids: map[string]string{}}
	e.add(e.lib.ID, titles...)
	return e
}

func (e *togetherEnv) add(lib int64, titles ...string) {
	e.t.Helper()
	xs := make([]trk, len(titles))
	for i, title := range titles {
		artist := title
		for k, r := range title {
			if r == '/' {
				artist = title[:k]
			}
		}
		xs[i] = trk{path: fmt.Sprintf("%s-%d.flac", title, i), title: title, artist: artist, album: artist}
	}
	for i, tr := range upsert(e.t, e.s, lib, xs...) {
		e.ids[titles[i]] = tr.ID
	}
}

const minute = int64(time.Minute / time.Millisecond)

// session plays the songs one after another, three minutes apart, from the given minute on.
func (e *togetherEnv) session(userID, client, origin string, from int64, titles ...string) {
	e.t.Helper()
	for i, title := range titles {
		if err := e.s.RecordPlay(ctx, userID, e.ids[title], (from+int64(3*i)+1)*minute, client, origin); err != nil {
			e.t.Fatal(err)
		}
	}
}

// filler plays many other songs, so that the user's listening is more than the songs tested.
func (e *togetherEnv) filler(n int) {
	e.t.Helper()
	e.add(e.lib.ID, "Filler 1", "Filler 2", "Filler 3", "Filler 4", "Filler 5")
	for i := range n {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1_000_000+100*i), fmt.Sprintf("Filler %d", i%5+1))
	}
}

func (e *togetherEnv) list(owner string, public bool, titles ...string) {
	e.t.Helper()
	ids := make([]string, len(titles))
	for i, title := range titles {
		ids[i] = e.ids[title]
	}
	if err := e.s.CreatePlaylist(ctx, &model.Playlist{Name: "List", OwnerID: owner, Public: public}, ids); err != nil {
		e.t.Fatal(err)
	}
}

func (e *togetherEnv) together(seeds ...string) map[string]float64 {
	e.t.Helper()
	q := store.TogetherQuery{Limit: 20}
	for _, title := range seeds {
		q.Seeds = append(q.Seeds, e.ids[title])
	}
	return e.query(q)
}

func (e *togetherEnv) query(q store.TogetherQuery) map[string]float64 {
	e.t.Helper()
	cands, err := e.s.PlayedTogether(ctx, e.u.ID, q)
	if err != nil {
		e.t.Fatal(err)
	}
	titles := map[string]string{}
	for title, id := range e.ids {
		titles[id] = title
	}
	out := map[string]float64{}
	last := 2.0
	for _, c := range cands {
		if c.Strength <= 0 || c.Strength > 1 || c.Strength > last {
			e.t.Errorf("%s has strength %.2f after %.2f", titles[c.ID], c.Strength, last)
		}
		last = c.Strength
		out[titles[c.ID]] = c.Strength
	}
	return out
}

func (e *togetherEnv) want(what string, got map[string]float64, titles ...string) {
	e.t.Helper()
	slices.Sort(titles)
	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, titles) {
		e.t.Errorf("%s: %v, want %v", what, names, titles)
	}
}

// Songs go together when the user played them around the same time more than once; one
// session, however long the songs repeat in it, is a coincidence.
func TestPlayedTogether(t *testing.T) {
	e := newTogether(t, "Seed", "Friend", "Once", "Later", "Looped")
	e.want("no plays", e.together("Seed"))
	e.want("no seeds", e.together())
	e.filler(40)
	for i := range 4 {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i), "Friend", "Seed")
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i+200), "Later")
	}
	e.session(e.u.ID, "web", model.PlayOriginUser, 10_000, "Seed", "Once")
	e.session(e.u.ID, "web", model.PlayOriginUser, 20_000, "Looped", "Seed", "Looped", "Seed", "Looped", "Seed")
	e.want("played with the seed", e.together("Seed"), "Friend")
	e.want("skipping it", e.query(store.TogetherQuery{Seeds: []string{e.ids["Seed"]}, Skip: map[string]bool{e.ids["Friend"]: true}, Limit: 20}))
	e.want("only recent plays", e.query(store.TogetherQuery{Seeds: []string{e.ids["Seed"]}, Since: 2500 * minute, Limit: 20}))
	if err := e.s.SetRating(ctx, e.u.ID, "track", e.ids["Friend"], 1); err != nil {
		t.Fatal(err)
	}
	e.want("rated one star", e.together("Seed"))
}

// Only plays the user chose count: neither Rainy's own suggestions, nor web plays that don't
// say (they may be suggestions), but those of Subsonic apps.
func TestPlayedTogetherCountsChosenPlays(t *testing.T) {
	for _, tc := range []struct {
		client, origin string
		counts         bool
	}{
		{"web", model.PlayOriginUser, true},
		{"web", model.PlayOriginUnknown, false},
		{"web", model.PlayOriginAuto, false},
		{"web", model.PlayOriginMix, false},
		{"web", model.PlayOriginPicks, false},
		{"Synthetic App", model.PlayOriginUnknown, true},
	} {
		e := newTogether(t, "Seed", "Friend")
		e.filler(40)
		for i := range 4 {
			e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i), "Seed")
			e.session(e.u.ID, tc.client, tc.origin, int64(1000*i+5), "Friend")
		}
		what := fmt.Sprintf("client %q, origin %q", tc.client, tc.origin)
		if tc.counts {
			e.want(what, e.together("Seed"), "Friend")
		} else {
			e.want(what, e.together("Seed"))
			e.want(what+" as the seed", e.together("Friend"))
		}
	}
}

// A song the user plays all the time comes along with everything; that alone does not make it
// go together with the seed, and a rarer song played as often with the seed is closer.
func TestPlayedTogetherCorrectsForPopularity(t *testing.T) {
	e := newTogether(t, "Seed", "Rare", "Hit", "Semi")
	e.filler(40)
	for i := range 6 {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i), "Seed", "Hit", "Rare", "Semi")
	}
	for i := range 200 {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(100_000+100*i), "Hit")
	}
	for i := range 20 {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(200_000+100*i), "Semi")
	}
	got := e.together("Seed")
	if got["Rare"] <= got["Semi"] || got["Semi"] <= got["Hit"] || got["Hit"] > 0.2 {
		t.Errorf("strengths %v, want Rare above Semi above Hit", got)
	}
	// The hit makes up most of the listening, also around the seed: no more than chance.
	e = newTogether(t, "Seed", "Hit")
	for i := range 6 {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i), "Hit", "Seed", "Hit")
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i+300), "Hit", "Hit", "Hit")
	}
	e.want("a song played all the time", e.together("Seed"))
}

// Albums played from start to end leave no songs of the seed's album or artist, and at most
// two of another artist.
func TestPlayedTogetherSpreadsArtists(t *testing.T) {
	e := newTogether(t, "Seed/1", "Seed/2", "Seed/3", "Other/1", "Other/2", "Other/3", "Other/4", "Third")
	e.filler(40)
	for i := range 4 {
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i), "Seed/1", "Seed/2", "Seed/3", "Other/1", "Other/2", "Other/3", "Other/4", "Third")
	}
	got := e.together("Seed/1")
	n := 0
	for title := range got {
		if title[:2] == "Se" {
			t.Errorf("%s is on the seed's album", title)
		}
		if title[:2] == "Ot" {
			n++
		}
	}
	if n != 2 || got["Third"] == 0 {
		t.Errorf("together %v, want two songs of Other and Third", got)
	}
	skip := e.query(store.TogetherQuery{Seeds: []string{e.ids["Seed/1"]}, SkipArtists: []string{e.artist("Third")}, Limit: 20})
	if len(skip) != 2 || skip["Third"] != 0 {
		t.Errorf("without the artist Third: %v", skip)
	}
}

func (e *togetherEnv) artist(title string) string {
	e.t.Helper()
	tr, err := e.s.GetTrack(ctx, e.ids[title], e.u.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return tr.ArtistID
}

// One short playlist with both songs is enough, a very long one says nothing, and a song in
// every playlist is less close than one in the seed's only.
func TestPlayedTogetherReadsPlaylists(t *testing.T) {
	e := newTogether(t, "Seed", "Friend", "Everywhere", "Elsewhere")
	e.list(e.u.ID, false, "Seed", "Friend", "Everywhere", "Seed", "Friend")
	for range 4 {
		e.list(e.u.ID, false, "Everywhere", "Elsewhere")
	}
	got := e.together("Seed")
	e.want("in a playlist with the seed", got, "Friend", "Everywhere")
	if got["Friend"] <= got["Everywhere"] {
		t.Errorf("strengths %v, want Friend above Everywhere", got)
	}

	e = newTogether(t, "Seed", "Friend")
	long := []string{"Seed", "Friend"}
	for i := range 1100 {
		long = append(long, fmt.Sprintf("Long %d", i))
	}
	e.add(e.lib.ID, long[2:]...)
	e.list(e.u.ID, false, long...)
	e.want("a playlist of everything", e.together("Seed"))
	e.list(e.u.ID, false, long[:150]...)
	e.want("one long playlist", e.together("Seed"))
	e.list(e.u.ID, false, append([]string{"Seed", "Friend"}, long[300:450]...)...)
	e.want("two long playlists", e.together("Seed"), "Friend")
}

// Nothing of what another user plays or keeps private shows, and nothing the user cannot read.
func TestPlayedTogetherIsPrivateAndScoped(t *testing.T) {
	e := newTogether(t, "Seed", "Theirs", "Private", "Shared", "Gone", "Mine")
	other := listener(t, e.s, "other")
	hidden := newLibrary(t, e.s, t.TempDir())
	e.add(hidden.ID, "Hidden", "Shows/Episode")
	if err := e.s.AddProgramFolder(ctx, hidden.ID, "Shows"); err != nil {
		t.Fatal(err)
	}
	e.filler(40)
	for i := range 4 {
		e.session(other.ID, "web", model.PlayOriginUser, int64(1000*i), "Seed", "Theirs")
		e.session(e.u.ID, "web", model.PlayOriginUser, int64(1000*i), "Seed", "Gone", "Mine", "Shows/Episode", "Hidden")
	}
	e.list(other.ID, false, "Seed", "Private")
	e.list(other.ID, true, "Seed", "Shared")
	if err := e.s.MarkTracksMissing(ctx, []string{e.ids["Gone"]}, true); err != nil {
		t.Fatal(err)
	}
	e.want("whole library", e.together("Seed"), "Shared", "Mine", "Hidden")

	q := store.TogetherQuery{Seeds: []string{e.ids["Seed"]}, Limit: 20}
	cands, err := e.s.PlayedTogether(store.WithLibraryScope(ctx, []int64{e.lib.ID}), e.u.ID, q)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cands {
		if c.ID == e.ids["Hidden"] {
			t.Error("a song of a library the user cannot read is listed")
		}
	}
	if len(cands) != 2 {
		t.Errorf("%d songs in the scope, want 2", len(cands))
	}
	e.u = other
	e.want("the other user", e.together("Seed"), "Private", "Shared")
}
