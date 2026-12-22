package store_test

import (
	"context"
	"testing"

	"rainy/internal/model"
	"rainy/internal/util"
)

// Aggregates are stale until a RefreshAll succeeds, after a failed refresh of any of them, and
// after a change of the ignored articles.
func TestAggregatesStale(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	check := func(when string, want bool) {
		t.Helper()
		if got := s.AggregatesStale(ctx); got != want {
			t.Fatalf("%s: stale = %v, want %v", when, got, want)
		}
	}
	refreshAll := func() {
		t.Helper()
		if err := s.RefreshAll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	check("before any refresh", true)
	ts := upsert(t, s, lib.ID, trk{path: "Artist 1/Album 1/1.flac", title: "Song 1", artist: "Artist 1", album: "Album 1"})
	refreshAll()
	check("after RefreshAll", false)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for name, refresh := range map[string]func() error{
		"RefreshAlbums":  func() error { return s.RefreshAlbums(cancelled, []string{ts[0].AlbumID}) },
		"RefreshArtists": func() error { return s.RefreshArtists(cancelled, []string{ts[0].ArtistID}) },
		"RefreshAll":     func() error { return s.RefreshAll(cancelled) },
	} {
		if refresh() == nil {
			t.Fatalf("%s with a cancelled context succeeded", name)
		}
		check("after a failed "+name, true)
		if err := s.RefreshAlbums(ctx, []string{ts[0].AlbumID}); err != nil {
			t.Fatal(err)
		}
		check("after a targeted refresh", true)
		refreshAll()
		check("after another RefreshAll", false)
	}

	set := model.DefaultSettings(0)
	set.IgnoredArticles = "Le"
	if err := s.SaveSettings(ctx, set); err != nil {
		t.Fatal(err)
	}
	check("after changing the ignored articles", true)
	refreshAll()
	check("after a refresh with the new articles", false)
}

// An artist whose tracks spell the name in several ways equally often gets the same name
// whether it is refreshed alone or with every other artist.
func TestRefreshArtistsBreaksTiesAlike(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	upsert(t, s, lib.ID,
		trk{path: "1.flac", title: "Song 1", artist: "Artist 1", album: "Album 1", albumArtist: "Artist 2"},
		trk{path: "2.flac", title: "Song 2", artist: "Artist 3", album: "Album 2", albumArtist: "ARTIST 1"},
	)
	id := util.ArtistID("Artist 1")
	name := func(ids []string) string {
		t.Helper()
		if err := s.RefreshArtists(ctx, ids); err != nil {
			t.Fatal(err)
		}
		a, err := s.GetArtist(ctx, id, "")
		if err != nil {
			t.Fatal(err)
		}
		return a.Name
	}
	if all, one := name(nil), name([]string{id}); all != one {
		t.Errorf("named %q with every artist, %q alone", all, one)
	}
}
