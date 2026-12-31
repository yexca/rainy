package store_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// The version is that of the visible songs: every change of them changes it, nothing else does,
// and a write with another version changes nothing.
func TestPlaylistVersion(t *testing.T) {
	s := newStore(t)
	lib, hidden := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID, trk{path: "1.mp3", title: "One"}, trk{path: "2.mp3", title: "Two"}, trk{path: "3.mp3", title: "Three"})
	there := upsert(t, s, hidden.ID, trk{path: "4.mp3", title: "Four"})[0]
	one, two, three := ts[0].ID, ts[1].ID, ts[2].ID
	owner := createUser(t, s, "owner")

	p := &model.Playlist{Name: "Mix", OwnerID: owner}
	if err := s.CreatePlaylist(ctx, p, []string{one, two, one, one}); err != nil {
		t.Fatal(err)
	}
	tracks := func() []string {
		t.Helper()
		got, err := s.PlaylistTracks(ctx, p.ID, owner)
		if err != nil {
			t.Fatal(err)
		}
		return ids(got, func(tr model.Track) string { return tr.ID })
	}
	read := func() string {
		t.Helper()
		got, err := s.PlaylistTracks(ctx, p.ID, owner)
		if err != nil {
			t.Fatal(err)
		}
		return store.PlaylistVersion(got)
	}
	same := func(what string, saved *model.Playlist, err error) string {
		t.Helper()
		if err != nil || saved.Version == "" || saved.Version != read() {
			t.Fatalf("%s: %+v, %v; the list reads %s", what, saved, err, read())
		}
		return saved.Version
	}
	v0 := same("created", p, nil)

	// The answer to a removal gets lost: sent again, it removes no second copy.
	saved, err := s.RemovePlaylistPositions(ctx, p.ID, []int{2}, &v0, false)
	v1 := same("removed", saved, err)
	if v1 == v0 {
		t.Fatal("removing a song keeps the version")
	}
	if saved, err := s.RemovePlaylistPositions(ctx, p.ID, []int{2}, &v0, false); !errors.Is(err, store.ErrOutdated) || saved != nil {
		t.Fatalf("removed again: %+v, %v", saved, err)
	}
	if got := tracks(); !slices.Equal(got, []string{one, two, one}) {
		t.Fatalf("after the repeated removal: %v", got)
	}

	// The answers chain.
	saved, err = s.SetPlaylistTracks(ctx, p.ID, []string{two, one, one}, &v1)
	v2 := same("replaced", saved, err)
	if _, err := s.SetPlaylistTracks(ctx, p.ID, []string{three}, &v1); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("replaced from an older list: %v", err)
	}
	none := ""
	if _, err := s.SetPlaylistTracks(ctx, p.ID, nil, &none); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("an empty version: %v", err)
	}
	if got := tracks(); !slices.Equal(got, []string{two, one, one}) {
		t.Fatalf("after refused changes: %v", got)
	}

	// Renaming and sharing it keep the version, adding does not ask for one.
	name, public := "Renamed", true
	saved, err = s.UpdatePlaylist(ctx, p.ID, store.PlaylistChanges{Name: &name, Public: &public})
	if same("renamed", saved, err) != v2 {
		t.Fatal("renaming changes the version")
	}
	saved, err = s.AppendPlaylistTracks(ctx, p.ID, []string{there.ID})
	v3 := same("appended", saved, err)

	// A song that goes missing changes the list the positions count, and so the version.
	if err := s.MarkTracksMissing(ctx, []string{one}, true); err != nil {
		t.Fatal(err)
	}
	if read() == v3 {
		t.Fatal("a missing song keeps the version")
	}
	if _, err := s.RemovePlaylistPositions(ctx, p.ID, []int{1}, &v3, false); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("removed by a position from before: %v", err)
	}
	if err := s.MarkTracksMissing(ctx, []string{one}, false); err != nil || read() != v3 {
		t.Fatalf("the version once the song is back: %v", err)
	}

	// Whoever sees fewer songs has a version of their own, that of the positions they remove by.
	scoped := store.WithLibraryScope(ctx, []int64{lib.ID})
	seen, err := s.PlaylistTracks(scoped, p.ID, owner)
	if err != nil {
		t.Fatal(err)
	}
	mine := store.PlaylistVersion(seen)
	if mine != v2 {
		t.Fatalf("the version without the hidden song is %s, want %s", mine, v2)
	}
	if _, err := s.RemovePlaylistPositions(scoped, p.ID, []int{0}, &v3, false); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("removed with a version of the whole list: %v", err)
	}
	if _, err := s.RemovePlaylistPositions(scoped, p.ID, []int{0}, &mine, false); err != nil {
		t.Fatal(err)
	}
	if got := tracks(); !slices.Equal(got, []string{one, one, there.ID}) {
		t.Fatalf("after the scoped removal: %v", got)
	}
}

// Renaming a playlist and sharing it at the same time keeps both.
func TestUpdatePlaylistWritesOnlyItsFields(t *testing.T) {
	s := newStore(t)
	owner := createUser(t, s, "owner")
	names, yes := []string{"A", "B"}, true
	for i := range 20 {
		p := &model.Playlist{Name: "Mix", Comment: "note", OwnerID: owner}
		if err := s.CreatePlaylist(ctx, p, nil); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for _, c := range []store.PlaylistChanges{{Name: &names[i%2]}, {Public: &yes}} {
			wg.Go(func() {
				if _, err := s.UpdatePlaylist(ctx, p.ID, c); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		got, err := s.GetPlaylist(ctx, p.ID)
		if err != nil || got.Name != names[i%2] || !got.Public || got.Comment != "note" {
			t.Fatalf("%+v, %v", got, err)
		}
	}
	if _, err := s.UpdatePlaylist(ctx, "nope", store.PlaylistChanges{Name: &names[0]}); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}
