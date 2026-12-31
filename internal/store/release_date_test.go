package store_test

import (
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// dated builds tracks of one album, one per raw DATE tag.
func dated(lib int64, album string, year int, dates ...string) []model.Track {
	out := make([]model.Track, len(dates))
	for i, d := range dates {
		out[i] = trk{path: album + "/" + string(rune('a'+i)) + ".flac", title: string(rune('a' + i)), artist: "Circle",
			album: album, year: year, track: i + 1}.build(lib)
		out[i].Date = d
	}
	return out
}

// Every read of a track gives its normalized date, else its year.
func TestTrackReleaseDate(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/path/to/music")
	ts := dated(lib.ID, "Spring", 2023, "2023.5.4", "2023-05", "unknown")
	if err := s.UpsertTracks(ctx, ts); err != nil {
		t.Fatal(err)
	}
	want := []string{"2023-05-04", "2023-05", "2023"}
	date := func(t model.Track) string { return t.ReleaseDate }
	if got, _ := listTracks(t, s, store.TrackQuery{Sort: "track"}); !slices.Equal(ids(got, date), want) || got[0].Date != "2023.5.4" {
		t.Errorf("listed = %v, raw date %q", ids(got, date), got[0].Date)
	}
	if got, err := s.GetTracks(ctx, ids(ts, func(t model.Track) string { return t.ID }), ""); err != nil || !slices.Equal(ids(got, date), want) {
		t.Errorf("by id = %v, %v", ids(got, date), err)
	}
	if got, err := s.GetTrack(ctx, ts[0].ID, ""); err != nil || got.ReleaseDate != want[0] {
		t.Errorf("one track = %+v, %v", got, err)
	}
}

// Songs count in their own year and albums in the album's; episodes count, missing files and
// years outside 1900-2099 don't, and a scope counts what it can read.
func TestListYears(t *testing.T) {
	s := newStore(t)
	lib, other := newLibrary(t, s, "/path/to/music"), newLibrary(t, s, "/path/to/other")
	if ys, err := s.ListYears(ctx); err != nil || ys == nil || len(ys) != 0 {
		t.Errorf("empty library = %v, %v", ys, err)
	}
	ts := upsert(t, s, lib.ID,
		trk{path: "Band/Record/1.flac", title: "One", artist: "Band", album: "Record", year: 2001},
		trk{path: "Band/Record/2.flac", title: "Two", artist: "Band", album: "Record", year: 2003},
		trk{path: "Shows/Example Show/1.mp3", title: "Episode", artist: "Host", album: "Example Show", year: 2003},
		trk{path: "Band/Early/1.flac", title: "First", artist: "Band", album: "Early", year: 1900},
		trk{path: "Band/Late/1.flac", title: "Last", artist: "Band", album: "Late", year: 2099},
		trk{path: "Band/Older/1.flac", title: "Older", artist: "Band", album: "Older", year: 1899},
		trk{path: "Band/Future/1.flac", title: "Future", artist: "Band", album: "Future", year: 2100},
		trk{path: "Band/Undated/1.flac", title: "Undated", artist: "Band", album: "Undated"},
		trk{path: "Band/Lost/1.flac", title: "Lost", artist: "Band", album: "Lost", year: 1980},
	)
	upsert(t, s, other.ID, trk{path: "Band/Record/3.flac", title: "Three", artist: "Band", album: "Record", year: 2005})
	if err := s.MarkTracksMissing(ctx, []string{ts[8].ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProgramFolder(ctx, lib.ID, "Shows"); err != nil {
		t.Fatal(err)
	}

	// Record is an album of 2005, the latest year of its songs, also where the song of 2005 is out of reach.
	want := []model.Year{{Year: 2099, SongCount: 1, AlbumCount: 1}, {Year: 2005, SongCount: 1, AlbumCount: 1},
		{Year: 2003, SongCount: 2, AlbumCount: 1}, {Year: 2001, SongCount: 1}, {Year: 1900, SongCount: 1, AlbumCount: 1}}
	if got, err := s.ListYears(ctx); err != nil || !slices.Equal(got, want) {
		t.Errorf("years = %+v, %v; want %+v", got, err, want)
	}
	want[1].SongCount = 0
	if got, err := s.ListYears(store.WithLibraryScope(ctx, []int64{lib.ID})); err != nil || !slices.Equal(got, want) {
		t.Errorf("years in the scope = %+v, %v; want %+v", got, err, want)
	}
	if got, err := s.ListYears(store.WithLibraryScope(ctx, nil)); err != nil || len(got) != 0 {
		t.Errorf("years without a library = %+v, %v", got, err)
	}
}

func TestAlbumReleaseDate(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/path/to/music")
	var ts []model.Track
	for _, a := range [][]model.Track{
		dated(lib.ID, "Spring", 2023, "2023.05.04", "2023/5/4", "2023-05-03"), // most common wins
		dated(lib.ID, "Autumn", 2023, "2023-10-29", "2023-10-28"),             // tie: the earliest
		dated(lib.ID, "Summer", 2023, "2023-08", "2023", "2023"),              // a year alone does not count
		dated(lib.ID, "Winter", 2023, "2023", "unknown", ""),                  // no date
		dated(lib.ID, "Mixed", 2023, "2022-12-30"),                            // not in the album's year
		dated(lib.ID, "Older", 2022, "2022-12-31"),
	} {
		ts = append(ts, a...)
	}
	ts[len(ts)-2].Year = 2023 // Mixed: year 2023 from YEAR, date from 2022
	if err := s.UpsertTracks(ctx, ts); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"Spring": "2023-05-04", "Autumn": "2023-10-28", "Summer": "2023-08", "Winter": "",
		"Mixed": "", "Older": "2022-12-31"}
	for name, date := range want {
		a, err := s.GetAlbum(ctx, util.AlbumID("Circle", name), "")
		if err != nil {
			t.Fatal(err)
		}
		if a.ReleaseDate != date {
			t.Errorf("%s: release date %q, want %q", name, a.ReleaseDate, date)
		}
	}

	names := func(as []model.Album) []string { return ids(as, func(a model.Album) string { return a.Name }) }
	as, _, err := s.ListAlbums(ctx, store.AlbumQuery{Sort: "year"})
	if err != nil {
		t.Fatal(err)
	}
	if got, w := names(as), []string{"Older", "Spring", "Summer", "Autumn", "Mixed", "Winter"}; !slices.Equal(got, w) {
		t.Errorf("by year = %v, want %v", got, w)
	}
	as, _, _ = s.ListAlbums(ctx, store.AlbumQuery{Sort: "year", Order: "desc"})
	if got, w := names(as), []string{"Autumn", "Summer", "Spring", "Mixed", "Winter", "Older"}; !slices.Equal(got, w) {
		t.Errorf("by year desc = %v, want %v", got, w)
	}
	as, _, _ = s.ListAlbums(ctx, store.AlbumQuery{Sort: "artist"})
	if got, w := names(as), []string{"Older", "Spring", "Summer", "Autumn", "Mixed", "Winter"}; !slices.Equal(got, w) {
		t.Errorf("by artist = %v, want %v", got, w)
	}

	// A tag edit that moves the date re-sorts the album after the next refresh.
	ts[0].Date, ts[1].Date, ts[2].Date = "2023-12-01", "2023-12-01", "2023-12-01"
	if err := s.UpsertTracks(ctx, ts[:3]); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAlbums(ctx, []string{util.AlbumID("Circle", "Spring")}); err != nil {
		t.Fatal(err)
	}
	as, _, _ = s.ListAlbums(ctx, store.AlbumQuery{Sort: "year"})
	if got, w := names(as), []string{"Older", "Summer", "Autumn", "Spring", "Mixed", "Winter"}; !slices.Equal(got, w) {
		t.Errorf("after the edit = %v, want %v", got, w)
	}
}
