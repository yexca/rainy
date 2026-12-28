package store_test

import (
	"errors"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// A measurement belongs to one file version: tracks show it only while the indexed file is
// that version, and re-reading tags keeps it.
func TestTrackLoudness(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	tr := trk{path: "A/1.flac", title: "One", artist: "X", album: "A", size: 4000}.build(lib.ID)
	tr.Mtime = 1000
	if err := s.UpsertTracks(ctx, []model.Track{tr}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTrack(ctx, tr.ID, ""); got.MeasuredGain != nil || got.MeasuredPeak != nil {
		t.Fatalf("unmeasured track has %v %v", got.MeasuredGain, got.MeasuredPeak)
	}
	want := model.Loudness{Gain: -7.5, Peak: 0.9, Sound: model.SoundSpan{Start: 0.5, Rise: 2.25, Fall: 170, End: 178.1}}
	if err := s.SetTrackLoudness(ctx, tr.ID, 4000, 1000, model.Loudness{Gain: -3, Peak: 0.5}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTrackLoudness(ctx, tr.ID, 4000, 1000, want); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTrackLoudness(ctx, "unknown", 1, 1, model.Loudness{}); err != nil {
		t.Fatalf("unknown track: %v", err)
	}
	if err := s.UpsertTracks(ctx, []model.Track{tr}); err != nil {
		t.Fatal(err)
	}
	if l, err := s.TrackLoudness(ctx, tr.ID, 4000, 1000); err != nil || l != want {
		t.Fatalf("TrackLoudness = %+v, %v", l, err)
	}
	if _, err := s.TrackLoudness(ctx, tr.ID, 4000, 2000); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another version: %v", err)
	}
	got, _, err := s.ListTracks(ctx, store.TrackQuery{IDs: []string{tr.ID}})
	if err != nil || len(got) != 1 || got[0].MeasuredGain == nil || *got[0].MeasuredGain != -7.5 || *got[0].MeasuredPeak != 0.9 {
		t.Fatalf("listed track %+v, %v", got, err)
	}

	tr.Mtime = 2000
	if err := s.UpsertTracks(ctx, []model.Track{tr}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTrack(ctx, tr.ID, ""); got.MeasuredGain != nil {
		t.Fatalf("changed file kept gain %v", *got.MeasuredGain)
	}
}

// A song that adopts a file takes over the loudness measured for that file.
func TestAdoptFileKeepsLoudness(t *testing.T) {
	s := newStore(t)
	oldLib := newLibrary(t, s, t.TempDir())
	newLib := newLibrary(t, s, t.TempDir())
	keep := upsert(t, s, oldLib.ID, trk{path: "Old/1.mp3", title: "One", artist: "X", album: "A", size: 4000})[0]
	from := upsert(t, s, newLib.ID, trk{path: "New/1.mp3", title: "One", artist: "X", album: "A", size: 5000})[0]
	for id, gain := range map[string]float64{keep.ID: -1, from.ID: -2} {
		if err := s.SetTrackLoudness(ctx, id, 5000, from.Mtime, model.Loudness{Gain: gain, Peak: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.RemoveLibrary(ctx, oldLib.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptFile(ctx, keep.ID, from.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetTrack(ctx, keep.ID, ""); err != nil || got.MeasuredGain == nil || *got.MeasuredGain != -2 {
		t.Fatalf("kept track %+v, %v", got, err)
	}
}
