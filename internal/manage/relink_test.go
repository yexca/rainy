package manage

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// Relinking lets a missing track take over a live file: it keeps its id and user data,
// the other row goes, the file is rescanned and the change is logged.
func TestRelink(t *testing.T) {
	e := newEnvAt(t, t.TempDir(), false)
	for _, rel := range []string{"New/01 Song.flac", "Other/02 Other.flac"} {
		p := e.abs(rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("synthetic"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rows := []model.Track{
		{LibraryID: e.lib.ID, Path: "Old/01 Song.flac", Title: "Song", Artist: "Alpha", AlbumArtist: "Alpha", Album: "First", Duration: 100, Size: 1},
		{LibraryID: e.lib.ID, Path: "New/01 Song.flac", Title: "Song", Artist: "Alpha", AlbumArtist: "Alpha", Album: "First", Duration: 101, Size: 2},
		{LibraryID: e.lib.ID, Path: "Gone/02 Other.flac", Title: "Other", Artist: "Alpha", AlbumArtist: "Alpha", Album: "First", Duration: 50, Size: 3},
		{LibraryID: e.lib.ID, Path: "Other/02 Other.flac", Title: "Other", Artist: "Alpha", AlbumArtist: "Alpha", Album: "First", Duration: 50, Size: 4},
	}
	for i := range rows {
		rows[i].AlbumID, rows[i].ArtistID, rows[i].AlbumArtistID = "album-first", "artist-alpha", "artist-alpha"
	}
	if err := e.st.UpsertTracks(e.ctx, rows); err != nil {
		t.Fatal(err)
	}
	gone, live, trashed, spare := e.track("Old/01 Song.flac"), e.track("New/01 Song.flac"), e.track("Gone/02 Other.flac"), e.track("Other/02 Other.flac")
	if err := e.st.MarkTracksMissing(e.ctx, []string{gone.ID, trashed.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetStarred(e.ctx, e.user.ID, "track", []string{gone.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := e.st.AddTrash(e.ctx, &model.TrashEntry{ID: "trash-1", LibraryID: e.lib.ID, OriginalPath: trashed.Path, TrashPath: "x", TrackID: trashed.ID}); err != nil {
		t.Fatal(err)
	}

	// The missing-files issue flags the track that carries user data.
	if _, err := e.issueCounts(e.ctx); err != nil {
		t.Fatal(err)
	}
	issues, _, err := e.svc.Issues(e.ctx, e.user.ID, IssueMissingFiles, 0, 10)
	if err != nil || len(issues) != 1 || issues[0].Tracks[0].ID != gone.ID || !issues[0].HasUserData {
		t.Fatalf("issues = %+v, %v", issues, err)
	}
	cands, err := e.svc.RelinkCandidates(e.ctx, e.user.ID, gone.ID)
	if err != nil || len(cands) != 1 || cands[0].Track.ID != live.ID || !cands[0].SameAlbum {
		t.Fatalf("candidates = %+v, %v", cands, err)
	}

	for _, c := range []struct {
		name, keep, from string
		want             error
	}{
		{"no file track", gone.ID, "", store.ErrInvalid},
		{"itself", gone.ID, gone.ID, store.ErrInvalid},
		{"unknown source", "unknown", live.ID, store.ErrNotFound},
		{"unknown file", gone.ID, "unknown", store.ErrNotFound},
		{"live source", spare.ID, live.ID, store.ErrConflict},
		{"trashed source", trashed.ID, spare.ID, store.ErrConflict},
		{"missing file", gone.ID, trashed.ID, store.ErrConflict},
	} {
		if _, err := e.svc.Relink(e.ctx, e.user, c.keep, c.from); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}

	got, err := e.svc.Relink(e.ctx, e.user, gone.ID, live.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != gone.ID || got.Path != live.Path || got.Missing || !got.Starred {
		t.Errorf("relinked = %+v", got)
	}
	if _, err := e.st.GetTrack(e.ctx, live.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the file's old row = %v", err)
	}
	if acts := e.logActions(gone.ID); len(acts) == 0 || acts[0] != "relink" {
		t.Errorf("edit log = %v", acts)
	}
	if calls := e.sc.calls; !slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, []string{live.Path}) }) {
		t.Errorf("rescans = %v", calls)
	}
	if issues, _, _ := e.svc.Issues(e.ctx, e.user.ID, IssueMissingFiles, 0, 10); len(issues) != 0 {
		t.Errorf("issues after relink = %+v", issues)
	}
}

// Relinking the last song a removed library kept deletes that library.
func TestRelinkDeletesAnEmptiedRemovedLibrary(t *testing.T) {
	e := newEnvAt(t, t.TempDir(), false)
	if err := os.WriteFile(e.abs("01 Song.flac"), []byte("synthetic"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := &model.Library{Name: "old", Path: t.TempDir()}
	if err := e.st.CreateLibrary(e.ctx, old); err != nil {
		t.Fatal(err)
	}
	song := model.Track{Title: "Song", Artist: "Alpha", AlbumArtist: "Alpha", Album: "First", Duration: 100,
		AlbumID: "album-first", ArtistID: "artist-alpha", AlbumArtistID: "artist-alpha"}
	kept, live := song, song
	kept.LibraryID, kept.Path, kept.Size = old.ID, "01 Song.flac", 1
	live.LibraryID, live.Path, live.Size = e.lib.ID, "01 Song.flac", 2
	if err := e.st.UpsertTracks(e.ctx, []model.Track{kept, live}); err != nil {
		t.Fatal(err)
	}
	marked, err := e.st.RemoveLibrary(e.ctx, old.ID)
	if err != nil || len(marked) != 1 {
		t.Fatalf("remove = %v, %v", marked, err)
	}
	if _, err := e.svc.Relink(e.ctx, e.user, marked[0], e.track("01 Song.flac").ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.GetLibraryWithRemoved(e.ctx, old.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the emptied removed library = %v", err)
	}
}
