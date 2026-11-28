package manage

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"rainy/internal/cue"
	"rainy/internal/model"
	"rainy/internal/store"
)

func TestSetSegmentsWritesTheCueSheet(t *testing.T) {
	e := newEnv(t)
	dir := "Synthetic Artist 4/Synthetic Album 4"
	tr := e.track(dir + "/03 Synthetic Track 15.ogg") // fake scanner: 60 s
	sheet := dir + "/03 Synthetic Track 15.cue"

	segs := []model.Segment{
		{StartMs: 5_000, EndMs: 20_000, Title: " First ", Artist: "Original"},
		{StartMs: 30_000, EndMs: 60_400, Title: "Second"}, // just past the end → the end
	}
	if _, err := e.svc.SetSegments(e.ctx, e.user, tr.ID, segs); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(e.abs(sheet))
	if err != nil || !strings.HasPrefix(string(b), utf8BOM) {
		t.Fatalf("sheet %q %v", b, err)
	}
	sh := cue.Parse(string(b))
	want := []cue.Segment{
		{StartMs: 5_000, EndMs: 20_000, Title: "First", Performer: "Original"},
		{StartMs: 30_000, EndMs: -1, Title: "Second"},
	}
	if sh.Files != 1 || !reflect.DeepEqual(sh.Segments, want) {
		t.Fatalf("written sheet = %+v\n%s", sh.Segments, b)
	}
	if acts := e.logActions(tr.ID); len(acts) != 1 || acts[0] != "segments" {
		t.Fatalf("edit log %v", acts)
	}
	if len(e.sc.calls) != 1 || e.sc.calls[0][0] != tr.Path {
		t.Fatalf("rescan calls %v", e.sc.calls)
	}

	// Saving the same segments again changes nothing.
	if _, err := e.svc.SetSegments(e.ctx, e.user, tr.ID, segs); err != nil || len(e.logActions(tr.ID)) != 1 {
		t.Fatalf("unchanged save: %v, log %v", err, e.logActions(tr.ID))
	}

	// The sheet follows its track to the trash and back.
	if _, err := e.svc.Delete(e.ctx, e.user, []string{tr.ID}); err != nil {
		t.Fatal(err)
	}
	if e.exists(sheet) {
		t.Fatal("sheet left behind by the trashed track")
	}
	trash, _ := e.svc.ListTrash(e.ctx)
	if _, err := e.svc.Restore(e.ctx, e.user, []string{trash[0].ID}); err != nil {
		t.Fatal(err)
	}
	if !e.exists(sheet) {
		t.Fatal("sheet not restored with its track")
	}

	// No segments remove the sheet.
	if _, err := e.svc.SetSegments(e.ctx, e.user, tr.ID, nil); err != nil {
		t.Fatal(err)
	}
	if e.exists(sheet) {
		t.Fatal("empty segments must remove the sheet")
	}
}

func TestSetSegmentsValidates(t *testing.T) {
	e := newEnv(t)
	dir := "Synthetic Artist 4/Synthetic Album 4"
	tr := e.track(dir + "/03 Synthetic Track 15.ogg")
	for name, segs := range map[string][]model.Segment{
		"overlap":   {{StartMs: 0, EndMs: 10_000}, {StartMs: 9_000, EndMs: 20_000}},
		"too short": {{StartMs: 0, EndMs: 500}},
		"past end":  {{StartMs: 0, EndMs: 62_000}},
		"negative":  {{StartMs: -1, EndMs: 5_000}},
		"newline":   {{StartMs: 0, EndMs: 5_000, Title: "a\nb"}},
	} {
		if _, err := e.svc.SetSegments(e.ctx, e.user, tr.ID, segs); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if e.exists(dir + "/03 Synthetic Track 15.cue") {
		t.Fatal("a rejected edit wrote a sheet")
	}

	// A sheet describing several files (a multi-file CD image) is never overwritten.
	multi := "FILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nFILE \"b.wav\" WAVE\nTRACK 02 AUDIO\nINDEX 01 00:00:00\n"
	if err := os.WriteFile(e.abs(dir+"/03 Synthetic Track 15.cue"), []byte(multi), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetSegments(e.ctx, e.user, tr.ID, []model.Segment{{StartMs: 0, EndMs: 5_000}}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("multi-file sheet: got %v", err)
	}
	if b, _ := os.ReadFile(e.abs(dir + "/03 Synthetic Track 15.cue")); string(b) != multi {
		t.Fatal("multi-file sheet overwritten")
	}
}

// A rename moves the sheet and points its FILE entry at the new name, so other players still
// find the audio; a sheet in a legacy encoding comes out as UTF-8.
func TestRenameRetargetsTheCueSheet(t *testing.T) {
	e := newEnv(t)
	dir := "Synthetic Artist 4/Synthetic Album 4"
	tr := e.track(dir + "/03 Synthetic Track 15.ogg")
	// "FILE \"03 Synthetic Track 15.ogg\"" with a GBK title (曲 = 0xC7FA).
	gbk := []byte("TITLE \"\xc7\xfa\"\r\nFILE \"03 Synthetic Track 15.ogg\" WAVE\r\n  TRACK 01 AUDIO\r\n    INDEX 01 00:00:00\r\n")
	if err := os.WriteFile(e.abs(dir+"/03 Synthetic Track 15.cue"), gbk, 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := e.svc.Rename(e.ctx, e.user, []string{tr.ID}, dir+"/Renamed {title}"); err != nil || len(res.Errors) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	b, err := os.ReadFile(e.abs(dir + "/Renamed Synthetic Track 15.cue"))
	if err != nil {
		t.Fatal(err)
	}
	if want := utf8BOM + "TITLE \"曲\"\r\nFILE \"Renamed Synthetic Track 15.ogg\" WAVE\r\n  TRACK 01 AUDIO\r\n    INDEX 01 00:00:00\r\n"; string(b) != want {
		t.Fatalf("moved sheet = %q", b)
	}
}
