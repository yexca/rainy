package store_test

import (
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// readingLibrary: an album of a Chinese band, one of a Japanese singer whose sort tags spell
// the name, and an English album called "You".
func readingLibrary(t *testing.T, s *store.Store) (*model.Library, []model.Track) {
	t.Helper()
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.mp3", title: "Live 重行", artist: "示例乐队", album: "Best 有音乐"},
		trk{path: "b/1.mp3", title: "テストきょうそう", artist: "見本玲央", album: "ショーケース"},
		trk{path: "c/1.mp3", title: "Zebra", artist: "Alpha", album: "You"},
	)
	ts[1].SortTitle, ts[1].SortArtist, ts[1].SortAlbumArtist, ts[1].SortAlbum = "", "Mihon, Reo", "ミホン レオ", "Showcase"
	ts[2].SortArtist = "Omega" // without ALBUMARTISTSORT, as many files are tagged
	if err := s.UpsertTracks(ctx, ts); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	return lib, ts
}

func TestSearchByReading(t *testing.T) {
	s := newStore(t)
	lib, _ := readingLibrary(t, s)
	cases := []struct {
		q                       string
		artists, albums, tracks []string
	}{
		// Each reading of 重, 行 and 乐 finds the names, whole or while they are typed.
		{"chonghang", nil, nil, []string{"Live 重行"}},
		{"zhongxing live", nil, nil, []string{"Live 重行"}},
		{"yinyue", nil, []string{"Best 有音乐"}, []string{"Live 重行"}},
		{"shili yued", []string{"示例乐队"}, []string{"Best 有音乐"}, []string{"Live 重行"}},
		// Kana, and the sort tags in Latin letters or kana, which also find the albums.
		{"tesuto kyosou", nil, nil, []string{"テストきょうそう"}},
		{"shokesu", nil, []string{"ショーケース"}, []string{"テストきょうそう"}},
		{"Mihon Reo", []string{"見本玲央"}, []string{"ショーケース"}, []string{"テストきょうそう"}},
		{"ミホン", []string{"見本玲央"}, []string{"ショーケース"}, []string{"テストきょうそう"}},
		{"showcase", nil, []string{"ショーケース"}, []string{"テストきょうそう"}},
		{"omega", []string{"Alpha"}, []string{"You"}, []string{"Zebra"}},
		// Names with the word itself come before those only read like it, whatever the sort order.
		{"you", nil, []string{"You", "Best 有音乐"}, []string{"Zebra", "Live 重行"}},
		{"hongxing", nil, nil, nil},
	}
	scoped := store.WithLibraryScope(ctx, []int64{lib.ID})
	for _, c := range cases {
		q := store.SearchQuery{Q: c.q, ArtistLimit: 10, AlbumLimit: 10, TrackLimit: 10}
		for name, cx := range map[string]func() (*store.SearchResult, error){
			"all":    func() (*store.SearchResult, error) { return s.Search(ctx, q) },
			"scoped": func() (*store.SearchResult, error) { return s.Search(scoped, q) },
		} {
			res, err := cx()
			if err != nil {
				t.Fatalf("%s (%s): %v", c.q, name, err)
			}
			artists := ids(res.Artists, func(a model.Artist) string { return a.Name })
			albums := ids(res.Albums, func(a model.Album) string { return a.Name })
			if !slices.Equal(artists, c.artists) || !slices.Equal(albums, c.albums) || !slices.Equal(trackTitles(res.Tracks), c.tracks) {
				t.Errorf("%s (%s): artists %q albums %q tracks %q", c.q, name, artists, albums, trackTitles(res.Tracks))
			}
		}
	}
	// The second page goes on where the first ended.
	res, err := s.Search(ctx, store.SearchQuery{Q: "you", AlbumOffset: 1, AlbumLimit: 1, TrackOffset: 1, TrackLimit: 1})
	if err != nil || len(res.Albums) != 1 || res.Albums[0].Name != "Best 有音乐" || len(res.Tracks) != 1 || res.Tracks[0].Title != "Live 重行" {
		t.Fatalf("second page %+v, %v", res, err)
	}
	// Filtered lists find the same names.
	if got, total := listTracks(t, s, store.TrackQuery{Q: "yinyue"}); total != 1 || got[0].Title != "Live 重行" {
		t.Fatalf("track list %v", trackTitles(got))
	}
	if got, total, err := s.ListArtists(ctx, store.ArtistQuery{Q: "yuedui", Limit: 5}); err != nil || total != 1 || got[0].Name != "示例乐队" {
		t.Fatalf("artist list %+v, %v", got, err)
	}
}

// Every write of a searched name also writes its readings.
func TestReadingsFollowNames(t *testing.T) {
	s := newStore(t)
	_, ts := readingLibrary(t, s)
	found := func(q string) []string {
		t.Helper()
		got, _ := listTracks(t, s, store.TrackQuery{Q: q})
		return trackTitles(got)
	}
	if err := s.UpdateTrackPath(ctx, ts[2].ID, "c/雨天.mp3"); err != nil {
		t.Fatal(err)
	}
	if got := found("yutian"); !slices.Equal(got, []string{"Zebra"}) {
		t.Fatalf("renamed file: %v", got)
	}
	if err := s.SetAlbumArtists(ctx, []store.AlbumArtistChange{{TrackID: ts[1].ID, AlbumArtist: "合辑", AlbumArtistID: "va", AlbumID: "x"}}); err != nil {
		t.Fatal(err)
	}
	if got := found("heji mihon"); !slices.Equal(got, []string{"テストきょうそう"}) {
		t.Fatalf("new album artist: %v", got)
	}
}

// The rows of an earlier version have no readings and no sort tags in search_text until the
// server starts, and keep their versions: those are part of the cover-art ids clients cache.
func TestRefreshSearch(t *testing.T) {
	s := newStore(t)
	_, ts := readingLibrary(t, s)
	type row struct {
		ID        string `db:"id"`
		Text      string `db:"search_text"`
		Readings  string `db:"search_readings"`
		UpdatedAt int64  `db:"updated_at"`
	}
	rows := func() (all []row) {
		t.Helper()
		if err := s.DB().R.SelectContext(ctx, &all, `SELECT id, search_text, search_readings, updated_at FROM tracks
			UNION ALL SELECT id, search_text, search_readings, updated_at FROM albums
			UNION ALL SELECT id, search_text, search_readings, updated_at FROM artists ORDER BY 1, 2`); err != nil {
			t.Fatal(err)
		}
		return all
	}
	want := rows()
	if len(want) != 3*len(ts) {
		t.Fatalf("%d rows", len(want))
	}
	reset := func() {
		t.Helper()
		for _, table := range []string{"tracks", "albums", "artists"} {
			if _, err := s.DB().W.ExecContext(ctx, `UPDATE `+table+` SET search_text = 'old', search_readings = ''`); err != nil {
				t.Fatal(err)
			}
		}
	}
	reset()
	if err := s.RefreshSearch(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rows(); !slices.Equal(got, want) {
		t.Fatalf("refreshed rows\n got %+v\nwant %+v", got, want)
	}
	// It runs once for each version of the rules.
	reset()
	if err := s.RefreshSearch(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rows(); got[0].Text != "old" {
		t.Fatalf("refreshed again: %+v", got[0])
	}
}
