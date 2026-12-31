package store_test

import (
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// Every way to read tracks for the API says what the file and the title are.
func TestTracksSayLosslessAndInstrumental(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/path/to/music")
	build := func(path, title, codec string, bitDepth int) model.Track {
		tr := trk{path: path, title: title, artist: "Example Band", album: "Example Album", duration: 200}.build(lib.ID)
		tr.Codec, tr.BitDepth = codec, bitDepth
		return tr
	}
	song := build("Band/01 Song.ogg", "Example Song", "ogg/flac", 16)
	inst := build("Band/02 Song.m4a", "Example Song (Instrumental)", "mp4/aac", 16)
	episode := build("Shows/01 Episode.mp3", "Example Song Episode (Karaoke)", "mp3", 0)
	if err := s.UpsertTracks(ctx, []model.Track{song, inst, episode}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProgramFolder(ctx, lib.ID, "Shows"); err != nil {
		t.Fatal(err)
	}
	u := &model.User{Username: "u", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}

	type fields struct{ lossless, instrumental bool }
	want := map[string]fields{song.ID: {lossless: true}, inst.ID: {instrumental: true}, episode.ID: {}}
	all := []string{song.ID, inst.ID, episode.ID}
	check := func(name string, got []model.Track, ids ...string) {
		t.Helper()
		if len(got) != len(ids) {
			t.Errorf("%s: %d tracks, want %d", name, len(got), len(ids))
		}
		for _, tr := range got {
			if f := (fields{tr.Lossless, tr.Instrumental}); f != want[tr.ID] {
				t.Errorf("%s: %q = %+v, want %+v", name, tr.Title, f, want[tr.ID])
			}
		}
	}

	listed, _ := listTracks(t, s, store.TrackQuery{IDs: all})
	check("ListTracks", listed, all...)
	byID, err := s.GetTracks(ctx, all, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	check("GetTracks", byID, all...)
	for _, tr := range []model.Track{song, inst, episode} {
		one, err := s.GetTrack(ctx, tr.ID, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		at, err := s.GetTrackByPath(ctx, lib.ID, tr.Path)
		if err != nil {
			t.Fatal(err)
		}
		check("GetTrack", []model.Track{*one, *at}, tr.ID, tr.ID)
	}
	p := &model.Playlist{Name: "Example List", OwnerID: u.ID}
	if err := s.CreatePlaylist(ctx, p, all); err != nil {
		t.Fatal(err)
	}
	inList, err := s.PlaylistTracks(ctx, p.ID, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	check("PlaylistTracks", inList, all...)
}

func TestSegmentsSayInstrumental(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/path/to/music")
	tr := trk{path: "Live/Night.mp3", title: "Night (Karaoke)", artist: "Example Band", album: "Live", duration: 600}.build(lib.ID)
	if err := s.UpsertTracks(ctx, []model.Track{tr}); err != nil {
		t.Fatal(err)
	}
	segs := []model.Segment{{StartMs: 0, EndMs: 60_000, Title: "Opening"}, {StartMs: 60_000, EndMs: 120_000, Title: "Opening -off vocal-"}, {StartMs: 120_000, EndMs: 180_000}}
	if err := s.SetSegments(ctx, tr.ID, "1:1", segs); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListSegments(ctx, tr.ID)
	if err != nil || len(got) != 3 || got[0].Instrumental || !got[1].Instrumental || got[2].Instrumental {
		t.Fatalf("ListSegments = %+v, %v", got, err)
	}
}
