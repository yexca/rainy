package store_test

import (
	"errors"
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// purgeLibrary removes and then purges a library.
func purgeLibrary(t *testing.T, s *store.Store, id int64) {
	t.Helper()
	if _, err := s.RemoveLibrary(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeLibrary(ctx, id); err != nil {
		t.Fatal(err)
	}
}

type annotationRow struct {
	StarredAt *int64 `db:"starred_at"`
	Rating    int    `db:"rating"`
	PlayCount int    `db:"play_count"`
	PlayedAt  int64  `db:"played_at"`
}

func trackAnnotation(t *testing.T, s *store.Store, userID, trackID string) (annotationRow, bool) {
	t.Helper()
	var rows []annotationRow
	if err := s.DB().R.Select(&rows, `SELECT starred_at, rating, play_count, played_at FROM annotations
		WHERE user_id = ? AND item_type = 'track' AND item_id = ?`, userID, trackID); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return annotationRow{}, false
	}
	return rows[0], true
}

func count(t *testing.T, s *store.Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.DB().R.Get(&n, q, args...); err != nil {
		t.Fatal(err)
	}
	return n
}

// Removing a library keeps its songs and everything attached to them; restoring brings the
// library back with the same id; only a purge of a removed library deletes the user data.
func TestRemoveRestorePurgeLibrary(t *testing.T) {
	s := newStore(t)
	lib, ts := sampleLibrary(t, s)
	other := newLibrary(t, s, t.TempDir())
	upsert(t, s, other.ID, trk{path: "x.mp3", title: "X", artist: "Alpha", album: "Else"})
	u := createUser(t, s, "listener")
	song := ts[0].ID
	if err := s.SetStarred(ctx, u, "track", []string{song}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPlay(ctx, u, song, 1000, "web", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertBookmark(ctx, u, &model.Bookmark{TrackID: song, PositionMs: 5000}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProgramFolder(ctx, lib.ID, "Alpha"); err != nil {
		t.Fatal(err)
	}
	user, _ := s.GetUser(ctx, u)
	user.RestrictLibraries, user.LibraryIDs = true, []int64{lib.ID, other.ID}
	if err := s.UpdateUser(ctx, user); err != nil {
		t.Fatal(err)
	}

	marked, err := s.RemoveLibrary(ctx, lib.ID)
	if err != nil || len(marked) != len(ts) {
		t.Fatalf("remove = %d ids, %v", len(marked), err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	if libs, _ := s.ListLibraries(ctx); len(libs) != 1 || libs[0].ID != other.ID {
		t.Errorf("active libraries = %+v", libs)
	}
	all, _ := s.ListLibrariesWithRemoved(ctx)
	if len(all) != 2 || !all[0].Removed() || all[1].Removed() {
		t.Errorf("all libraries = %+v", all)
	}
	if _, err := s.GetLibrary(ctx, lib.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("get removed = %v", err)
	}
	if got, err := s.GetLibraryWithRemoved(ctx, lib.ID); err != nil || !got.Removed() {
		t.Errorf("get with removed = %+v, %v", got, err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM tracks WHERE library_id = ? AND missing = 1`, lib.ID); n != len(ts) {
		t.Errorf("missing rows = %d", n)
	}
	if a, ok := trackAnnotation(t, s, u, song); !ok || a.StarredAt == nil || a.PlayCount != 1 {
		t.Errorf("annotation after remove = %+v, %v", a, ok)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM bookmarks WHERE track_id = ?`, song); n != 1 {
		t.Errorf("bookmarks after remove = %d", n)
	}
	if p, _ := s.ListPrograms(ctx); len(p.Folders) != 1 {
		t.Errorf("program folders after remove = %+v", p)
	}
	kept, _ := s.LibraryKeptCounts(ctx)
	if kept[lib.ID] != len(ts) || kept[other.ID] != 0 {
		t.Errorf("kept counts = %v", kept)
	}
	// Saving the user from a picker that only shows active libraries keeps the removed grant.
	user, _ = s.GetUser(ctx, u)
	user.LibraryIDs = []int64{other.ID}
	if err := s.UpdateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	if user, _ = s.GetUser(ctx, u); !slices.Equal(user.LibraryIDs, []int64{lib.ID, other.ID}) {
		t.Errorf("grants after saving = %v", user.LibraryIDs)
	}
	if _, err := s.RemoveLibrary(ctx, lib.ID); !errors.Is(err, store.ErrConflict) {
		t.Errorf("remove twice = %v", err)
	}
	if err := s.UpdateLibrary(ctx, &model.Library{ID: lib.ID, Name: "x", Path: lib.Path}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("update removed = %v", err)
	}
	if err := s.PurgeLibrary(ctx, other.ID); !errors.Is(err, store.ErrConflict) {
		t.Errorf("purge active = %v", err)
	}
	if err := s.CreateLibrary(ctx, &model.Library{Name: "dup", Path: lib.Path}); !errors.Is(err, store.ErrConflict) {
		t.Errorf("create at a removed path = %v", err)
	}

	restored := &model.Library{ID: lib.ID, Name: "Renamed", Program: true}
	if err := s.RestoreLibrary(ctx, restored); err != nil {
		t.Fatal(err)
	}
	if restored.Removed() || restored.Name != "Renamed" || !restored.Program || restored.Path != lib.Path {
		t.Errorf("restored = %+v", restored)
	}
	if err := s.RestoreLibrary(ctx, restored); !errors.Is(err, store.ErrConflict) {
		t.Errorf("restore active = %v", err)
	}
	if err := s.RestoreLibrary(ctx, &model.Library{ID: 999}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("restore unknown = %v", err)
	}

	purgeLibrary(t, s, lib.ID)
	if _, ok := trackAnnotation(t, s, u, song); ok {
		t.Error("annotation survived the purge")
	}
	if n := count(t, s, `SELECT COUNT(*) FROM bookmarks WHERE track_id = ?`, song); n != 0 {
		t.Errorf("bookmarks after purge = %d", n)
	}
	if user, _ = s.GetUser(ctx, u); !slices.Equal(user.LibraryIDs, []int64{other.ID}) {
		t.Errorf("grants after purge = %v", user.LibraryIDs)
	}
}

// A removed library without track rows is deleted; one that still keeps songs stays.
func TestDeleteEmptyRemovedLibraries(t *testing.T) {
	s := newStore(t)
	empty := newLibrary(t, s, t.TempDir())
	full, _ := sampleLibrary(t, s)
	active := newLibrary(t, s, t.TempDir())
	for _, id := range []int64{empty.ID, full.ID} {
		if _, err := s.RemoveLibrary(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.DeleteEmptyRemovedLibraries(ctx)
	if err != nil || !slices.Equal(ids, []int64{empty.ID}) {
		t.Fatalf("deleted = %v, %v", ids, err)
	}
	all, _ := s.ListLibrariesWithRemoved(ctx)
	if len(all) != 2 || all[0].ID != full.ID || all[1].ID != active.ID {
		t.Errorf("left = %+v", all)
	}
}

// AdoptFile merges the user data of the new row into the old one and moves the file onto
// the old id.
func TestAdoptFile(t *testing.T) {
	s := newStore(t)
	oldLib := newLibrary(t, s, t.TempDir())
	newLib := newLibrary(t, s, t.TempDir())
	keep := upsert(t, s, oldLib.ID, trk{path: "Old/01 Song.flac", title: "Song", artist: "Alpha", album: "Old Name",
		genre: "Rock", duration: 100, size: 1000, created: 1000})[0]
	from := upsert(t, s, newLib.ID, trk{path: "New/01 Song.flac", title: "Song", artist: "Alpha", album: "New Name",
		genre: "Pop", duration: 100, size: 1000, created: 9000, cover: true})[0]
	other := upsert(t, s, newLib.ID, trk{path: "New/02 Other.flac", title: "Other", artist: "Alpha", album: "New Name",
		duration: 50, size: 500})[0]
	if _, err := s.RemoveLibrary(ctx, oldLib.ID); err != nil {
		t.Fatal(err)
	}
	a, b := createUser(t, s, "a"), createUser(t, s, "b")
	w := s.DB().W
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := w.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// User a annotated both rows, user b only the new one.
	exec(`INSERT INTO annotations (user_id, item_type, item_id, starred_at, rating, play_count, played_at) VALUES
		(?, 'track', ?, 500, 0, 3, 2000), (?, 'track', ?, 300, 4, 2, 1500), (?, 'track', ?, NULL, 5, 1, 7000)`,
		a, keep.ID, a, from.ID, b, from.ID)
	exec(`INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at) VALUES
		(?, ?, 1000, 'old', 10, 100), (?, ?, 2000, 'new', 20, 200), (?, ?, 3000, 'b', 30, 300)`,
		a, keep.ID, a, from.ID, b, from.ID)
	// The newer of a bookmark and a deletion stays: c deleted it last, d saved a position after deleting it.
	c, d := createUser(t, s, "c"), createUser(t, s, "d")
	exec(`INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at) VALUES
		(?, ?, 4000, 'c', 40, 400), (?, ?, 5000, 'd', 50, 500)`, c, keep.ID, d, from.ID)
	exec(`INSERT INTO bookmark_deletions (user_id, track_id, deleted_at) VALUES (?, ?, 450), (?, ?, 420)`, c, from.ID, d, keep.ID)
	exec(`INSERT INTO play_history (user_id, track_id, played_at) VALUES (?, ?, 1500), (?, ?, 7000)`, a, from.ID, b, from.ID)
	pl := &model.Playlist{Name: "List", OwnerID: a}
	if err := s.CreatePlaylist(ctx, pl, []string{from.ID, other.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayQueue(ctx, a, &model.PlayQueue{TrackIDs: []string{from.ID, other.ID, from.ID}, CurrentID: from.ID}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDailyMix(ctx, a, store.DailyMixRow{Day: "2026-01-05", TrackIDs: []string{keep.ID, other.ID, from.ID}, CreatedAt: 1}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveWeeklyMix(ctx, b, store.WeeklyMixRow{Week: "2026-01-05", TrackIDs: []string{from.ID}, CreatedAt: 1}, 0); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO scrobble_queue (user_id, service, track_id, title, artist, played_at, created_at)
		VALUES (?, 'lastfm', ?, 'Song', 'Alpha', 1500, 1500)`, a, from.ID)

	if err := s.AdoptFile(ctx, keep.ID, from.ID); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetTrack(ctx, keep.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Missing || got.LibraryID != newLib.ID || got.Path != "New/01 Song.flac" || got.Album != "New Name" ||
		got.Genre != "Pop" || got.CreatedAt != 1000 {
		t.Errorf("kept track = %+v", got)
	}
	if _, err := s.GetTrack(ctx, from.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("adopted row = %v", err)
	}
	if ann, _ := trackAnnotation(t, s, a, keep.ID); ann.StarredAt == nil || *ann.StarredAt != 300 || ann.Rating != 4 ||
		ann.PlayCount != 5 || ann.PlayedAt != 2000 {
		t.Errorf("user a annotation = %+v", ann)
	}
	if ann, _ := trackAnnotation(t, s, b, keep.ID); ann.StarredAt != nil || ann.Rating != 5 || ann.PlayCount != 1 || ann.PlayedAt != 7000 {
		t.Errorf("user b annotation = %+v", ann)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM annotations WHERE item_id = ?`, from.ID); n != 0 {
		t.Errorf("annotations left on the adopted row = %d", n)
	}
	var bm []model.Bookmark
	if err := s.DB().R.Select(&bm, `SELECT track_id, position_ms, comment, created_at, updated_at FROM bookmarks ORDER BY position_ms`); err != nil {
		t.Fatal(err)
	}
	if len(bm) != 3 || bm[2].TrackID != keep.ID || bm[2].Comment != "d" || bm[0].TrackID != keep.ID || bm[0].PositionMs != 2000 || bm[0].Comment != "new" || bm[0].CreatedAt != 10 ||
		bm[1].TrackID != keep.ID || bm[1].PositionMs != 3000 {
		t.Errorf("bookmarks = %+v", bm)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM bookmark_deletions WHERE user_id = ? AND track_id = ? AND deleted_at = 450`, c, keep.ID); n != 1 {
		t.Errorf("deletion on the kept id = %d", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM bookmark_deletions`); n != 1 {
		t.Errorf("deletions = %d, want only the newest change of each user", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM play_history WHERE track_id = ?`, keep.ID); n != 2 {
		t.Errorf("play history on the kept id = %d", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM scrobble_queue WHERE track_id = ?`, keep.ID); n != 1 {
		t.Errorf("scrobble queue on the kept id = %d", n)
	}
	if tracks, _ := s.PlaylistTracks(ctx, pl.ID, a); len(tracks) != 2 || tracks[0].ID != keep.ID {
		t.Errorf("playlist = %+v", tracks)
	}
	if q, _ := s.GetPlayQueue(ctx, a); !slices.Equal(q.TrackIDs, []string{keep.ID, other.ID, keep.ID}) || q.CurrentID != keep.ID {
		t.Errorf("queue = %+v", q)
	}
	if m, _ := s.GetDailyMix(ctx, a, "2026-01-05"); !slices.Equal(m.TrackIDs, []string{keep.ID, other.ID}) {
		t.Errorf("daily mix = %v", m.TrackIDs)
	}
	if m, _ := s.GetWeeklyMix(ctx, b, "2026-01-05"); !slices.Equal(m.TrackIDs, []string{keep.ID}) {
		t.Errorf("weekly mix = %v", m.TrackIDs)
	}
	var genres []string
	if err := s.DB().R.Select(&genres, `SELECT g.name FROM track_genres tg JOIN genres g ON g.id = tg.genre_id WHERE tg.track_id = ?`, keep.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(genres, []string{"Pop"}) {
		t.Errorf("genres = %v", genres)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM genres WHERE name = 'Rock'`); n != 0 {
		t.Errorf("unused genre left = %d", n)
	}
	album, err := s.GetAlbum(ctx, got.AlbumID, "")
	if err != nil || album.SongCount != 2 || album.CoverTrackID != keep.ID {
		t.Errorf("album = %+v, %v", album, err)
	}
	if _, err := s.GetAlbum(ctx, keep.AlbumID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("old album = %v", err)
	}

	// Only a missing, untrashed track adopts the file of a live one.
	if err := s.AdoptFile(ctx, keep.ID, other.ID); !errors.Is(err, store.ErrConflict) {
		t.Errorf("live keep = %v", err)
	}
	if err := s.AdoptFile(ctx, keep.ID, keep.ID); !errors.Is(err, store.ErrConflict) {
		t.Errorf("self = %v", err)
	}
	if err := s.AdoptFile(ctx, "unknown", other.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown = %v", err)
	}
	if err := s.MarkTracksMissing(ctx, []string{keep.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.AddTrash(ctx, &model.TrashEntry{ID: "trash1", LibraryID: newLib.ID, OriginalPath: keep.Path, TrashPath: "x", TrackID: keep.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptFile(ctx, keep.ID, other.ID); !errors.Is(err, store.ErrConflict) {
		t.Errorf("trashed keep = %v", err)
	}
	if err := s.MarkTracksMissing(ctx, []string{other.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTrash(ctx, "trash1"); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptFile(ctx, keep.ID, other.ID); !errors.Is(err, store.ErrConflict) {
		t.Errorf("missing from = %v", err)
	}
}
