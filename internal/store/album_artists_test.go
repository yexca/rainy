package store_test

import (
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// Merging the per-artist fragments of an album moves their album annotations to the merged
// album: earliest favorite, highest rating, summed plays, latest play.
func TestSetAlbumArtistsMergesAnnotations(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "Split/Album/01 One.flac", title: "One", artist: "Alpha", album: "Album", track: 1, duration: 10, size: 10},
		trk{path: "Split/Album/02 Two.flac", title: "Two", artist: "Beta", album: "Album", track: 2, duration: 10, size: 10},
	)
	u := &model.User{Username: "u", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	alpha, beta := util.AlbumID("Alpha", "Album"), util.AlbumID("Beta", "Album")
	if err := s.SetStarred(ctx, u.ID, "album", []string{beta}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRating(ctx, u.ID, "album", alpha, 3); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{ts[0].ID, ts[0].ID, ts[1].ID} {
		if err := s.RecordPlay(ctx, u.ID, id, 1000, "web", ""); err != nil {
			t.Fatal(err)
		}
	}

	va := util.ArtistID("Various Artists")
	merged := util.AlbumID("Various Artists", "Album")
	changes := []store.AlbumArtistChange{
		{TrackID: ts[0].ID, AlbumArtist: "Various Artists", AlbumArtistID: va, AlbumID: merged},
		{TrackID: ts[1].ID, AlbumArtist: "Various Artists", AlbumArtistID: va, AlbumID: merged},
	}
	if err := s.SetAlbumArtists(ctx, changes); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}

	al, err := s.GetAlbum(ctx, merged, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if al.SongCount != 2 || al.AlbumArtist != "Various Artists" || al.StarredAt == nil || al.Rating != 3 || al.PlayCount != 3 {
		t.Fatalf("merged album %+v", al)
	}
	for _, id := range []string{alpha, beta} {
		if _, err := s.GetAlbum(ctx, id, u.ID); err == nil {
			t.Fatalf("fragment %s still listed", id)
		}
	}
	var left int
	if err := s.DB().R.GetContext(ctx, &left, `SELECT COUNT(*) FROM annotations WHERE item_type = 'album' AND item_id IN (?, ?)`, alpha, beta); err != nil || left != 0 {
		t.Fatalf("fragment annotations left: %d, %v", left, err)
	}
	// The search text follows the new album artist.
	got, _ := listTracks(t, s, store.TrackQuery{Q: "various"})
	if len(got) != 2 {
		t.Fatalf("search by album artist: %d tracks", len(got))
	}
	// Both artists find the merged album among the albums they appear on.
	for _, artist := range []string{"Alpha", "Beta"} {
		as, err := s.AlbumsAppearsOn(ctx, util.ArtistID(artist), "")
		if err != nil || len(as) != 1 || as[0].ID != merged {
			t.Fatalf("%s appears on %+v, %v", artist, as, err)
		}
	}
}

// An album that keeps some tracks keeps its annotations.
func TestSetAlbumArtistsKeepsLiveAlbumAnnotations(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "A/X/01.flac", title: "One", artist: "Alpha", album: "X", track: 1, duration: 10, size: 10},
		trk{path: "A/X/02.flac", title: "Two", artist: "Alpha", album: "X", track: 2, duration: 10, size: 10},
	)
	u := &model.User{Username: "u", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	x := util.AlbumID("Alpha", "X")
	if err := s.SetRating(ctx, u.ID, "album", x, 5); err != nil {
		t.Fatal(err)
	}
	other := util.AlbumID("Beta", "X")
	if err := s.SetAlbumArtists(ctx, []store.AlbumArtistChange{
		{TrackID: ts[1].ID, AlbumArtist: "Beta", AlbumArtistID: util.ArtistID("Beta"), AlbumID: other},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	if al, err := s.GetAlbum(ctx, x, u.ID); err != nil || al.Rating != 5 || al.SongCount != 1 {
		t.Fatalf("live album %+v, %v", al, err)
	}
	if al, err := s.GetAlbum(ctx, other, u.ID); err != nil || al.Rating != 0 {
		t.Fatalf("new album %+v, %v", al, err)
	}
}
