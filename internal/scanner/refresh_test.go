package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/tags"
	"rainy/internal/util"
)

// refreshEnv is two libraries, "one" and "two", of small tagged songs.
type refreshEnv struct {
	*multiEnv
	one, two *model.Library
	writes   int
}

func newRefreshEnv(t *testing.T) *refreshEnv {
	t.Helper()
	e := &refreshEnv{multiEnv: newMultiEnv(t)}
	e.one, e.two = e.bare("one"), e.bare("two")
	e.tagged("one/Artist 1/Album 1/01.ogg", "Artist 1", "Album 1", "Song 1", "Genre 1", nil)
	e.tagged("one/Artist 1/Album 1/02.ogg", "Artist 1", "Album 1", "Song 2", "Genre 1", nil)
	e.tagged("one/Artist 2/Album 2/01.ogg", "Artist 2", "Album 2", "Song 3", "Genre 2", nil)
	e.tagged("one/Artist 3/Album 3/01.ogg", "Artist 3", "Album 3", "Song 4", "Genre 3", nil)
	e.tagged("one/Shared/Mix/01.ogg", "Artist 4", "Mix", "Song 5", "Genre 1", map[string][]string{"ALBUMARTIST": {}})
	e.tagged("two/Artist 5/Album 5/01.ogg", "Artist 5", "Album 5", "Song 6", "Genre 1", nil)
	e.run(0)
	return e
}

// tagged writes a song with the given tags (the album artist is the artist unless more says
// otherwise) and an mtime of its own, so quick scans see every write.
func (e *refreshEnv) tagged(rel, artist, album, title, genre string, more map[string][]string) {
	e.t.Helper()
	e.write(rel)
	tg := map[string][]string{"ARTIST": {artist}, "ALBUMARTIST": {artist}, "ALBUM": {album}, "TITLE": {title}, "GENRE": {genre},
		"TRACKNUMBER": {strings.TrimSuffix(filepath.Base(rel), ".ogg")}, "COMPILATION": {}}
	for k, v := range more {
		tg[k] = v
	}
	p := filepath.Join(e.base, filepath.FromSlash(rel))
	if err := tags.Write(p, tg); err != nil {
		e.t.Fatal(err)
	}
	e.writes++
	mtime := time.Now().Add(time.Duration(e.writes) * time.Second)
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		e.t.Fatal(err)
	}
}

func (e *refreshEnv) sidecar(rel, text string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.base, filepath.FromSlash(rel)), []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *refreshEnv) move(from, to string) {
	e.t.Helper()
	dst := filepath.Join(e.base, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(e.base, filepath.FromSlash(from)), dst); err != nil {
		e.t.Fatal(err)
	}
}

func (e *refreshEnv) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().W.ExecContext(e.ctx, q, args...); err != nil {
		e.t.Fatal(err)
	}
}

// addOrphan stores an artist without tracks: RefreshAll deletes it, a targeted refresh of
// other artists leaves it. dropOrphan removes it and reports whether it was still there.
func (e *refreshEnv) addOrphan() {
	e.t.Helper()
	e.exec(`INSERT INTO artists (id, name, sort_name, index_key, created_at, updated_at) VALUES ('orphan', 'Orphan', 'orphan', 'O', 1, 1)`)
}

