package store_test

import (
	"fmt"
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// With a seed, the pages of a list in random order are parts of one order: together they hold
// every row once, a library change inserts or removes rows without moving the others, and
// another seed gives another order.
func TestSeededRandomPages(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/music")
	const n = 300
	xs := make([]trk, n)
	for i := range xs {
		name := fmt.Sprintf("%03d", i)
		xs[i] = trk{path: "a/" + name + ".mp3", title: "Song " + name, artist: "Artist " + name, album: "Album " + name, duration: 60}
	}
	tracks := upsert(t, s, lib.ID, xs...)

	lists := map[string]func(seed uint32, offset, limit int) ([]string, int, error){
		"albums": func(seed uint32, offset, limit int) ([]string, int, error) {
			page, total, err := s.ListAlbums(ctx, store.AlbumQuery{Sort: "random", Seed: seed, Offset: offset, Limit: limit})
			return ids(page, func(a model.Album) string { return a.ID }), total, err
		},
		"tracks": func(seed uint32, offset, limit int) ([]string, int, error) {
			page, total, err := s.ListTracks(ctx, store.TrackQuery{Sort: "random", Seed: seed, Offset: offset, Limit: limit})
			return ids(page, func(tr model.Track) string { return tr.ID }), total, err
		},
		"artists": func(seed uint32, offset, limit int) ([]string, int, error) {
			page, total, err := s.ListArtists(ctx, store.ArtistQuery{Sort: "random", Seed: seed, Offset: offset, Limit: limit})
			return ids(page, func(a model.Artist) string { return a.ID }), total, err
		},
	}
	read := func(name string, seed uint32) []string {
		t.Helper()
		var out []string
		for {
			page, total, err := lists[name](seed, len(out), 120)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, page...)
			if len(page) == 0 || len(out) >= total {
				if len(out) != total {
					t.Fatalf("%s: %d rows, total %d", name, len(out), total)
				}
				return out
			}
		}
	}

	before := map[string][]string{}
	for name := range lists {
		got := read(name, 1)
		if distinct := slices.Compact(slices.Sorted(slices.Values(got))); len(distinct) != n {
			t.Errorf("%s: the pages hold %d distinct rows, want %d", name, len(distinct), n)
		}
		if whole, _, err := lists[name](1, 0, 0); err != nil || !slices.Equal(whole, got) {
			t.Errorf("%s: the unpaged list is in another order (%v)", name, err)
		}
		// Neighbouring seeds are unrelated: about one row in n keeps its place by chance.
		kept := 0
		for i, id := range read(name, 2) {
			if got[i] == id {
				kept++
			}
		}
		if kept > n/10 {
			t.Errorf("%s: %d of %d rows keep their place with another seed", name, kept, n)
		}
		before[name] = got
	}

	gone := tracks[7]
	if err := s.DeleteTracks(ctx, []string{gone.ID}); err != nil {
		t.Fatal(err)
	}
	added := upsert(t, s, lib.ID, trk{path: "a/new.mp3", title: "New", artist: "New Artist", album: "New Album", duration: 60})[0]
	for name, id := range map[string][2]string{
		"albums": {gone.AlbumID, added.AlbumID}, "tracks": {gone.ID, added.ID}, "artists": {gone.ArtistID, added.ArtistID},
	} {
		want := slices.DeleteFunc(slices.Clone(before[name]), func(x string) bool { return x == id[0] })
		got := read(name, 1)
		if !slices.Contains(got, id[1]) {
			t.Errorf("%s: the new row is missing", name)
		}
		if got = slices.DeleteFunc(got, func(x string) bool { return x == id[1] }); !slices.Equal(got, want) {
			t.Errorf("%s: a library change reordered the other rows", name)
		}
	}
}

// Without a seed every query draws its own order, as Subsonic and the home shelf expect.
func TestUnseededRandomDrawsAnew(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/music")
	xs := make([]trk, 40)
	for i := range xs {
		xs[i] = trk{path: fmt.Sprintf("%02d.mp3", i), title: "Song", artist: "Artist", album: fmt.Sprintf("Album %02d", i)}
	}
	upsert(t, s, lib.ID, xs...)
	read := func() []string {
		page, _, err := s.ListAlbums(ctx, store.AlbumQuery{Sort: "random", Limit: 40})
		if err != nil {
			t.Fatal(err)
		}
		return ids(page, func(a model.Album) string { return a.ID })
	}
	if slices.Equal(read(), read()) {
		t.Error("two queries without a seed gave the same order")
	}
}
