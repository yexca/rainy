package store_test

import (
	"context"
	"reflect"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// The A–Z index counts the artists of each letter with the list's filters and library scope,
// and its offsets point at the first artist of each letter in the list sorted by name.
func TestArtistIndex(t *testing.T) {
	s := newStore(t)
	a := newLibrary(t, s, "/path/to/a")
	b := newLibrary(t, s, "/path/to/b")
	upsert(t, s, a.ID,
		trk{path: "1/1.mp3", title: "One", artist: "1990s", album: "Years"},
		trk{path: "2/1.mp3", title: "Two", artist: "Avocado", album: "Green"},
		trk{path: "3/1.mp3", title: "Three", artist: "Alpha", album: "First"},
		trk{path: "3/2.mp3", title: "Feature", artist: "Guest", albumArtist: "Alpha", album: "First"},
		trk{path: "4/1.mp3", title: "Four", artist: "Beta", album: "Second"},
		trk{path: "5/1.mp3", title: "Five", artist: "周示例", album: "Han"},
		trk{path: "6/1.mp3", title: "Six", artist: "Zed", album: "Last"},
	)
	upsert(t, s, b.ID, trk{path: "1/1.mp3", title: "Elsewhere", artist: "Bravo", album: "Other"})

	index := func(c context.Context, q store.ArtistQuery) []model.ArtistLetter {
		t.Helper()
		letters, err := s.ArtistIndex(c, q)
		if err != nil {
			t.Fatal(err)
		}
		return letters
	}
	// The list sorted by name runs letter by letter, so offset i holds the letter's first artist.
	checkOffsets := func(c context.Context, q store.ArtistQuery, letters []model.ArtistLetter) {
		t.Helper()
		q.Sort = "name"
		artists, total, err := s.ListArtists(c, q)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, l := range letters {
			n += l.Count
			for i := l.Offset; i < l.Offset+l.Count; i++ {
				if artists[i].IndexKey != l.Key {
					t.Errorf("artist %d %q has letter %q, index says %q", i, artists[i].Name, artists[i].IndexKey, l.Key)
				}
			}
		}
		if n != total {
			t.Errorf("index counts %d artists, list %d", n, total)
		}
	}

	albumArtists := store.ArtistQuery{AlbumArtistsOnly: true}
	got := index(ctx, albumArtists)
	want := []model.ArtistLetter{{Key: "#", Count: 1}, {Key: "A", Count: 2, Offset: 1}, {Key: "B", Count: 2, Offset: 3},
		{Key: "Z", Count: 2, Offset: 5}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("album artists = %+v", got)
	}
	checkOffsets(ctx, albumArtists, got)
	if artists, _, _ := s.ListArtists(ctx, store.ArtistQuery{AlbumArtistsOnly: true, Sort: "name", Offset: 5}); len(artists) != 2 ||
		artists[0].Name != "Zed" || artists[1].Name != "周示例" {
		t.Errorf("a Han name sorts under its pinyin initial: %+v", artists)
	}

	all := store.ArtistQuery{}
	got = index(ctx, all)
	if len(got) != 5 || got[3] != (model.ArtistLetter{Key: "G", Count: 1, Offset: 5}) {
		t.Errorf("with track artists = %+v", got)
	}
	checkOffsets(ctx, all, got)

	desc := store.ArtistQuery{AlbumArtistsOnly: true, Order: "desc"}
	got = index(ctx, desc)
	if got[0] != (model.ArtistLetter{Key: "Z", Count: 2}) || got[len(got)-1] != (model.ArtistLetter{Key: "#", Count: 1, Offset: 6}) {
		t.Errorf("descending = %+v", got)
	}
	checkOffsets(ctx, desc, got)

	scoped := store.WithLibraryScope(ctx, []int64{a.ID})
	got = index(scoped, albumArtists)
	if len(got) != 4 || got[2] != (model.ArtistLetter{Key: "B", Count: 1, Offset: 3}) || got[3].Offset != 4 {
		t.Errorf("scoped to one library = %+v", got)
	}
	checkOffsets(scoped, albumArtists, got)

	if got = index(ctx, store.ArtistQuery{AlbumArtistsOnly: true, LibraryID: b.ID}); !reflect.DeepEqual(got,
		[]model.ArtistLetter{{Key: "B", Count: 1}}) {
		t.Errorf("one library = %+v", got)
	}
	if got = index(ctx, store.ArtistQuery{Q: "nothing matches"}); got == nil || len(got) != 0 {
		t.Errorf("no match = %#v", got)
	}
}