func (e *refreshEnv) dropOrphan() bool {
	e.t.Helper()
	res, err := e.st.DB().W.ExecContext(e.ctx, `DELETE FROM artists WHERE id = 'orphan'`)
	if err != nil {
		e.t.Fatal(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		e.t.Fatal(err)
	}
	return n > 0
}

// aggregates lists every stored album, artist and genre, one line each.
func (e *refreshEnv) aggregates() string {
	e.t.Helper()
	var out []string
	for _, table := range []string{"albums", "artists", "genres"} {
		rows, err := e.st.DB().R.QueryxContext(e.ctx, `SELECT * FROM `+table+` ORDER BY id`)
		if err != nil {
			e.t.Fatal(err)
		}
		for rows.Next() {
			row := map[string]any{}
			if err := rows.MapScan(row); err != nil {
				e.t.Fatal(err)
			}
			out = append(out, fmt.Sprint(table, " ", row)) // maps print in key order
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			e.t.Fatal(err)
		}
	}
	return strings.Join(out, "\n")
}

// checkAggregates fails when a RefreshAll changes any stored aggregate.
func (e *refreshEnv) checkAggregates() {
	e.t.Helper()
	got := e.aggregates()
	if err := e.st.RefreshAll(e.ctx); err != nil {
		e.t.Fatal(err)
	}
	if want := e.aggregates(); got != want {
		e.t.Errorf("aggregates after the scan:\n%s\nafter RefreshAll:\n%s", got, want)
	}
}

// scanReason runs a quick scan and returns the reason of its last library event.
func (e *refreshEnv) scanReason() (string, error) {
	e.t.Helper()
	sub, cancel := e.sc.bus.Subscribe()
	defer cancel()
	err := e.sc.Run(e.ctx, Options{})
	reason := ""
	for len(sub) > 0 {
		if ev := <-sub; ev.Type == events.TypeLibrary {
			reason = ev.Data.(events.LibraryData).Reason
		}
	}
	return reason, err
}

// A quick scan refreshes only the albums and artists it touched, and leaves the same
// aggregates as a refresh of all of them.
func TestQuickScanRefreshesTouched(t *testing.T) {
	e := newRefreshEnv(t)
	release := map[string][]string{"MUSICBRAINZ_ALBUMID": {"00000000-0000-4000-8000-000000000001"}}
	steps := []struct {
		name   string
		change func()
		want   [4]int // added, updated, removed, moved
	}{
		{"song added", func() {
			e.tagged("one/Artist 6/Album 6/01.ogg", "Artist 6", "Album 6", "Song 7", "Genre 6", nil)
		}, [4]int{1, 0, 0, 0}},
		{"album and artist edited", func() {
			e.tagged("one/Artist 2/Album 2/01.ogg", "Artist 7", "Album 7", "Song 3", "Genre 7", nil)
		}, [4]int{0, 1, 0, 0}},
		{"one of two songs leaves its album", func() {
			e.tagged("one/Artist 1/Album 1/02.ogg", "Artist 1", "Album 8", "Song 2", "Genre 1", nil)
		}, [4]int{0, 1, 0, 0}},
		{"second artist joins an untagged album", func() {
			e.tagged("one/Shared/Mix/02.ogg", "Artist 8", "Mix", "Song 8", "Genre 1", map[string][]string{"ALBUMARTIST": {}})
		}, [4]int{1, 0, 0, 0}},
		{"song with a guest added", func() {
			e.tagged("one/Duo/01.ogg", "Artist 4", "Duo", "Song 12", "Genre 1", map[string][]string{"ALBUMARTIST": {}})
			e.tagged("one/Duo/02.ogg", "", "Duo", "Song 13", "Genre 1", map[string][]string{"ARTIST": {"Artist 4", "Artist 12"}, "ALBUMARTIST": {}})
		}, [4]int{2, 0, 0, 0}},
		{"third artist regroups the guest's album", func() {
			e.tagged("one/Duo/03.ogg", "Artist 8", "Duo", "Song 14", "Genre 1", map[string][]string{"ALBUMARTIST": {}})
		}, [4]int{1, 0, 0, 0}},
		{"release across libraries", func() {
			e.tagged("one/Release/01.ogg", "Artist 3", "Album 9", "Song 9", "Genre 1", release)
			e.tagged("two/Release/02.ogg", "Artist 5", "Album 9", "Song 10", "Genre 1", release)
		}, [4]int{2, 0, 0, 0}},
		{"lyrics file added", func() { e.sidecar("one/Artist 3/Album 3/01.lrc", "[00:00.00]line") }, [4]int{0, 1, 0, 0}},
		{"cue sheet added", func() {
			e.sidecar("one/Artist 3/Album 3/01.cue", "FILE \"01.ogg\" WAVE\nTRACK 01 AUDIO\nTITLE \"Part 1\"\nINDEX 01 00:00:00\n")
		}, [4]int{0, 1, 0, 0}},
		{"folder moved", func() { e.move("one/Artist 3/Album 3", "one/Moved/Album 3") }, [4]int{0, 0, 0, 1}},
		{"song moved with new tags of the same length", func() {
			e.remove("one/Artist 2/Album 2/01.ogg")
			e.tagged("one/Moved/Album 4/01.ogg", "Artist 0", "Album 4", "Song 3", "Genre 4", nil)
		}, [4]int{0, 0, 0, 1}},
		{"copy with other tags in another library", func() {
			e.tagged("two/Copy/01.ogg", "Artist 8", "Album 0", "Song 3", "Genre 0", nil)
		}, [4]int{1, 0, 0, 0}},
		{"copy takes over from the removed song", func() { e.remove("one/Moved/Album 4/01.ogg") }, [4]int{0, 0, 0, 1}},
		{"song moved to a library scanned later", func() { e.move("one/Moved/Album 3/01.ogg", "two/Album 3/01.ogg") }, [4]int{0, 0, 0, 1}},
		{"song moved to a library scanned earlier", func() { e.move("two/Artist 5/Album 5/01.ogg", "one/Album 5/01.ogg") }, [4]int{0, 0, 0, 1}},
		{"song credited to an alias", func() {
			if err := e.st.SetArtistAliases(e.ctx, util.ArtistID("Artist 1"), "Artist 1", []string{"Artist 9"}, ""); err != nil {
				t.Fatal(err)
			}
			e.tagged("two/Artist 9/Album 10/01.ogg", "Artist 9", "Album 10", "Song 11", "Genre 1", nil)
		}, [4]int{1, 0, 0, 0}},
		{"song leaves an alias", func() {
			e.tagged("two/Artist 9/Album 10/01.ogg", "Artist 10", "Album 10", "Song 11", "Genre 1", nil)
		}, [4]int{0, 1, 0, 0}},
		{"song returns to an alias", func() {
			e.tagged("two/Artist 9/Album 10/01.ogg", "Artist 9", "Album 10", "Song 11", "Genre 1", nil)
		}, [4]int{0, 1, 0, 0}},
		{"last song of an album removed", func() { e.remove("two/Artist 9/Album 10/01.ogg") }, [4]int{0, 0, 1, 0}},
		{"last song of an artist removed", func() { e.remove("one/Artist 6/Album 6/01.ogg") }, [4]int{0, 0, 1, 0}},
	}
	for _, step := range steps {
		step.change()
		e.addOrphan()
		st := e.run(0)
		if got := counts(st); got[0] != step.want[0] || got[2] != step.want[2] || got[3] != step.want[3] || got[1] < step.want[1] {
			t.Errorf("%s: counts %v, want %v", step.name, got, step.want) // album grouping may add updates
		}
		if !e.dropOrphan() {
			t.Errorf("%s: the scan refreshed every artist", step.name)
		}
		e.checkAggregates()
		if t.Failed() {
			t.Fatalf("after %q", step.name)
		}
	}
	if a, err := e.st.GetArtist(e.ctx, util.ArtistID("Artist 9"), ""); err != nil || a.ID != util.ArtistID("Artist 1") {
		t.Errorf("the alias resolves to %+v, %v", a, err)
	}

	// Without a change nothing is refreshed.
	e.addOrphan()
	if reason, err := e.scanReason(); err != nil || reason != events.ReasonScanUnchanged || !e.dropOrphan() {
		t.Errorf("scan without a change: reason %q, %v", reason, err)
	}
}

// When a scan fails after it stored rows, every aggregate is refreshed: by the same scan when
// only one library failed, by the next one when the refresh itself failed, even if that scan
// finds no change.
func TestFailedScanRefreshesAll(t *testing.T) {
	abort := func(on, when string) string {
		return `CREATE TRIGGER synthetic_failure BEFORE ` + on + ` WHEN ` + when + ` BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END`
	}
	for _, c := range []struct {
		name, trigger  string
		repairedAtOnce bool
	}{
		{"library scan fails", abort(`UPDATE OF missing ON tracks`, `NEW.missing = 1`), true},
		{"album refresh fails", abort(`INSERT ON albums`, `NEW.name = 'Album 6'`), false},
		{"artist refresh fails", abort(`INSERT ON artists`, `NEW.name = 'Artist 6'`), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newRefreshEnv(t)
			e.tagged("one/Artist 6/Album 6/01.ogg", "Artist 6", "Album 6", "Song 7", "Genre 6", nil)
			e.tagged("one/Artist 2/Album 2/01.ogg", "Artist 7", "Album 7", "Song 3", "Genre 7", nil)
			e.remove("one/Artist 3/Album 3/01.ogg")
			e.exec(c.trigger)
			if reason, err := e.scanReason(); err == nil || reason != events.ReasonScan {
				t.Fatalf("failing scan: reason %q, %v", reason, err)
			}
			e.exec(`DROP TRIGGER synthetic_failure`)
			if c.repairedAtOnce {
				e.checkAggregates()
				return
			}
			if !e.st.AggregatesStale(e.ctx) {
				t.Fatal("aggregates count as up to date after a failed refresh")
			}
			reason, err := e.scanReason()
			if err != nil || reason != events.ReasonScan || counts(e.sc.Status()) != [4]int{} {
				t.Fatalf("next scan: reason %q, counts %v, %v", reason, counts(e.sc.Status()), err)
			}
			e.checkAggregates()
			if reason, err := e.scanReason(); err != nil || reason != events.ReasonScanUnchanged {
				t.Fatalf("scan after the repair: reason %q, %v", reason, err)
			}
		})
	}
}

