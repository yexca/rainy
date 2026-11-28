package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"rainy/internal/config"
	"rainy/internal/db/dbtest"
	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/store"
)

// multiEnv is a scanner over several libraries, each in its own folder.
type multiEnv struct {
	t      *testing.T
	ctx    context.Context
	base   string
	st     *store.Store
	sc     *Scanner
	song   []byte // a synthetic audio file
	keeper []byte // another one
	user   string
}

func newMultiEnv(t *testing.T) *multiEnv {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "music", "Synthetic Artist 4", "Synthetic Album 4", "01 Synthetic Track 13.ogg")
	song, err := os.ReadFile(src)
	if err != nil {
		t.Skip("testdata/music missing (run: bash scripts/gen-testdata.sh)")
	}
	keeper, err := os.ReadFile(filepath.Join(filepath.Dir(src), "02 Synthetic Track 14.ogg"))
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(dbtest.New(t))
	cfg := config.Default()
	cfg.ScanInterval = 0
	ctx := context.Background()
	u := &model.User{Username: "listener", PasswordEnc: "synthetic"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	return &multiEnv{t: t, ctx: ctx, base: t.TempDir(), st: st, sc: New(st, events.NewBus(), cfg), song: song, keeper: keeper, user: u.ID}
}

// library creates a library over base/name with another song in keep.ogg, so that the
// library never looks unmounted when the test song leaves it.
func (e *multiEnv) library(name string) *model.Library {
	e.t.Helper()
	l := e.bare(name)
	if err := os.WriteFile(filepath.Join(l.Path, "keep.ogg"), e.keeper, 0o644); err != nil {
		e.t.Fatal(err)
	}
	return l
}

// bare creates a library over base/name (created when missing).
func (e *multiEnv) bare(name string) *model.Library {
	e.t.Helper()
	root := filepath.Join(e.base, name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		e.t.Fatal(err)
	}
	l := &model.Library{Name: name, Path: root}
	if err := e.st.CreateLibrary(e.ctx, l); err != nil {
		e.t.Fatal(err)
	}
	return l
}

func (e *multiEnv) write(rel string) {
	e.t.Helper()
	p := filepath.Join(e.base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, e.song, 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *multiEnv) remove(rel string) {
	e.t.Helper()
	if err := os.RemoveAll(filepath.Join(e.base, filepath.FromSlash(rel))); err != nil {
		e.t.Fatal(err)
	}
}

func (e *multiEnv) run(libraryID int64) Status {
	e.t.Helper()
	if err := e.sc.Run(e.ctx, Options{LibraryID: libraryID}); err != nil {
		e.t.Fatalf("Run(library %d): %v", libraryID, err)
	}
	return e.sc.Status()
}

func (e *multiEnv) track(lib *model.Library, rel string) *model.Track {
	e.t.Helper()
	tr, err := e.st.GetTrackByPath(e.ctx, lib.ID, rel)
	if err != nil {
		e.t.Fatalf("track %s in %s: %v", rel, lib.Name, err)
	}
	return tr
}

func (e *multiEnv) rows(lib *model.Library) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().R.Get(&n, `SELECT COUNT(*) FROM tracks WHERE library_id = ?`, lib.ID); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *multiEnv) star(id string) {
	e.t.Helper()
	if err := e.st.SetStarred(e.ctx, e.user, "track", []string{id}, true); err != nil {
		e.t.Fatal(err)
	}
}

func (e *multiEnv) starred(id string) bool {
	e.t.Helper()
	tr, err := e.st.GetTrack(e.ctx, id, e.user)
	return err == nil && tr.Starred
}

// A song moved from one library to another keeps its id and user data, whichever library
// the scan reads first.
func TestCrossLibraryMove(t *testing.T) {
	for _, sourceFirst := range []bool{true, false} {
		name := "destination scanned first"
		if sourceFirst {
			name = "source scanned first"
		}
		t.Run(name, func(t *testing.T) {
			e := newMultiEnv(t)
			var src, dst *model.Library
			if sourceFirst {
				src, dst = e.library("a"), e.library("b")
			} else {
				dst, src = e.library("a"), e.library("b")
			}
			e.write(src.Name + "/Album/song.ogg")
			e.run(0)
			id := e.track(src, "Album/song.ogg").ID
			e.star(id)

			e.remove(src.Name + "/Album")
			e.write(dst.Name + "/Elsewhere/Album/song.ogg")
			if st := e.run(0); st.Moved != 1 || st.Added != 0 || st.Removed != 0 {
				t.Fatalf("move: %+v", st)
			}
			if got := e.track(dst, "Elsewhere/Album/song.ogg"); got.ID != id || got.Missing || !e.starred(id) {
				t.Errorf("moved track = %+v, starred %v", got, e.starred(id))
			}
			if n := e.rows(src); n != 1 {
				t.Errorf("rows left in the source = %d, want only keep.ogg", n)
			}
		})
	}
}

