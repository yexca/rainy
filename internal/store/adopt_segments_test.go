package store_test

import (
	"testing"

	"rainy/internal/model"
)

// A missing song that adopts a file takes over the songs its cue sheet marks inside it:
// deleting the adopted row must not cascade them away.
func TestAdoptFileKeepsSegments(t *testing.T) {
	s := newStore(t)
	oldLib := newLibrary(t, s, t.TempDir())
	newLib := newLibrary(t, s, t.TempDir())
	keep := upsert(t, s, oldLib.ID, trk{path: "Streams/Night.mp3", title: "Night", artist: "Streamer", album: "Live",
		duration: 600, size: 4000})[0]
	from := upsert(t, s, newLib.ID, trk{path: "Live/Night.mp3", title: "Night", artist: "Streamer", album: "Live",
		duration: 600, size: 4000})[0]
	if _, err := s.RemoveLibrary(ctx, oldLib.ID); err != nil {
		t.Fatal(err)
	}
	segs := []model.Segment{{StartMs: 1000, EndMs: 60_000, Title: "One"}, {StartMs: 90_000, EndMs: 120_000, Title: "Two"}}
	if err := s.SetSegments(ctx, from.ID, "10:20:600000", segs); err != nil {
		t.Fatal(err)
	}

	if err := s.AdoptFile(ctx, keep.ID, from.ID); err != nil {
		t.Fatal(err)
	}

	got, err := s.ListSegments(ctx, keep.ID)
	if err != nil || len(got) != 2 || got[0].Title != "One" || got[1].Title != "Two" {
		t.Fatalf("kept track's segments = %+v, %v", got, err)
	}
	tr, err := s.GetTrack(ctx, keep.ID, "")
	if err != nil || tr.SegmentCount != 2 {
		t.Fatalf("kept track = %+v, %v", tr, err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM tracks WHERE id = ? AND segments_sig = '10:20:600000'`, keep.ID); n != 1 {
		t.Errorf("segments_sig not carried over")
	}
	if n := count(t, s, `SELECT COUNT(*) FROM track_segments WHERE track_id = ?`, from.ID); n != 0 {
		t.Errorf("%d segments left on the adopted row", n)
	}
}
