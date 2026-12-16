package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
	"rainy/internal/tags"
)

func TestDeleteRestoreRoundTripKeepsID(t *testing.T) {
	e := newEnv(t)
	rel := "示例歌手1/测试专辑2 (2019)/02 测试歌曲6.flac"
	tr := e.track(rel)
	if err := e.st.SetStarred(e.ctx, e.user.ID, "track", []string{tr.ID}, true); err != nil {
		t.Fatal(err)
	}

	res, err := e.svc.Delete(e.ctx, e.user, []string{tr.ID})
	if err != nil || len(res.Errors) != 0 || len(res.Updated) != 1 || !res.Updated[0].Missing {
		t.Fatalf("delete: %+v %v", res, err)
	}
	if e.exists(rel) || e.exists("示例歌手1/测试专辑2 (2019)/02 测试歌曲6.lrc") {
		t.Fatal("file or sidecar still in the library")
	}
	trash, err := e.svc.ListTrash(e.ctx)
	if err != nil || len(trash) != 1 {
		t.Fatalf("trash %+v %v", trash, err)
	}
	entry := trash[0]
	if entry.TrackID != tr.ID || entry.OriginalPath != rel || entry.Title != tr.Title || entry.DeletedBy != "editor" || entry.Size == 0 {
		t.Fatalf("entry %+v", entry)
	}
	trashed := filepath.Join(e.cfg.TrashDir(), filepath.FromSlash(entry.TrashPath))
	if !exists(trashed) || !exists(stem(trashed)+".lrc") {
		t.Fatalf("trashed file missing at %s", trashed)
	}
	if got, _ := e.st.GetTrack(e.ctx, tr.ID, ""); got == nil || !got.Missing {
		t.Fatal("track row must be kept and marked missing")
	}
	// Missing-track purge must not touch tracks whose file is in the trash.
	if n, err := e.svc.PurgeMissing(e.ctx, e.user, nil); err != nil || n != 0 {
		t.Fatalf("purge missing: %d %v", n, err)
	}
	// The doctor does not report trashed files as missing.
	sum, err := e.issueCounts(e.ctx)
	if err != nil || sum[IssueMissingFiles] != 0 {
		t.Fatalf("summary %v %v", sum, err)
	}

	res, err = e.svc.Restore(e.ctx, e.user, []string{entry.ID})
	if err != nil || len(res.Errors) != 0 {
		t.Fatalf("restore: %+v %v", res, err)
	}
	if !e.exists(rel) || !e.exists("示例歌手1/测试专辑2 (2019)/02 测试歌曲6.lrc") {
		t.Fatal("file not restored")
	}
	got := e.track(rel)
	if got.ID != tr.ID || got.Missing {
		t.Fatalf("restored track %+v", got)
	}
	if st, _ := e.st.GetTrack(e.ctx, tr.ID, e.user.ID); st == nil || !st.Starred {
		t.Fatal("annotations lost")
	}
	if trash, _ := e.svc.ListTrash(e.ctx); len(trash) != 0 {
		t.Fatal("trash entry not removed")
	}
	if exists(filepath.Join(e.cfg.TrashDir(), "1")) {
		t.Error("empty trash folders must be removed")
	}
	acts := e.logActions(tr.ID)
	if len(acts) != 2 || acts[0] != "restore" || acts[1] != "delete" {
		t.Fatalf("log %v", acts)
	}
}