// Separate library scans find the move too: the file deleted first (an added track takes
// over a missing one) or copied first (a vanished track takes over an unused live copy).
func TestCrossLibraryMoveAcrossScans(t *testing.T) {
	e := newMultiEnv(t)
	src, dst := e.library("a"), e.library("b")
	e.write("a/one.ogg")
	e.run(0)
	id := e.track(src, "one.ogg").ID
	e.star(id)

	// Deleted, source scanned; then copied, destination scanned.
	e.remove("a/one.ogg")
	if st := e.run(src.ID); st.Removed != 1 {
		t.Fatalf("delete: %+v", st)
	}
	e.write("b/one.ogg")
	if st := e.run(dst.ID); st.Moved != 1 || st.Added != 0 {
		t.Fatalf("appear: %+v", st)
	}
	if got := e.track(dst, "one.ogg"); got.ID != id || !e.starred(id) {
		t.Fatalf("after delete then copy = %+v", got)
	}

	// Copied, destination scanned (a copy: two songs); then deleted, source scanned.
	e.write("a/one.ogg")
	if err := os.Remove(filepath.Join(e.base, "b", "one.ogg")); err != nil {
		t.Fatal(err)
	}
	e.run(0) // back in a, same id
	if got := e.track(src, "one.ogg"); got.ID != id {
		t.Fatalf("moved back = %+v", got)
	}
	e.write("b/one.ogg")
	if st := e.run(dst.ID); st.Added != 1 || st.Moved != 0 {
		t.Fatalf("copy: %+v", st)
	}
	if e.track(dst, "one.ogg").ID == id {
		t.Fatal("a copy merged with the live original")
	}
	e.remove("a/one.ogg")
	if st := e.run(src.ID); st.Moved != 1 || st.Removed != 0 {
		t.Fatalf("delete original: %+v", st)
	}
	if got := e.track(dst, "one.ogg"); got.ID != id || !e.starred(id) {
		t.Errorf("after copy then delete = %+v", got)
	}
	if n := e.rows(src); n != 1 {
		t.Errorf("rows left in the source = %d, want only keep.ogg", n)
	}
}

// Copies never merge: a live copy keeps its own id, and a copy someone already used keeps
// it even after the other one is deleted.
func TestCopyDoesNotMerge(t *testing.T) {
	e := newMultiEnv(t)
	a, b := e.library("a"), e.library("b")
	e.write("a/one.ogg")
	e.write("b/one.ogg")
	e.run(0)
	ida, idb := e.track(a, "one.ogg").ID, e.track(b, "one.ogg").ID
	if ida == idb {
		t.Fatal("two copies share an id")
	}
	e.star(ida)
	e.star(idb)
	e.remove("a/one.ogg")
	if st := e.run(0); st.Removed != 1 || st.Moved != 0 {
		t.Fatalf("delete one copy: %+v", st)
	}
	if got := e.track(b, "one.ogg"); got.ID != idb {
		t.Errorf("used copy = %+v", got)
	}
	if got, _ := e.st.GetTrack(e.ctx, ida, ""); got == nil || !got.Missing {
		t.Errorf("deleted copy = %+v", got)
	}
}