// cancelledWhen is a context that counts as cancelled once when reports true.
type cancelledWhen struct {
	context.Context
	when func() bool
}

func (c cancelledWhen) Err() error {
	if c.when() {
		return context.Canceled
	}
	return nil
}

// A scan cancelled after it stored rows leaves the refresh of every aggregate to the next one,
// whether it stops within a library or between two.
func TestCancelledScanRefreshesAll(t *testing.T) {
	for _, c := range []struct {
		name string
		stop string // a track count that is 1 once the scan came far enough
	}{
		{"within a library", `SELECT COUNT(*) FROM tracks WHERE path = 'Artist 6/Album 6/01.ogg'`},
		{"between libraries", `SELECT COUNT(*) FROM tracks WHERE path = 'Artist 3/Album 3/01.ogg' AND missing = 1`},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newRefreshEnv(t)
			e.tagged("one/Artist 6/Album 6/01.ogg", "Artist 6", "Album 6", "Song 7", "Genre 6", nil)
			e.remove("one/Artist 3/Album 3/01.ogg") // marked missing after the new song is stored
			reached := func() bool {
				var n int
				return e.st.DB().R.Get(&n, c.stop) == nil && n == 1
			}
			e.sc.dbMu.Lock()
			_, err := e.sc.scanAll(cancelledWhen{e.ctx, reached}, Options{})
			e.sc.dbMu.Unlock()
			if !errors.Is(err, context.Canceled) || !reached() {
				t.Fatalf("cancelled scan: %v, stopped where intended: %v", err, reached())
			}
			if _, err := e.st.GetArtist(e.ctx, util.ArtistID("Artist 6"), ""); err == nil {
				t.Fatal("the cancelled scan refreshed the aggregates")
			}
			if !e.st.AggregatesStale(e.ctx) {
				t.Fatal("aggregates count as up to date after a cancelled scan")
			}
			if reason, err := e.scanReason(); err != nil || reason != events.ReasonScan {
				t.Fatalf("next scan: reason %q, %v", reason, err)
			}
			if _, err := e.st.GetArtist(e.ctx, util.ArtistID("Artist 6"), ""); err != nil {
				t.Errorf("the artist of the stored song: %v", err)
			}
			e.checkAggregates()
		})
	}
}