func TestDeleteUniqueTrashNamesAndRestoreConflict(t *testing.T) {
	e := newEnv(t)
	rel := "Synthetic Artist 4/Synthetic Album 4/01 Synthetic Track 13.ogg"
	tr := e.track(rel)
	orig, _ := os.ReadFile(e.abs(rel))
	if _, err := e.svc.Delete(e.ctx, e.user, []string{tr.ID}); err != nil {
		t.Fatal(err)
	}
	trash, _ := e.svc.ListTrash(e.ctx)
	if len(trash) != 1 {
		t.Fatalf("trash %+v", trash)
	}
	first := trash[0].ID
	// A new file appears at the same path and is deleted too.
	if err := os.WriteFile(e.abs(rel), []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sc.RescanFiles(e.ctx, e.lib.ID, []string{rel}); err != nil {
		t.Fatal(err)
	}
	if res, err := e.svc.Delete(e.ctx, e.user, []string{e.track(rel).ID}); err != nil || len(res.Errors) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	trash, _ = e.svc.ListTrash(e.ctx)
	if len(trash) != 2 || trash[0].TrashPath == trash[1].TrashPath {
		t.Fatalf("trash names must be unique: %+v", trash)
	}
	// Occupy the original path: restoring is a conflict and keeps the trash entry.
	if err := os.WriteFile(e.abs(rel), []byte("third"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Restore(e.ctx, e.user, []string{first})
	if err != nil || len(res.Errors) != 1 {
		t.Fatalf("expected conflict: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(e.abs(rel)); string(b) != "third" {
		t.Fatal("restore overwrote a file")
	}
	if err := os.Remove(e.abs(rel)); err != nil {
		t.Fatal(err)
	}
	if res, err := e.svc.Restore(e.ctx, e.user, []string{first}); err != nil || len(res.Errors) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if b, _ := os.ReadFile(e.abs(rel)); string(b) != string(orig) {
		t.Fatal("wrong file restored")
	}
}

func TestReplacementAtTrashedTrackPathKeepsSeparateUserData(t *testing.T) {
	for _, mode := range []string{"new deletion", "legacy targeted scan", "legacy full scan"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnvAt(t, t.TempDir(), false)
			sc := scanner.New(e.st, e.bus, e.cfg)
			e.svc = newService(e.st, sc, nil, e.bus, e.cfg)
			const rel = "song.wav"
			writeSong := func(title string) {
				t.Helper()
				if err := os.WriteFile(e.abs(rel), silentWAV(), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := tags.Write(e.abs(rel), map[string][]string{"TITLE": {title}}); err != nil {
					t.Fatal(err)
				}
			}
			writeSong("Original")
			if _, err := sc.RescanFiles(e.ctx, e.lib.ID, []string{rel}); err != nil {
				t.Fatal(err)
			}
			original := e.track(rel)
			if err := e.st.SetStarred(e.ctx, e.user.ID, "track", []string{original.ID}, true); err != nil {
				t.Fatal(err)
			}
			if res, err := e.svc.Delete(e.ctx, e.user, []string{original.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("delete original: %+v %v", res, err)
			}
			entry := e.trashEntryFor(original.ID)
			if mode != "new deletion" {
				// Older deletions left the missing track row at its original path.
				if err := e.st.UpdateTrackPath(e.ctx, original.ID, rel); err != nil {
					t.Fatal(err)
				}
			}
			writeSong("Replacement")
			if mode == "legacy full scan" {
				if err := sc.Run(e.ctx, scanner.Options{Full: true}); err != nil {
					t.Fatal(err)
				}
			} else if _, err := sc.RescanFiles(e.ctx, e.lib.ID, []string{rel}); err != nil {
				t.Fatal(err)
			}
			replacement, err := e.st.GetTrack(e.ctx, e.track(rel).ID, e.user.ID)
			if err != nil || replacement.ID == original.ID || replacement.Starred || replacement.Title != "Replacement" {
				t.Fatalf("replacement track: %+v %v", replacement, err)
			}
			if res, err := e.svc.Delete(e.ctx, e.user, []string{replacement.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("delete replacement: %+v %v", res, err)
			}
			if n, err := e.svc.PurgeTrash(e.ctx, e.user, []string{e.trashEntryFor(replacement.ID).ID}); err != nil || n != 1 {
				t.Fatalf("purge replacement: %d %v", n, err)
			}
			res, err := e.svc.Restore(e.ctx, e.user, []string{entry.ID})
			if err != nil || len(res.Errors) != 0 || len(res.Updated) != 1 {
				t.Fatalf("restore original: %+v %v", res, err)
			}
			got := res.Updated[0]
			if got.ID != original.ID || !got.Starred || got.Missing || got.Title != "Original" {
				t.Fatalf("restored original: %+v", got)
			}
		})
	}
}

// interruptedRescan is the real scanner whose next targeted rescan fails once.
type interruptedRescan struct {
	*scanner.Scanner
	fail bool
}

func (s *interruptedRescan) RescanFiles(ctx context.Context, libraryID int64, paths []string) ([]model.Track, error) {
	if s.fail {
		s.fail = false
		return nil, errors.New("synthetic rescan failure")
	}
	return s.Scanner.RescanFiles(ctx, libraryID, paths)
}

// A restored track stays missing until a scan reads its file, so a quick scan
// finishes a restore whose targeted rescan did not index it (and its album).
func TestQuickScanFinishesInterruptedTrashRestore(t *testing.T) {
	for _, tc := range []struct {
		name, rel  string
		failRescan bool
	}{
		{"targeted rescan fails", "song.wav", true},
		{"name starts with a space", " song.wav", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnvAt(t, t.TempDir(), false)
			sc := &interruptedRescan{Scanner: scanner.New(e.st, e.bus, e.cfg)}
			e.svc = newService(e.st, sc, nil, e.bus, e.cfg)
			if err := os.WriteFile(e.abs(tc.rel), silentWAV(), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := tags.Write(e.abs(tc.rel), map[string][]string{
				"TITLE": {"Synthetic Single"}, "ARTIST": {"Synthetic Artist"}, "ALBUM": {"Synthetic Single Album"},
			}); err != nil {
				t.Fatal(err)
			}
			if err := sc.Run(e.ctx, scanner.Options{}); err != nil {
				t.Fatal(err)
			}
			original := e.track(tc.rel)
			if _, err := e.st.GetAlbum(e.ctx, original.AlbumID, ""); err != nil {
				t.Fatalf("album before delete: %v", err)
			}
			if res, err := e.svc.Delete(e.ctx, e.user, []string{original.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("delete: %+v %v", res, err)
			}
			entry := e.trashEntryFor(original.ID)

			sc.fail = tc.failRescan
			res, err := e.svc.Restore(e.ctx, e.user, []string{entry.ID})
			if err != nil || len(res.Errors) != 0 || len(res.Updated) != 1 {
				t.Fatalf("restore: %+v %v", res, err)
			}
			if got := res.Updated[0]; got.ID != original.ID || got.Path != tc.rel || got.Missing != tc.failRescan {
				t.Fatalf("restored track before quick scan: %+v", got)
			}

			if err := sc.Run(e.ctx, scanner.Options{}); err != nil {
				t.Fatal(err)
			}
			got, err := e.st.GetTrack(e.ctx, original.ID, "")
			if err != nil || got.Missing || got.Path != tc.rel || got.AlbumID != original.AlbumID {
				t.Fatalf("track after quick scan: %+v %v", got, err)
			}
			if _, err := e.st.GetAlbum(e.ctx, original.AlbumID, ""); err != nil {
				t.Fatalf("album after quick scan: %v", err)
			}
		})
	}
}

func TestPurgeTrashKeepsTrackReferencedByAnotherEntry(t *testing.T) {
	e := newEnvAt(t, t.TempDir(), false)
	const rel = "song.ogg"
	track := e.addFile(rel, "original")
	if err := e.st.SetStarred(e.ctx, e.user.ID, "track", []string{track.ID}, true); err != nil {
		t.Fatal(err)
	}
	if res, err := e.svc.Delete(e.ctx, e.user, []string{track.ID}); err != nil || len(res.Errors) != 0 {
		t.Fatalf("delete: %+v %v", res, err)
	}
	original := e.trashEntryFor(track.ID)
	if err := os.WriteFile(e.abs(rel), []byte("replacement"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Older versions could record two different trashed files under one track ID.
	duplicate := &model.TrashEntry{LibraryID: e.lib.ID, OriginalPath: rel, TrackID: track.ID}
	if err := e.svc.moveToTrash(e.ctx, e.lib, duplicate); err != nil {
		t.Fatal(err)
	}
	if n, err := e.svc.PurgeTrash(e.ctx, e.user, []string{duplicate.ID}); n != 1 || err != nil {
		t.Fatalf("purge duplicate: %d %v", n, err)
	}
	res, err := e.svc.Restore(e.ctx, e.user, []string{original.ID})
	if err != nil || len(res.Errors) != 0 || len(res.Updated) != 1 || res.Updated[0].ID != track.ID || !res.Updated[0].Starred {
		t.Fatalf("restore original: %+v %v", res, err)
	}
}

func TestRestoredTrackKeepsIdentityOnMoveWithSharedTrashID(t *testing.T) {
	for _, scan := range []string{"full", "targeted"} {
		t.Run(scan, func(t *testing.T) {
			e := newEnvAt(t, t.TempDir(), false)
			sc := scanner.New(e.st, e.bus, e.cfg)
			e.svc = newService(e.st, sc, nil, e.bus, e.cfg)
			const originalPath = "song.wav"
			const movedPath = "moved.wav"
			writeSong := func(title string) {
				t.Helper()
				if err := os.WriteFile(e.abs(originalPath), silentWAV(), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := tags.Write(e.abs(originalPath), map[string][]string{"TITLE": {title}}); err != nil {
					t.Fatal(err)
				}
			}
			writeSong("Original")
			if _, err := sc.RescanFiles(e.ctx, e.lib.ID, []string{originalPath}); err != nil {
				t.Fatal(err)
			}
			original := e.track(originalPath)
			if err := e.st.SetStarred(e.ctx, e.user.ID, "track", []string{original.ID}, true); err != nil {
				t.Fatal(err)
			}
			if res, err := e.svc.Delete(e.ctx, e.user, []string{original.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("delete original: %+v %v", res, err)
			}
			entry := e.trashEntryFor(original.ID)
			writeSong("Replacement")
			duplicate := &model.TrashEntry{LibraryID: e.lib.ID, OriginalPath: originalPath, TrackID: original.ID}
			if err := e.svc.moveToTrash(e.ctx, e.lib, duplicate); err != nil {
				t.Fatal(err)
			}
			if res, err := e.svc.Restore(e.ctx, e.user, []string{entry.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("restore original: %+v %v", res, err)
			}
			if err := os.Rename(e.abs(originalPath), e.abs(movedPath)); err != nil {
				t.Fatal(err)
			}
			// The second entry has no track ID, but the index still assigns its path
			// to the first song. Trying to restore now must leave both files alone.
			res, err := e.svc.Restore(e.ctx, e.user, []string{duplicate.ID})
			if err != nil || len(res.Errors) != 1 || len(res.Updated) != 0 ||
				!strings.Contains(res.Errors[0].Error, "another track is indexed") {
				t.Fatalf("restore before scan should report the indexed path conflict: %+v %v", res, err)
			}
			pending, err := e.st.GetTrash(e.ctx, duplicate.ID)
			if err != nil || pending.TrackID != "" {
				t.Fatalf("unlinked trash entry must remain: %+v %v", pending, err)
			}
			trashed := filepath.Join(e.cfg.TrashDir(), filepath.FromSlash(pending.TrashPath))
			if e.exists(originalPath) || !e.exists(movedPath) || !exists(trashed) {
				t.Fatal("conflicting restore changed the files' locations")
			}
			if scan == "full" {
				if err := sc.Run(e.ctx, scanner.Options{Full: true}); err != nil {
					t.Fatal(err)
				}
			} else if _, err := sc.RescanFiles(e.ctx, e.lib.ID, []string{originalPath, movedPath}); err != nil {
				t.Fatal(err)
			}
			res, err = e.svc.Restore(e.ctx, e.user, []string{duplicate.ID})
			if err != nil || len(res.Errors) != 0 || len(res.Updated) != 1 {
				t.Fatalf("restore replacement: %+v %v", res, err)
			}
			if got := res.Updated[0]; got.ID == original.ID || got.Starred || got.Title != "Replacement" {
				t.Errorf("restored replacement: %+v", got)
			}
			moved, err := e.st.GetTrack(e.ctx, original.ID, e.user.ID)
			if err != nil || moved.Missing || moved.Path != movedPath || !moved.Starred || moved.Title != "Original" {
				t.Errorf("moved original: %+v %v", moved, err)
			}
		})
	}
}

func TestRestoreFolderCoverWithoutTrackID(t *testing.T) {
	e := newEnvAt(t, t.TempDir(), false)
	const rel = "cover.png"
	if err := os.WriteFile(e.abs(rel), pngImage(t, 20, 20), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := &model.TrashEntry{LibraryID: e.lib.ID, OriginalPath: rel}
	if err := e.svc.moveToTrash(e.ctx, e.lib, entry); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Restore(e.ctx, e.user, []string{entry.ID})
	if err != nil || len(res.Errors) != 0 || len(res.Updated) != 0 || !e.exists(rel) {
		t.Fatalf("restore cover: %+v %v", res, err)
	}
	if _, err := e.st.GetTrash(e.ctx, entry.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("restored cover entry must be removed: %v", err)
	}
}

func TestTrashRestoreChecksAllSidecarDestinations(t *testing.T) {
	for _, conflict := range []string{"SONG.LRC", "song.cue"} {
		t.Run(conflict, func(t *testing.T) {
			e := newEnvAt(t, t.TempDir(), false)
			track := e.addFile("song.ogg", "audio")
			files := []string{"song.ogg", "song.lrc", "song.cue"}
			for _, name := range files[1:] {
				if err := os.WriteFile(e.abs(name), []byte(name), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if res, err := e.svc.Delete(e.ctx, e.user, []string{track.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("delete: %+v %v", res, err)
			}
			entry := e.trashEntryFor(track.ID)
			if err := os.WriteFile(e.abs(conflict), []byte("occupied"), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := e.svc.Restore(e.ctx, e.user, []string{entry.ID})
			if err != nil || len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error, strings.ToLower(conflict)) {
				t.Fatalf("expected sidecar conflict: %+v %v", res, err)
			}
			if e.exists("song.ogg") || string(mustRead(t, e.abs(conflict))) != "occupied" {
				t.Fatal("restore moved audio or changed the conflicting sidecar")
			}
			if _, err := e.st.GetTrash(e.ctx, entry.ID); err != nil {
				t.Fatalf("trash entry lost: %v", err)
			}
			trashDir := filepath.Dir(filepath.Join(e.cfg.TrashDir(), filepath.FromSlash(entry.TrashPath)))
			for _, name := range files {
				if !exists(filepath.Join(trashDir, name)) {
					t.Fatalf("%s left the trash during a failed restore", name)
				}
			}
			if err := os.Remove(e.abs(conflict)); err != nil {
				t.Fatal(err)
			}
			if res, err := e.svc.Restore(e.ctx, e.user, []string{entry.ID}); err != nil || len(res.Errors) != 0 {
				t.Fatalf("retry restore: %+v %v", res, err)
			}
			for _, name := range files[1:] {
				if got := string(mustRead(t, e.abs(name))); got != name {
					t.Errorf("restored %s: %q", name, got)
				}
			}
		})
	}
}

func TestPurgeTrashAndMissing(t *testing.T) {
	e := newEnv(t)
	a := e.track("Synthetic Artist 4/Synthetic Album 4/01 Synthetic Track 13.ogg")
	b := e.track("Synthetic Artist 4/Synthetic Album 4/02 Synthetic Track 14.ogg")
	c := e.track("Synthetic Artist 4/Synthetic Album 4/03 Synthetic Track 15.ogg")
	if _, err := e.svc.Delete(e.ctx, e.user, []string{a.ID, b.ID}); err != nil {
		t.Fatal(err)
	}
	trash, _ := e.svc.ListTrash(e.ctx)
	var aEntry string
	for _, en := range trash {
		if en.TrackID == a.ID {
			aEntry = en.ID
		}
	}
	n, err := e.svc.PurgeTrash(e.ctx, e.user, []string{aEntry})
	if err != nil || n != 1 {
		t.Fatalf("purge %d %v", n, err)
	}
	if _, err := e.st.GetTrack(e.ctx, a.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("purged track row must be deleted")
	}
	if _, err := e.st.GetTrack(e.ctx, b.ID, ""); err != nil {
		t.Fatal("other trashed track must be kept")
	}
	// Empty the whole trash.
	if n, err := e.svc.PurgeTrash(e.ctx, e.user, nil); err != nil || n != 1 {
		t.Fatalf("empty trash %d %v", n, err)
	}
	if exists(filepath.Join(e.cfg.TrashDir(), "1")) {
		t.Error("trash dirs left behind")
	}

	// A track whose file vanished outside Rainy.
	if err := os.Remove(e.abs(c.Path)); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkTracksMissing(e.ctx, []string{c.ID}, true); err != nil {
		t.Fatal(err)
	}
	sum, _ := e.issueCounts(e.ctx)
	if sum[IssueMissingFiles] != 1 {
		t.Fatalf("summary %v", sum)
	}
	if n, err := e.svc.PurgeMissing(e.ctx, e.user, []string{c.ID}); err != nil || n != 1 {
		t.Fatalf("purge missing %d %v", n, err)
	}
	if _, err := e.st.GetTrack(e.ctx, c.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("missing track not purged")
	}
}

// The songs a removed library keeps are not missing files: they wait for their files or a
// purge of the library, and purging missing files leaves them alone.
func TestPurgeMissingKeepsRemovedLibrarySongs(t *testing.T) {
	e := newEnv(t)
	if _, err := e.st.RemoveLibrary(e.ctx, e.lib.ID); err != nil {
		t.Fatal(err)
	}
	if sum, _ := e.issueCounts(e.ctx); sum[IssueMissingFiles] != 0 {
		t.Fatalf("summary %v", sum)
	}
	if n, err := e.svc.PurgeMissing(e.ctx, e.user, nil); err != nil || n != 0 {
		t.Fatalf("purge missing %d %v", n, err)
	}
	var kept int
	if err := e.st.DB().R.Get(&kept, `SELECT COUNT(*) FROM tracks WHERE library_id = ?`, e.lib.ID); err != nil || kept == 0 {
		t.Fatalf("kept %d %v", kept, err)
	}
}
