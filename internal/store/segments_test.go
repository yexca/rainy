package store_test

import (
	"reflect"
	"testing"

	"rainy/internal/model"
)

func TestSegmentsAndQueuePositions(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	tr := trk{path: "Streams/Live/01 Night.mp3", title: "Night", artist: "Streamer", album: "Live", duration: 600}.build(lib.ID)
	if err := s.UpsertTracks(ctx, []model.Track{tr}); err != nil {
		t.Fatal(err)
	}
	before, _ := s.GetTrack(ctx, tr.ID, "")

	segs := []model.Segment{{StartMs: 1000, EndMs: 60_000, Title: "One", Artist: "Original"}, {Position: 9, StartMs: 90_000, EndMs: 120_000}}
	if err := s.SetSegments(ctx, tr.ID, "10:20", segs); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListSegments(ctx, tr.ID)
	want := []model.Segment{{Position: 1, StartMs: 1000, EndMs: 60_000, Title: "One", Artist: "Original"}, {Position: 2, StartMs: 90_000, EndMs: 120_000}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ListSegments = %+v, %v", got, err)
	}
	after, _ := s.GetTrack(ctx, tr.ID, "")
	if after.SegmentCount != 2 || after.UpdatedAt < before.UpdatedAt {
		t.Fatalf("track after SetSegments: count %d updatedAt %d → %d", after.SegmentCount, before.UpdatedAt, after.UpdatedAt)
	}
	// Re-upserting the track (a tag re-read) keeps its segments.
	if err := s.UpsertTracks(ctx, []model.Track{tr}); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.GetTrack(ctx, tr.ID, ""); again.SegmentCount != 2 {
		t.Fatalf("segment count lost on upsert: %d", again.SegmentCount)
	}
	if err := s.SetSegments(ctx, tr.ID, "", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ListSegments(ctx, tr.ID); got == nil || len(got) != 0 {
		t.Fatalf("cleared segments = %#v", got)
	}

	// Queue positions stay parallel to the ids; a list of another length is saved as zeros.
	u := &model.User{Username: "u", PasswordEnc: "synthetic"}
	_ = s.CreateUser(ctx, u)
	if err := s.SavePlayQueue(ctx, u.ID, &model.PlayQueue{TrackIDs: []string{tr.ID, tr.ID}, Segments: []int{1, 2}, CurrentID: tr.ID}, 0); err != nil {
		t.Fatal(err)
	}
	if q, _ := s.GetPlayQueue(ctx, u.ID); !reflect.DeepEqual(q.Segments, []int{1, 2}) {
		t.Fatalf("queue segments %v", q.Segments)
	}
	if err := s.SavePlayQueue(ctx, u.ID, &model.PlayQueue{TrackIDs: []string{tr.ID, tr.ID, tr.ID}, Segments: []int{1}, CurrentID: tr.ID}, 0); err != nil {
		t.Fatal(err)
	}
	if q, _ := s.GetPlayQueue(ctx, u.ID); !reflect.DeepEqual(q.Segments, []int{0, 0, 0}) {
		t.Fatalf("mismatched queue segments %v", q.Segments)
	}
}
