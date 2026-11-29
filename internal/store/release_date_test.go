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
