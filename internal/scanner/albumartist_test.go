package scanner

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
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

func TestGroupAlbums(t *testing.T) {
	row := func(id, dir, album, artist string, disc, track int) groupRow {
		return groupRow{ID: id, Path: dir + "/" + id, Dir: dir, Album: album, Artist: artist, ArtistID: util.ArtistID(artist),
			AlbumArtist: artist, AlbumArtistID: util.ArtistID(artist), AlbumID: util.AlbumID(artist, album),
			DiscNumber: disc, TrackNumber: track}
	}
	// mbz is a track with a MusicBrainz album id and the given ALBUMARTIST, as buildTrack stores it.
	mbz := func(id, dir, album, artist, tag, mbid string, track int) groupRow {
		r := row(id, dir, album, artist, 1, track)
		r.AlbumArtistTag, r.MbzAlbumID = tag, mbid
		if tag != "" {
			r.AlbumArtist, r.AlbumArtistID, r.AlbumID = tag, util.ArtistID(tag), util.AlbumID(tag, album)
		}
		return r
	}
	rows := []groupRow{
		row("solo1", "F/Own", "Own", "Solo", 1, 1), row("solo2", "F/Own", "Own", "solo", 1, 2),
		row("va1", "S/Album", "Album", "Alpha", 1, 1), row("va2", "S/Album", "album", "Beta", 1, 2),
		row("ft1", "D/Record", "Record", "Delta", 1, 1), row("ft2", "D/Record", "Record", "delta / Echo", 1, 2),
		row("cd1", "M/Set/CD1", "Set", "Golf", 1, 1), row("cd2", "M/Set/CD2", "Set", "Hotel", 2, 1),
		row("same1", "Singles", "Hits", "India", 0, 1), row("same2", "Singles", "Hits", "Juliet", 0, 1),
		row("unk1", "Loose", UnknownAlbum, "Kilo", 0, 0), row("unk2", "Loose", UnknownAlbum, "Lima", 0, 0),
		row("other1", "S/Album", "Other", "Mike", 1, 1),
		// One MusicBrainz release across two folders, tagged on one track only.
		mbz("live1", "P/Live", "Live", "Papa", "Papa", "mbz-live", 1), mbz("live2", "Q/Live", "live", "Quebec", "", "MBZ-LIVE", 2),
		// Two releases with the same album artist and name.
		mbz("orig1", "R/Hits", "Hits", "Romeo", "Romeo", "mbz-orig", 1), mbz("dlx1", "R/Hits (Deluxe)", "Hits", "Romeo", "Romeo", "mbz-dlx", 1),
		// A release without album artist tags by two artists, and one by a single artist.
		mbz("duo1", "T/Duo", "Duo", "Sierra", "", "mbz-duo", 1), mbz("duo2", "T/Duo", "Duo", "Tango", "", "mbz-duo", 2),
		mbz("uv1", "U/Pair", "Pair", "Uniform / Victor", "", "mbz-uv", 1),
	}
	type want struct{ albumArtist, albumID string }
	plain := func(aa, album string) want { return want{aa, util.AlbumID(aa, album)} }
	wants := map[string]want{
		// Folder groups: two artists with nothing shared; every track starting with Delta (the
		// first track's spelling wins); per-disc folders forming one album.
		"va1": plain(VariousArtist, "Album"), "va2": plain(VariousArtist, "album"),
		"ft2": plain("Delta", "Record"),
		"cd1": plain(VariousArtist, "Set"), "cd2": plain(VariousArtist, "Set"),
		// MusicBrainz groups: the tagged album artist; releases kept apart; no tags, two artists.
		"live2": plain("Papa", "Live"),
		"orig1": {"Romeo", util.HashID("album", "Romeo", "Hits", "mbz-orig")},
		"dlx1":  {"Romeo", util.HashID("album", "Romeo", "Hits", "mbz-dlx")},
		"duo1":  plain(VariousArtist, "Duo"), "duo2": plain(VariousArtist, "Duo"),
	}
	got := map[string]want{}
	for _, c := range groupAlbums(rows) {
		got[c.TrackID] = want{c.AlbumArtist, c.AlbumID}
		if c.AlbumArtistID != util.ArtistID(c.AlbumArtist) {
			t.Errorf("%s: album artist id %q for %q", c.TrackID, c.AlbumArtistID, c.AlbumArtist)
		}
	}
	if len(got) != len(wants) {
		t.Fatalf("changes %v, want %v", got, wants)
	}
	for id, w := range wants {
		if got[id] != w {
			t.Errorf("%s: %+v, want %+v", id, got[id], w)
		}
	}
	// Settled rows produce no changes.
	for i := range rows {
		if w, ok := got[rows[i].ID]; ok {
			rows[i].AlbumArtist, rows[i].AlbumArtistID, rows[i].AlbumID = w.albumArtist, util.ArtistID(w.albumArtist), w.albumID
		}
	}
	if again := groupAlbums(rows); len(again) != 0 {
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

// A scan puts the tracks of one MusicBrainz release into one album wherever they are, keeps
// two releases with the same album artist and name apart, and later scans leave both alone.
func TestScanGroupsByMusicBrainzAlbum(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "music", "Synthetic Artist 4", "Synthetic Album 4", "01 Synthetic Track 13.ogg")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("testdata/music missing (run: bash scripts/gen-testdata.sh)")
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "music"))
	write := func(rel string, tg map[string][]string) {
		t.Helper()
		abs := e.abs(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, data, 0o644); err != nil {
			t.Fatal(err)
		}
		tg["COMPILATION"] = []string{}
		if _, ok := tg["ALBUMARTIST"]; !ok {
			tg["ALBUMARTIST"] = []string{}
		}
		if err := tags.Write(abs, tg); err != nil {
			t.Fatal(err)
		}
	}
	one := func(s string) []string { return []string{s} }
	// One release split over two folders: one track tagged with the album artist, one not.
	write("Papa/Live/01.ogg", map[string][]string{"ARTIST": one("Papa"), "ALBUMARTIST": one("Papa"), "TITLE": one("Opening"),
		"ALBUM": one("Live"), "TRACKNUMBER": one("1"), "MUSICBRAINZ_ALBUMID": one("00000000-0000-4000-8000-000000000001")})
	write("Bonus/Live/02.ogg", map[string][]string{"ARTIST": one("Quebec"), "TITLE": one("Encore"),
		"ALBUM": one("Live"), "TRACKNUMBER": one("2"), "MUSICBRAINZ_ALBUMID": one("00000000-0000-4000-8000-000000000001")})
	// Two releases of the same album.
	write("Romeo/Hits/01.ogg", map[string][]string{"ARTIST": one("Romeo"), "ALBUMARTIST": one("Romeo"), "TITLE": one("Original"),
		"ALBUM": one("Hits"), "TRACKNUMBER": one("1"), "MUSICBRAINZ_ALBUMID": one("00000000-0000-4000-8000-000000000002")})
	write("Romeo/Hits (Deluxe)/01.ogg", map[string][]string{"ARTIST": one("Romeo"), "ALBUMARTIST": one("Romeo"), "TITLE": one("Remaster"),
		"ALBUM": one("Hits"), "TRACKNUMBER": one("1"), "MUSICBRAINZ_ALBUMID": one("00000000-0000-4000-8000-000000000003")})

	e.run(false)
	live := util.AlbumID("Papa", "Live")
	for _, rel := range []string{"Papa/Live/01.ogg", "Bonus/Live/02.ogg"} {
		if tr := e.byPath(rel); tr.AlbumArtist != "Papa" || tr.AlbumID != live {
			t.Fatalf("%s: %+v", rel, tr)
		}
	}
	if al, err := e.st.GetAlbum(e.ctx, live, ""); err != nil || al.SongCount != 2 {
		t.Fatalf("release across folders %+v, %v", al, err)
	}
	orig := util.HashID("album", "Romeo", "Hits", "00000000-0000-4000-8000-000000000002")
	dlx := util.HashID("album", "Romeo", "Hits", "00000000-0000-4000-8000-000000000003")
	if a, b := e.byPath("Romeo/Hits/01.ogg"), e.byPath("Romeo/Hits (Deluxe)/01.ogg"); a.AlbumID != orig || b.AlbumID != dlx {
		t.Fatalf("releases %s / %s, want %s / %s", a.AlbumID, b.AlbumID, orig, dlx)
	}
	as, _, err := e.st.ListAlbums(e.ctx, store.AlbumQuery{ArtistID: util.ArtistID("Romeo")})
	if err != nil || len(as) != 2 {
		t.Fatalf("Romeo's albums %+v, %v", as, err)
	}

	for _, full := range []bool{false, true} {
		if st := e.run(full); counts(st) != [4]int{} {
			t.Fatalf("rescan (full=%v) changed %+v", full, counts(st))
		}
	}

	// Removing the deluxe release gives the original back the plain album id.
	if err := os.Remove(e.abs("Romeo/Hits (Deluxe)/01.ogg")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sc.RescanFiles(e.ctx, e.lib.ID, []string{"Romeo/Hits (Deluxe)/01.ogg"}); err != nil {
		t.Fatal(err)
	}
	if tr := e.byPath("Romeo/Hits/01.ogg"); tr.AlbumID != util.AlbumID("Romeo", "Hits") {
		t.Fatalf("remaining release %+v", tr)
	}
}