// A rescan that fails after it stored rows has the next scan refresh every aggregate, and so
// does a change of the ignored articles, which sort names depend on.
func TestScanRefreshesStaleAggregates(t *testing.T) {
	e := newRefreshEnv(t)
	e.tagged("one/Artist 2/Album 2/01.ogg", "The Artist 7", "Album 7", "Song 3", "Genre 7", nil)
	e.exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON albums BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END`)
	if _, err := e.sc.RescanFiles(e.ctx, e.one.ID, []string{"Artist 2/Album 2/01.ogg"}); err == nil {
		t.Fatal("the rescan did not fail")
	}
	e.exec(`DROP TRIGGER synthetic_failure`)
	if reason, err := e.scanReason(); err != nil || reason != events.ReasonScan {
		t.Fatalf("scan after a failed rescan: reason %q, %v", reason, err)
	}
	e.checkAggregates()

	set := e.sc.settings(e.ctx)
	set.IgnoredArticles = "Le"
	if err := e.st.SaveSettings(e.ctx, set); err != nil {
		t.Fatal(err)
	}
	if reason, err := e.scanReason(); err != nil || reason != events.ReasonScan {
		t.Fatalf("scan after changing the ignored articles: reason %q, %v", reason, err)
	}
	if a, err := e.st.GetArtist(e.ctx, util.ArtistID("The Artist 7"), ""); err != nil || a.SortName != "the artist 7" {
		t.Errorf("artist after changing the ignored articles: %+v, %v", a, err)
	}
	e.checkAggregates()
}

// Many touched albums and artists are refreshed one by one only in a library large enough for
// that to be cheaper.
func TestFewTouched(t *testing.T) {
	e := newRefreshEnv(t)
	touch := func(n int) *scanResult {
		res := newScanResult()
		for i := range n {
			res.touch("", fmt.Sprint("artist-", i))
		}
		return &res
	}
	if !e.sc.fewTouched(e.ctx, touch(targetedMin)) {
		t.Error("a handful of artists refreshes the whole library")
	}
	if e.sc.fewTouched(e.ctx, touch(targetedMin+1)) {
		t.Error("most of a small library is refreshed one by one")
	}
	e.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO artists (id, name, sort_name, index_key, created_at, updated_at) SELECT 'artist-' || i, i, i, '#', 1, 1 FROM n`,
		(targetedMin+1)*targetedShare)
	if !e.sc.fewTouched(e.ctx, touch(targetedMin+1)) {
		t.Error("a small part of a large library refreshes all of it")
	}
}
