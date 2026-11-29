package store_test

import (
	"reflect"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

func refs(names ...string) []model.ArtistRef {
	out := make([]model.ArtistRef, len(names))
	for i, n := range names {
		out[i] = model.ArtistRef{ID: util.ArtistID(n), Name: n}
	}
	return out
}

// Every artist of a multi-valued ARTIST tag is its own artist: it counts the song, lists it,
// and lists the album of the circle it sings for under "Appears on".
func TestTrackArtistLinks(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/music")
	duet := trk{path: "c/1.flac", title: "Duet", artist: "テスト歌手A / テスト歌手B", album: "Circle Works", albumArtist: "Circle"}.build(lib.ID)
	duet.Artists = refs("テスト歌手A", "テスト歌手B")
	solo := trk{path: "k/1.flac", title: "Solo", artist: "テスト歌手A", album: "Own"}.build(lib.ID)
	split := trk{path: "s/1.flac", title: "Split", artist: "Alpha", album: "Split", albumArtist: "Alpha / Beta"}.build(lib.ID)
	split.AlbumArtists = refs("Alpha", "Beta")
	if err := s.UpsertTracks(ctx, []model.Track{duet, solo, split}); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetTrack(ctx, duet.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Artists, refs("テスト歌手A", "テスト歌手B")) || !reflect.DeepEqual(got.AlbumArtists, refs("Circle")) ||
		got.Artist != "テスト歌手A / テスト歌手B" || got.ArtistID != util.ArtistID("テスト歌手A") {
		t.Fatalf("duet artists %+v / %+v, artist %q %q", got.Artists, got.AlbumArtists, got.Artist, got.ArtistID)
	}

	singerA, err := s.GetArtist(ctx, util.ArtistID("テスト歌手A"), "")
	if err != nil || singerA.Name != "テスト歌手A" || singerA.SongCount != 2 || singerA.AlbumCount != 1 {
		t.Fatalf("テスト歌手A = %+v, %v", singerA, err)
	}
	if _, err := s.GetArtist(ctx, util.ArtistID("テスト歌手A / テスト歌手B"), ""); err == nil {
		t.Fatal("the joined name is an artist")
	}
	singerB, err := s.GetArtist(ctx, util.ArtistID("テスト歌手B"), "")
	if err != nil || singerB.SongCount != 1 || singerB.AlbumCount != 0 {
		t.Fatalf("テスト歌手B = %+v, %v", singerB, err)
	}
	tracks, _, err := s.ListTracks(ctx, store.TrackQuery{ArtistID: singerB.ID})
	if err != nil || len(tracks) != 1 || tracks[0].ID != duet.ID {
		t.Fatalf("テスト歌手B tracks = %v, %v", tracks, err)
	}
	appears, err := s.AlbumsAppearsOn(ctx, singerB.ID, "")
	if err != nil || len(appears) != 1 || appears[0].Name != "Circle Works" {
		t.Fatalf("テスト歌手B appears on %v, %v", appears, err)
	}
	if n, songs, err := s.ArtistMusicCounts(ctx, singerA.ID); err != nil || n != 1 || songs != 2 {
		t.Fatalf("テスト歌手A music counts %d %d, %v", n, songs, err)
	}

	// Both album artists of a split album list it as their own album, not under "Appears on".
	for _, name := range []string{"Alpha", "Beta"} {
		albums, _, err := s.ListAlbums(ctx, store.AlbumQuery{ArtistID: util.ArtistID(name)})
		if err != nil || len(albums) != 1 || albums[0].Name != "Split" ||
			!reflect.DeepEqual(albums[0].Artists, refs("Alpha", "Beta")) {
			t.Fatalf("%s albums = %+v, %v", name, albums, err)
		}
		if appears, err := s.AlbumsAppearsOn(ctx, util.ArtistID(name), ""); err != nil || len(appears) != 0 {
			t.Fatalf("%s appears on %v, %v", name, appears, err)
		}
	}
	if beta, err := s.GetArtist(ctx, util.ArtistID("Beta"), ""); err != nil || beta.AlbumCount != 1 || beta.SongCount != 1 {
		t.Fatalf("Beta = %+v, %v", beta, err)
	}

	// Rewriting a track replaces its links; the artist it lost goes away.
	duet.Artists = refs("テスト歌手A")
	duet.Artist = "テスト歌手A"
	if err := s.UpsertTracks(ctx, []model.Track{duet}); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshArtists(ctx, []string{singerB.ID, singerA.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetArtist(ctx, singerB.ID, ""); err == nil {
		t.Fatal("テスト歌手B kept without songs")
	}
	ids, err := s.ArtistIDsForTracks(ctx, []string{duet.ID})
	if err != nil || len(ids) != 2 {
		t.Fatalf("artist ids = %v, %v", ids, err)
	}
}
