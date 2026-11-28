package scanner

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"rainy/internal/tags"
	"rainy/internal/util"
)

func TestAlbumDir(t *testing.T) {
	for dir, want := range map[string]string{
		"": "", "A/Album": "A/Album", "A/Album/CD1": "A/Album", "A/Album/Disc 2": "A/Album", "CD1": "", "A/Live CD": "A/Live CD",
	} {
		if got := albumDir(dir); got != want {
			t.Errorf("albumDir(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestInferAlbumArtists(t *testing.T) {
	row := func(id, dir, album, artist string, disc, track int) inferRow {
		return inferRow{ID: id, Path: dir + "/" + id, Dir: dir, Album: album, Artist: artist, ArtistID: util.ArtistID(artist),
			AlbumArtist: artist, AlbumArtistID: util.ArtistID(artist), AlbumID: util.AlbumID(artist, album),
			DiscNumber: disc, TrackNumber: track}
	}
	rows := []inferRow{
		row("solo1", "F/Own", "Own", "Solo", 1, 1), row("solo2", "F/Own", "Own", "solo", 1, 2),
		row("va1", "S/Album", "Album", "Alpha", 1, 1), row("va2", "S/Album", "album", "Beta", 1, 2),
		row("ft1", "D/Record", "Record", "Delta", 1, 1), row("ft2", "D/Record", "Record", "delta / Echo", 1, 2),
		row("cd1", "M/Set/CD1", "Set", "Golf", 1, 1), row("cd2", "M/Set/CD2", "Set", "Hotel", 2, 1),
		row("same1", "Singles", "Hits", "India", 0, 1), row("same2", "Singles", "Hits", "Juliet", 0, 1),
		row("unk1", "Loose", UnknownAlbum, "Kilo", 0, 0), row("unk2", "Loose", UnknownAlbum, "Lima", 0, 0),
		row("other1", "S/Album", "Other", "Mike", 1, 1),
	}
	got := map[string]string{}
	for _, c := range inferAlbumArtists(rows) {
		got[c.TrackID] = c.AlbumArtist
		if c.AlbumArtistID != util.ArtistID(c.AlbumArtist) {
			t.Errorf("%s: album artist id %q for %q", c.TrackID, c.AlbumArtistID, c.AlbumArtist)
		}
	}
	want := map[string]string{
		"va1": VariousArtist, "va2": VariousArtist, // two artists, nothing shared
		"ft2": "Delta",                             // every track starts with Delta (the first track's spelling wins)
		"cd1": VariousArtist, "cd2": VariousArtist, // per-disc folders form one album
	}
	if len(got) != len(want) {
		t.Fatalf("changes %v, want %v", got, want)
	}
	for id, name := range want {
		if got[id] != name {
			t.Errorf("%s: album artist %q, want %q", id, got[id], name)
		}
	}
	// Settled rows produce no changes.
	for i := range rows {
		if name, ok := got[rows[i].ID]; ok {
			rows[i].AlbumArtist, rows[i].AlbumArtistID, rows[i].AlbumID = name, util.ArtistID(name), util.AlbumID(name, rows[i].Album)
		}
	}
	if again := inferAlbumArtists(rows); len(again) != 0 {
		t.Fatalf("second pass changed %+v", again)
	}
}

// A scan merges an album whose tracks have no ALBUMARTIST and different artists into one
// album, keeps it on later scans, and regroups it when a tag edit changes the artists.
func TestScanInfersAlbumArtist(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "music", "Synthetic Artist 4", "Synthetic Album 4", "01 Synthetic Track 13.ogg")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("testdata/music missing (run: bash scripts/gen-testdata.sh)")
	}
	root := filepath.Join(t.TempDir(), "music")
	e := newEnvAt(t, root)
	files := []struct {
		rel, artist, title string
		track              int
	}{
		{"Split/Album/01.ogg", "Alpha", "One", 1},
		{"Split/Album/02.ogg", "Beta", "Two", 2},
		{"Split/Album/03.ogg", "Alpha / Charlie", "Three", 3},
		{"Solo/Own/01.ogg", "Delta", "Four", 1},
	}
	for _, f := range files {
		abs := e.abs(f.rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, data, 0o644); err != nil {
			t.Fatal(err)
		}
		album := "Album"
		if f.rel[:4] == "Solo" {
			album = "Own"
		}
		if err := tags.Write(abs, map[string][]string{"ARTIST": {f.artist}, "TITLE": {f.title}, "ALBUM": {album},
			"TRACKNUMBER": {strconv.Itoa(f.track)}, "ALBUMARTIST": {}, "COMPILATION": {}}); err != nil {
			t.Fatal(err)
		}
	}

	e.run(false)
	merged := util.AlbumID(VariousArtist, "Album")
	for _, f := range files[:3] {
		if tr := e.byPath(f.rel); tr.AlbumArtist != VariousArtist || tr.AlbumID != merged || tr.AlbumArtistTag != "" {
			t.Fatalf("%s: %+v", f.rel, tr)
		}
	}
	if al := e.album("Album"); al.ID != merged || al.SongCount != 3 || al.AlbumArtist != VariousArtist {
		t.Fatalf("merged album %+v", al)
	}
	if tr := e.byPath("Solo/Own/01.ogg"); tr.AlbumArtist != "Delta" || tr.AlbumID != util.AlbumID("Delta", "Own") {
		t.Fatalf("single-artist album changed: %+v", tr)
	}
	for _, artist := range []string{"Alpha", "Beta"} {
		as, err := e.st.AlbumsAppearsOn(e.ctx, util.ArtistID(artist), "")
		if err != nil || len(as) != 1 || as[0].ID != merged {
			t.Fatalf("%s appears on %+v, %v", artist, as, err)
		}
	}

	// Later scans leave the merged album alone.
	for _, full := range []bool{false, true} {
		if st := e.run(full); counts(st) != [4]int{} {
			t.Fatalf("rescan (full=%v) changed %+v", full, counts(st))
		}
	}
	if al := e.album("Album"); al.ID != merged || al.SongCount != 3 {
		t.Fatalf("merged album after rescans %+v", al)
	}

	// A tag edit makes Alpha the first artist of every track: the album becomes Alpha's.
	rel := files[1].rel
	if err := tags.Write(e.abs(rel), map[string][]string{"ARTIST": {"Alpha"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sc.RescanFiles(e.ctx, e.lib.ID, []string{rel}); err != nil {
		t.Fatal(err)
	}
	alpha := util.AlbumID("Alpha", "Album")
	for _, f := range files[:3] {
		if tr := e.byPath(f.rel); tr.AlbumArtist != "Alpha" || tr.AlbumID != alpha {
			t.Fatalf("after edit %s: %+v", f.rel, tr)
		}
	}
	if al := e.album("Album"); al.ID != alpha || al.SongCount != 3 {
		t.Fatalf("regrouped album %+v", al)
	}

	// An explicit ALBUMARTIST takes the track out of inference.
	if err := tags.Write(e.abs(rel), map[string][]string{"ALBUMARTIST": {"Beta"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sc.RescanFiles(e.ctx, e.lib.ID, []string{rel}); err != nil {
		t.Fatal(err)
	}
	if tr := e.byPath(rel); tr.AlbumArtist != "Beta" || tr.AlbumArtistTag != "Beta" || tr.AlbumID != util.AlbumID("Beta", "Album") {
		t.Fatalf("tagged track %+v", tr)
	}
	if tr := e.byPath(files[0].rel); tr.AlbumID != alpha {
		t.Fatalf("untagged track left %+v", tr)
	}
}