// Each value of a multi-valued ARTIST tag becomes its own artist; one value is also split on
// the text separators of settings.artistSeparators (by default /, 、, &, …), never inside a
// name of settings.artistSplitExceptions, and not at all once the separators are cleared.
func TestScanSplitsArtists(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "music", "Synthetic Artist 4", "Synthetic Album 4", "01 Synthetic Track 13.ogg")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("testdata/music missing (run: bash scripts/gen-testdata.sh)")
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "music"))
	files := []struct {
		rel     string
		artists []string
		track   int
	}{
		{"Circle/Works/01.ogg", []string{"テスト歌手A", "テスト歌手B"}, 1},
		{"Circle/Works/02.ogg", []string{"テスト歌手A、テスト歌手B"}, 2},
		{"Band/Rock/01.ogg", []string{"Up/Down"}, 1},
		{"Band/Rock/02.ogg", []string{"Synthetic & Band"}, 2},
	}
	for _, f := range files {
		abs := e.abs(f.rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, data, 0o644); err != nil {
			t.Fatal(err)
		}
		aa := []string{"Circle"}
		if f.rel[:4] == "Band" {
			aa = nil
		}
		if err := tags.Write(abs, map[string][]string{"ARTIST": f.artists, "ALBUMARTIST": aa, "TITLE": {f.rel},
			"ALBUM": {"Works"}, "TRACKNUMBER": {strconv.Itoa(f.track)}, "COMPILATION": {}}); err != nil {
			t.Fatal(err)
		}
	}
	names := func(rel string) ([]string, string) {
		tr := e.byPath(rel)
		var out []string
		for _, a := range tr.Artists {
			out = append(out, a.Name)
		}
		return out, tr.Artist
	}
	songs := func(name string) int {
		ar, err := e.st.GetArtist(e.ctx, util.ArtistID(name), "")
		if err != nil {
			return 0
		}
		return ar.SongCount
	}

	e.run(false)
	if got, display := names("Circle/Works/01.ogg"); len(got) != 2 || got[0] != "テスト歌手A" || got[1] != "テスト歌手B" || display != "テスト歌手A / テスト歌手B" {
		t.Fatalf("multi-valued artists %q (%q)", got, display)
	}
	if got, display := names("Circle/Works/02.ogg"); len(got) != 2 || got[1] != "テスト歌手B" || display != "テスト歌手A、テスト歌手B" {
		t.Fatalf("default separators %q (%q)", got, display)
	}
	if got, _ := names("Band/Rock/01.ogg"); len(got) != 2 || got[0] != "Up" || got[1] != "Down" {
		t.Fatalf("Up/Down with the default separators = %q", got)
	}
	if got, _ := names("Band/Rock/02.ogg"); len(got) != 2 || got[0] != "Synthetic" || got[1] != "Band" {
		t.Fatalf("Synthetic & Band with the default separators = %q", got)
	}
	if songs("テスト歌手A") != 2 || songs("テスト歌手B") != 2 || songs("Circle") != 2 || songs("テスト歌手A / テスト歌手B") != 0 || songs("テスト歌手A、テスト歌手B") != 0 {
		t.Fatalf("song counts テスト歌手A %d, テスト歌手B %d, Circle %d", songs("テスト歌手A"), songs("テスト歌手B"), songs("Circle"))
	}

	set := model.DefaultSettings(0)
	set.ArtistSplitExceptions = "Synthetic & Band\nup/down"
	if err := e.st.SaveSettings(e.ctx, set); err != nil {
		t.Fatal(err)
	}
	e.run(true)
	if got, _ := names("Band/Rock/01.ogg"); len(got) != 1 || got[0] != "Up/Down" || songs("Up") != 0 {
		t.Fatalf("a listed Up/Down = %q", got)
	}
	if got, _ := names("Band/Rock/02.ogg"); len(got) != 1 || got[0] != "Synthetic & Band" || songs("Synthetic") != 0 {
		t.Fatalf("a listed name split: %q", got)
	}
	if got, _ := names("Circle/Works/02.ogg"); len(got) != 2 {
		t.Fatalf("other values still split: %q", got)
	}

	set.ArtistSeparators = ""
	if err := e.st.SaveSettings(e.ctx, set); err != nil {
		t.Fatal(err)
	}
	e.run(true)
	if got, _ := names("Circle/Works/02.ogg"); len(got) != 1 || got[0] != "テスト歌手A、テスト歌手B" {
		t.Fatalf("one value split without separators: %q", got)
	}
	if got, _ := names("Circle/Works/01.ogg"); len(got) != 2 {
		t.Fatalf("multi-valued artists without separators: %q", got)
	}
	if songs("テスト歌手A") != 1 || songs("テスト歌手B") != 1 || songs("テスト歌手A、テスト歌手B") != 1 {
		t.Fatalf("song counts without separators テスト歌手A %d, テスト歌手B %d", songs("テスト歌手A"), songs("テスト歌手B"))
	}
}