// A removed library keeps its songs as missing tracks; adding its folder again restores it,
// and the songs come back with their ids.
func TestRemoveThenAddSamePath(t *testing.T) {
	e := newMultiEnv(t)
	lib := e.bare("music")
	e.write("music/Album/one.ogg")
	e.run(0)
	id := e.track(lib, "Album/one.ogg").ID
	e.star(id)
	if err := e.sc.RemoveLibrary(e.ctx, lib.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.st.GetTrack(e.ctx, id, ""); got == nil || !got.Missing {
		t.Fatalf("removed library's track = %+v", got)
	}
	// A scan of every library leaves the removed one alone.
	e.run(0)
	if got, _ := e.st.GetTrack(e.ctx, id, ""); got == nil || !got.Missing {
		t.Fatalf("after a scan = %+v", got)
	}
	restored := &model.Library{ID: lib.ID, Name: "music"}
	if err := e.st.RestoreLibrary(e.ctx, restored); err != nil {
		t.Fatal(err)
	}
	if st := e.run(lib.ID); st.Added != 0 || st.Updated != 1 {
		t.Fatalf("restore scan: %+v", st)
	}
	if got := e.track(lib, "Album/one.ogg"); got.ID != id || got.Missing || !e.starred(id) {
		t.Errorf("restored track = %+v", got)
	}
}

// Music re-added under new folders after its library was removed takes over the old ids,
// and the removed library goes away once every song moved out of it.
func TestRemovedLibrarySongsMoveToNewLibraries(t *testing.T) {
	e := newMultiEnv(t)
	old := e.bare("music")
	e.write("music/Rock/one.ogg")
	e.write("music/Jazz/two.ogg")
	e.run(0)
	one, two := e.track(old, "Rock/one.ogg").ID, e.track(old, "Jazz/two.ogg").ID
	e.star(one)
	if err := e.sc.RemoveLibrary(e.ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	rock := &model.Library{Name: "rock", Path: filepath.Join(e.base, "music", "Rock")}
	if err := e.st.CreateLibrary(e.ctx, rock); err != nil {
		t.Fatal(err)
	}
	if st := e.run(rock.ID); st.Moved != 1 || st.Added != 0 {
		t.Fatalf("first new library: %+v", st)
	}
	if got := e.track(rock, "one.ogg"); got.ID != one || !e.starred(one) {
		t.Errorf("rock track = %+v", got)
	}
	if _, err := e.st.GetLibraryWithRemoved(e.ctx, old.ID); err != nil {
		t.Fatalf("the removed library still keeps a song: %v", err)
	}
	jazz := &model.Library{Name: "jazz", Path: filepath.Join(e.base, "music", "Jazz")}
	if err := e.st.CreateLibrary(e.ctx, jazz); err != nil {
		t.Fatal(err)
	}
	e.run(jazz.ID)
	if got := e.track(jazz, "two.ogg"); got.ID != two {
		t.Errorf("jazz track = %+v", got)
	}
	if _, err := e.st.GetLibraryWithRemoved(e.ctx, old.ID); err == nil {
		t.Error("the empty removed library was kept")
	}
}

// Removing a library whose songs already have unused copies in another library moves the
// identities over at once; a library left empty is deleted.
func TestRemoveLibraryAdoptsUnusedCopies(t *testing.T) {
	e := newMultiEnv(t)
	old, other := e.library("old"), e.library("new")
	e.write("old/one.ogg")
	e.run(0)
	id := e.track(old, "one.ogg").ID
	e.star(id)
	e.write("new/one.ogg")
	e.run(0)
	if err := e.sc.RemoveLibrary(e.ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.track(other, "one.ogg"); got.ID != id || !e.starred(id) {
		t.Errorf("copy = %+v", got)
	}
	if _, err := e.st.GetLibraryWithRemoved(e.ctx, old.ID); err == nil {
		t.Error("the empty removed library was kept")
	}
}

// Changing a library's folder to one with another layout keeps the ids (moved files inside
// one library).
func TestLibraryPathChangeKeepsIDs(t *testing.T) {
	e := newMultiEnv(t)
	lib := e.bare("before")
	e.write("before/Album/one.ogg")
	e.run(0)
	id := e.track(lib, "Album/one.ogg").ID
	e.write("after/Artist/Album/one.ogg")
	lib.Path = filepath.Join(e.base, "after")
	if err := e.st.UpdateLibrary(e.ctx, lib); err != nil {
		t.Fatal(err)
	}
	if st := e.run(lib.ID); st.Moved != 1 || st.Added != 0 || st.Removed != 0 {
		t.Fatalf("path change: %+v", st)
	}
	if got := e.track(lib, "Artist/Album/one.ogg"); got.ID != id {
		t.Errorf("track = %+v", got)
	}
}

// A file saved through RescanFiles (an upload) into another library takes over the id of
// the matching song of a removed library, and RescanFiles returns it under that id. A
// trashed track never adopts a file.
func TestRescanFilesAdoptsAcrossLibraries(t *testing.T) {
	e := newMultiEnv(t)
	old, other := e.library("old"), e.library("new")
	e.write("old/one.ogg")
	e.write("old/two.ogg")
	e.run(0)
	one, two := e.track(old, "one.ogg").ID, e.track(old, "two.ogg").ID
	if err := e.st.AddTrash(e.ctx, &model.TrashEntry{ID: "trash-two", LibraryID: old.ID, OriginalPath: "two.ogg", TrashPath: "x", TrackID: two}); err != nil {
		t.Fatal(err)
	}
	e.star(one)
	if err := e.sc.RemoveLibrary(e.ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	// "two" is trashed and kept as a row, so the library stays.
	e.write("new/Uploads/one.ogg")
	e.write("new/Uploads/two.ogg")
	got, err := e.sc.RescanFiles(e.ctx, other.ID, []string{"Uploads/one.ogg", "Uploads/two.ogg"})
	if err != nil || len(got) != 2 {
		t.Fatalf("rescan = %+v, %v", got, err)
	}
	// Both files match "one" by size, duration and title; the first by path adopts it.
	if got[0].ID != one || got[1].ID == one || got[1].ID == two || !e.starred(one) {
		t.Errorf("rescanned = %s, %s (want %s first, %s never)", got[0].ID, got[1].ID, one, two)
	}
	if tr, _ := e.st.GetTrack(e.ctx, two, ""); tr == nil || !tr.Missing || tr.LibraryID != old.ID {
		t.Errorf("trashed track = %+v", tr)
	}
}
