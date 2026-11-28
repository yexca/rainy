package api

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"rainy/internal/model"
)

func TestNativeTrackSegments(t *testing.T) {
	e := newNativeEnv(t)
	id := e.id("one")
	if err := e.app.Store.SetSegments(context.Background(), id, "1:1", []model.Segment{
		{StartMs: 0, EndMs: 1500, Title: "Intro", Artist: "Original"},
	}); err != nil {
		t.Fatal(err)
	}
	segs := nativeJSON[[]model.Segment](t, e.do("GET", "/tracks/"+id+"/segments", e.aliceTok, nil), 200)
	if len(segs) != 1 || segs[0].Position != 1 || segs[0].EndMs != 1500 || segs[0].Title != "Intro" {
		t.Fatalf("segments %+v", segs)
	}
	if tr := nativeJSON[model.Track](t, e.do("GET", "/tracks/"+id, e.aliceTok, nil), 200); tr.SegmentCount != 1 {
		t.Fatalf("segmentCount %d", tr.SegmentCount)
	}
	if segs = nativeJSON[[]model.Segment](t, e.do("GET", "/tracks/"+e.id("tone")+"/segments", e.aliceTok, nil), 200); segs == nil || len(segs) != 0 {
		t.Fatalf("track without a sheet: %+v", segs)
	}
	nativeErrorCode(t, e.do("GET", "/tracks/unknown/segments", e.aliceTok, nil), 404)
	nativeErrorCode(t, e.do("GET", "/tracks/"+id+"/segments", "", nil), 401)
	// Editing is for library managers.
	nativeErrorCode(t, e.do("PUT", "/manage/tracks/"+id+"/segments", e.aliceTok, map[string]any{"segments": []any{}}), 403)
}

// An album download carries the cue sheet of a file with songs inside, next to its audio and
// lyrics, so the songs survive an export.
func TestAlbumZipCarriesTheCueSheet(t *testing.T) {
	e := newNativeEnv(t)
	sheet := "FILE \"01 Tone.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\n"
	if err := os.WriteFile(filepath.Join(e.music, "Sine Wave", "Tones", "01 Tone.cue"), []byte(sheet), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Store.SetSegments(context.Background(), e.id("tone"), "1:1:1", []model.Segment{{StartMs: 0, EndMs: 1500}}); err != nil {
		t.Fatal(err)
	}
	rec := e.do("GET", "/download/album/"+e.tones, e.adminTok, nil)
	nativeExpect(t, rec, 200)
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if want := []string{"Sine Wave - Tones/01 Tone.wav", "Sine Wave - Tones/01 Tone.lrc", "Sine Wave - Tones/01 Tone.cue"}; !slices.Equal(names, want) {
		t.Fatalf("entries %q, want %q", names, want)
	}
}
