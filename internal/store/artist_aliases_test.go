package store_test

import (
	"errors"
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// Merging an artist's other names links their songs to it while the songs keep the names
// they credit; the artist is shown with the chosen name, found by every name and reached by
// an alias's old id, and gets the alias's favorite. New songs credited to an alias join it,
// splitting a name off again restores its own artist, and invalid merges are refused.
func TestArtistAliases(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "Main Name/Early/1.flac", title: "First", artist: "Old Name", album: "Early"},
		trk{path: "Main Name/Later/1.flac", title: "Second", artist: "Main Name", album: "Later"},
		trk{path: "Main Name/Latest/1.flac", title: "Third", artist: "Third Name", album: "Latest"},
		trk{path: "Guest/Own/1.flac", title: "Fourth", artist: "Guest Singer", album: "Own"},
	)
	duet := trk{path: "Main Name/Later/2.flac", title: "Duet", artist: "Main Name & Old Name", album: "Later", albumArtist: "Main Name"}.build(lib.ID)
	duet.Artists = []model.ArtistRef{{Name: "Main Name"}, {Name: "Old Name"}}
	if err := s.UpsertTracks(ctx, []model.Track{duet}); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	u := &model.User{Username: "u", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	main, old, third, guest := util.ArtistID("Main Name"), util.ArtistID("Old Name"), util.ArtistID("Third Name"), util.ArtistID("Guest Singer")
	if err := s.SetStarred(ctx, u.ID, "artist", []string{old}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRating(ctx, u.ID, "artist", old, 4); err != nil {
		t.Fatal(err)
	}

	if err := s.SetArtistAliases(ctx, main, "Main Name", []string{" Old Name ", "", "old name", "Third Name"}, "old name"); err != nil {
		t.Fatal(err)
	}
	a, err := s.GetArtist(ctx, main, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Old Name" || a.AlbumCount != 3 || a.SongCount != 4 || a.StarredAt == nil || a.Rating != 4 {
		t.Fatalf("merged artist = %+v", a)
	}
	if got, err := s.GetArtist(ctx, old, ""); err != nil || got.ID != main {
		t.Fatalf("alias id finds %+v, %v", got, err)
	}
	first, err := s.GetTrack(ctx, ts[0].ID, "")
	if err != nil || first.Artist != "Old Name" || first.ArtistID != main || first.Artists[0].ID != main || first.Artists[0].Name != "Old Name" {
		t.Fatalf("aliased track = %+v, %v", first, err)
	}
	if first.UpdatedAt <= ts[0].UpdatedAt {
		t.Errorf("relinked track kept updated_at %d", first.UpdatedAt)
	}
	if got, err := s.GetTrack(ctx, duet.ID, ""); err != nil || len(got.Artists) != 2 || got.Artists[1].ID != main || got.Artists[1].Name != "Old Name" {
		t.Fatalf("duet = %+v, %v", got, err)
	}
	if al, err := s.GetAlbum(ctx, util.AlbumID("Old Name", "Early"), ""); err != nil || al.AlbumArtistID != main || al.AlbumArtist != "Old Name" {
		t.Fatalf("aliased album = %+v, %v", al, err)
	}
	if res, err := s.Search(ctx, store.SearchQuery{Q: "third", ArtistLimit: 10}); err != nil || len(res.Artists) != 1 || res.Artists[0].ID != main {
		t.Fatalf("search by an alias = %+v, %v", res, err)
	}
	names, err := s.ArtistAliases(ctx, main)
	if err != nil || names == nil || names.Name != "Main Name" || names.Display != "Old Name" || !slices.Equal(names.Aliases, []string{"Old Name", "Third Name"}) {
		t.Fatalf("names = %+v, %v", names, err)
	}
	if merged, err := s.ListMergedArtists(ctx, ""); err != nil || len(merged) != 1 || merged[0].ID != main || !merged[0].HasPage {
		t.Fatalf("merged artists = %+v, %v", merged, err)
	}
	// A group listing an alias and the alias's own name as members lists the artist once,
	// and the artist's page shows the group.
	if err := s.SetArtistMembers(ctx, guest, "Guest Singer", []string{"Third Name", "Main Name"}); err != nil {
		t.Fatal(err)
	}
	if members, _, err := s.ArtistMembers(ctx, guest, ""); err != nil || memberNames(members) != "Old Name*" || members[0].ID != main {
		t.Fatalf("members of the group = %q, %v", memberNames(members), err)
	}
	if _, groups, err := s.ArtistMembers(ctx, main, ""); err != nil || memberNames(groups) != "Guest Singer*" {
		t.Fatalf("groups of the merged artist = %q, %v", memberNames(groups), err)
	}
	if err := s.DeleteArtistMembers(ctx, guest); err != nil {
		t.Fatal(err)
	}

	// A new song credited to an alias joins the artist.
	added := upsert(t, s, lib.ID, trk{path: "Main Name/Latest/2.flac", title: "Fifth", artist: "Third Name", album: "Latest"})
	if got, _ := s.GetTrack(ctx, added[0].ID, ""); got == nil || got.ArtistID != main || got.AlbumArtistID != main {
		t.Fatalf("new aliased track = %+v", got)
	}

	for _, c := range []struct {
		id, name string
		names    []string
		display  string
	}{
		{guest, "Guest Singer", []string{"Old Name"}, ""},  // another artist's alias
		{old, "Old Name", []string{"Guest Singer"}, ""},    // itself an alias
		{guest, "Guest Singer", []string{"Main Name"}, ""}, // has aliases of its own
		{guest, "Guest Singer", []string{"guest singer"}, ""},
		{main, "Main Name", []string{"Old Name"}, "Guest Singer"}, // not one of its names
		{main, "Main Name", manyNames(store.MaxArtistAliases + 1), ""},
	} {
		if err := s.SetArtistAliases(ctx, c.id, c.name, c.names, c.display); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s ← %v (%q): %v", c.name, c.names, c.display, err)
		}
	}

	// Splitting Old Name off restores its artist, with its own favorite.
	if err := s.SetArtistAliases(ctx, main, "Main Name", []string{"Third Name"}, ""); err != nil {
		t.Fatal(err)
	}
	if a, err := s.GetArtist(ctx, old, u.ID); err != nil || a.ID != old || a.SongCount != 2 || a.StarredAt == nil {
		t.Fatalf("split artist = %+v, %v", a, err)
	}
	if a, err := s.GetArtist(ctx, main, ""); err != nil || a.Name != "Main Name" || a.SongCount != 4 {
		t.Fatalf("artist after split = %+v, %v", a, err)
	}
	if got, _ := s.GetTrack(ctx, duet.ID, ""); got == nil || got.Artists[0].ID != main || got.Artists[1].ID != old {
		t.Fatalf("duet after split = %+v", got)
	}

	if err := s.DeleteArtistAliases(ctx, main); err != nil {
		t.Fatal(err)
	}
	if a, err := s.GetArtist(ctx, third, ""); err != nil || a.ID != third || a.SongCount != 2 {
		t.Fatalf("third after unmerge = %+v, %v", a, err)
	}
	if names, err := s.ArtistAliases(ctx, main); err != nil || names != nil {
		t.Fatalf("names after unmerge = %+v, %v", names, err)
	}
	if err := s.DeleteArtistAliases(ctx, main); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second unmerge: %v", err)
	}
}

// RefreshAll relinks songs whose links do not follow the aliases, such as a song written
// with the aliases of before a merge.
func TestRelinkArtistAliases(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "A/1.flac", title: "One", artist: "Main Name", album: "A"},
		trk{path: "B/1.flac", title: "Two", artist: "Old Name", album: "B"},
	)
	main := util.ArtistID("Main Name")
	if err := s.SetArtistAliases(ctx, main, "Main Name", []string{"Old Name"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().W.ExecContext(ctx, `UPDATE track_artists SET artist_id = ? WHERE track_id = ?`, util.ArtistID("Old Name"), ts[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetTrack(ctx, ts[1].ID, ""); err != nil || got.ArtistID != main || got.Artists[0].ID != main {
		t.Fatalf("relinked track = %+v, %v", got, err)
	}
	if a, err := s.GetArtist(ctx, main, ""); err != nil || a.SongCount != 2 {
		t.Fatalf("artist = %+v, %v", a, err)
	}
}
