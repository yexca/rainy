package store_test

import (
	"errors"
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// Relink candidates: live tracks with the same title within two seconds, the same album
// first, then by duration difference and path; other albums only by the same artist.
func TestRelinkCandidates(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	other := newLibrary(t, s, t.TempDir())
	other.Name = "Other"
	if err := s.UpdateLibrary(ctx, other); err != nil {
		t.Fatal(err)
	}
	gone := upsert(t, s, lib.ID, trk{path: "Old/01 Song.flac", title: "Song", artist: "Alpha", album: "First", duration: 100, size: 1})[0]
	ts := upsert(t, s, other.ID,
		trk{path: "B/01 Song.flac", title: "song ", artist: "Alpha", album: "First", duration: 101, size: 2},                   // same album, 1 s
		trk{path: "A/01 Song.flac", title: "Song", artist: "Alpha", album: "First", duration: 101, size: 3},                    // same album, 1 s, smaller path
		trk{path: "C/01 Song.flac", title: "Song", artist: "Alpha", album: "Live", duration: 100, size: 4},                     // same artist, 0 s
		trk{path: "D/01 Song.flac", title: "Song", artist: "Beta", album: "Hits", albumArtist: "Alpha", duration: 99, size: 5}, // album artist
		trk{path: "E/01 Song.flac", title: "Song", artist: "Beta", album: "Other", duration: 100, size: 6},                     // another artist
		trk{path: "F/01 Song.flac", title: "Song", artist: "Alpha", album: "First", duration: 103, size: 7},                    // 3 s off
		trk{path: "G/01 Other.flac", title: "Other", artist: "Alpha", album: "First", duration: 100, size: 8},                  // another title
	)
	if err := s.MarkTracksMissing(ctx, []string{gone.ID}, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.RelinkCandidates(ctx, gone.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, c := range got {
		paths = append(paths, c.Track.Path)
		if c.LibraryName != "Other" {
			t.Errorf("library of %s = %q", c.Track.Path, c.LibraryName)
		}
	}
	if want := []string{"A/01 Song.flac", "B/01 Song.flac", "C/01 Song.flac", "D/01 Song.flac"}; !slices.Equal(paths, want) {
		t.Fatalf("candidates = %v, want %v", paths, want)
	}
	if !got[0].SameAlbum || !got[1].SameAlbum || got[2].SameAlbum {
		t.Errorf("same album flags = %+v", got)
	}

	// Only a missing, untrashed track has candidates.
	if _, err := s.RelinkCandidates(ctx, ts[0].ID, ""); !errors.Is(err, store.ErrConflict) {
		t.Errorf("live = %v", err)
	}
	if _, err := s.RelinkCandidates(ctx, "unknown", ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown = %v", err)
	}
	if err := s.AddTrash(ctx, &model.TrashEntry{ID: "t1", LibraryID: lib.ID, OriginalPath: gone.Path, TrashPath: "x", TrackID: gone.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RelinkCandidates(ctx, gone.ID, ""); !errors.Is(err, store.ErrConflict) {
		t.Errorf("trashed = %v", err)
	}
	// A scope without the other library sees no candidates there.
	if err := s.DeleteTrash(ctx, "t1"); err != nil {
		t.Fatal(err)
	}
	scoped := store.WithLibraryScope(ctx, []int64{lib.ID})
	if got, err := s.RelinkCandidates(scoped, gone.ID, ""); err != nil || len(got) != 0 {
		t.Errorf("scoped = %+v, %v", got, err)
	}
}

// User data counts stars, ratings, plays, bookmarks, history and playlist entries; an
// annotation without any of them does not.
func TestTracksWithUserData(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "1.flac", title: "One", artist: "A", album: "X"}, trk{path: "2.flac", title: "Two", artist: "A", album: "X"},
		trk{path: "3.flac", title: "Three", artist: "A", album: "X"}, trk{path: "4.flac", title: "Four", artist: "A", album: "X"},
		trk{path: "5.flac", title: "Five", artist: "A", album: "X"})
	u := createUser(t, s, "listener")
	if err := s.SetStarred(ctx, u, "track", []string{ts[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStarred(ctx, u, "track", []string{ts[1].ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStarred(ctx, u, "track", []string{ts[1].ID}, false); err != nil { // an empty annotation row
		t.Fatal(err)
	}
	if err := s.UpsertBookmark(ctx, u, &model.Bookmark{TrackID: ts[2].ID, PositionMs: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBookmark(ctx, u, ts[4].ID, 0); err != nil { // a deletion is no user data
		t.Fatal(err)
	}
	if err := s.CreatePlaylist(ctx, &model.Playlist{Name: "P", OwnerID: u}, []string{ts[3].ID}); err != nil {
		t.Fatal(err)
	}
	got, err := s.TracksWithUserData(ctx, []string{ts[0].ID, ts[1].ID, ts[2].ID, ts[3].ID, ts[4].ID})
	if err != nil {
		t.Fatal(err)
	}
	if !got[ts[0].ID] || got[ts[1].ID] || !got[ts[2].ID] || !got[ts[3].ID] || got[ts[4].ID] {
		t.Errorf("user data = %v", got)
	}
}
