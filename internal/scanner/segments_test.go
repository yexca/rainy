package scanner

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"rainy/internal/model"
)

func (e *env) segments(id string) []model.Segment {
	e.t.Helper()
	segs, err := e.st.ListSegments(e.ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return segs
}

// writeCue writes a sidecar sheet with a fresh mtime (so quick scans see the change).
func (e *env) writeCue(rel, text string) {
	e.t.Helper()
	p := e.abs(rel)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
	future := time.Now().Add(time.Duration(len(text)) * time.Second)
	if err := os.Chtimes(p, future, future); err != nil {
		e.t.Fatal(err)
	}
}

func TestScanIndexesCueSegments(t *testing.T) {
	e := newEnv(t)
	e.run(false)
	rel := "Synthetic Artist 3/Synthetic Album 3/02 Synthetic Track 10.opus"
	cueRel := strings.TrimSuffix(rel, filepath.Ext(rel)) + ".cue"
	tr := e.byPath(rel)
	if tr.Duration < 3 {
		t.Skipf("synthetic track too short: %v s", tr.Duration)
	}
	dur := int64(tr.Duration*1000 + 0.5)

	// A song, a gap (INDEX 00 of the next track), and a last song running to the end.
	e.writeCue(cueRel, "PERFORMER \"Streamer\"\nFILE \"x.opus\" WAVE\n"+
		"TRACK 01 AUDIO\nTITLE \"One\"\nPERFORMER \"Original\"\nINDEX 01 00:00:00\n"+
		"TRACK 02 AUDIO\nTITLE \"Two\"\nINDEX 00 00:01:00\nINDEX 01 00:02:00\n")
	if st := e.run(false); st.Updated != 1 || st.Errors != 0 {
		t.Fatalf("scan after adding the sheet: %+v", st)
	}
	want := []model.Segment{
		{Position: 1, StartMs: 0, EndMs: 1000, Title: "One", Artist: "Original"},
		{Position: 2, StartMs: 2000, EndMs: dur, Title: "Two", Artist: "Streamer"},
	}
	if got := e.segments(tr.ID); !reflect.DeepEqual(got, want) {
		t.Fatalf("segments = %+v, want %+v", got, want)
	}
	if got := e.byPath(rel); got.SegmentCount != 2 || got.ID != tr.ID {
		t.Fatalf("track after indexing: count %d id %s", got.SegmentCount, got.ID)
	}
	for _, full := range []bool{false, true} {
		if st := e.run(full); counts(st) != [4]int{} {
			t.Fatalf("rescan (full=%v) re-indexed an unchanged sheet: %+v", full, st)
		}
	}

	// RescanFiles with the sheet's own path re-evaluates the audio file next to it.
	e.writeCue(cueRel, "FILE \"x.opus\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:01:00\n")
	if _, err := e.sc.RescanFiles(e.ctx, e.lib.ID, []string{cueRel}); err != nil {
		t.Fatal(err)
	}
	if got := e.segments(tr.ID); len(got) != 1 || got[0].StartMs != 1000 || got[0].EndMs != dur {
		t.Fatalf("segments after RescanFiles = %+v", got)
	}

	// A sheet of several files (a multi-file CD image) describes no segments of this file.
	e.writeCue(cueRel, "FILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nFILE \"b.wav\" WAVE\nTRACK 02 AUDIO\nINDEX 01 00:00:00\n")
	e.run(false)
	if got := e.segments(tr.ID); len(got) != 0 {
		t.Fatalf("multi-file sheet gave segments %+v", got)
	}

	// Removing the sheet removes the segments; moving the file with its sheet keeps them.
	e.writeCue(cueRel, "FILE \"x.opus\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nINDEX 01 00:02:00\n")
	e.run(false)
	moved := "Synthetic Artist 3/Synthetic Album 3/moved.opus"
	if err := os.Rename(e.abs(rel), e.abs(moved)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(e.abs(cueRel), e.abs("Synthetic Artist 3/Synthetic Album 3/moved.cue")); err != nil {
		t.Fatal(err)
	}
	if st := e.run(false); st.Moved != 1 {
		t.Fatalf("move: %+v", st)
	}
	if got := e.byPath(moved); got.ID != tr.ID || got.SegmentCount != 2 {
		t.Fatalf("moved track: id %s count %d", got.ID, got.SegmentCount)
	}
	if err := os.Remove(e.abs("Synthetic Artist 3/Synthetic Album 3/moved.cue")); err != nil {
		t.Fatal(err)
	}
	e.run(false)
	if got := e.byPath(moved); got.SegmentCount != 0 || len(e.segments(tr.ID)) != 0 {
		t.Fatalf("segments left after removing the sheet: %d", got.SegmentCount)
	}
}

// The sheet is found case-insensitively, like manage finds the sheet it writes ("SONG.Cue" for
// "Song.opus" on a case-sensitive filesystem), and an open-ended last song follows the file's
// length when the file is replaced by a longer or shorter one.
func TestCueSheetCaseAndDurationChange(t *testing.T) {
	e := newEnv(t)
	e.run(false)
	rel := "Synthetic Artist 3/Synthetic Album 3/02 Synthetic Track 10.opus"
	tr := e.byPath(rel)
	var other *model.Track
	for _, c := range e.tracks("") {
		if c.Suffix == "opus" && c.ID != tr.ID && int64(c.Duration*1000+0.5) != int64(tr.Duration*1000+0.5) && c.Duration > 2 {
			other = &c
			break
		}
	}
	if tr.Duration < 2 || other == nil {
		t.Skip("synthetic tracks of another length are missing")
	}
	dir, name := filepath.Split(rel)
	cueRel := dir + strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name))) + ".Cue"
	e.writeCue(cueRel, "FILE \"x.opus\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nINDEX 01 00:01:00\n")
	e.run(false)
	if got := e.segments(tr.ID); len(got) != 2 || got[1].EndMs != int64(tr.Duration*1000+0.5) {
		t.Fatalf("segments from %s = %+v", cueRel, got)
	}
	if _, err := e.sc.RescanFiles(e.ctx, e.lib.ID, []string{cueRel}); err != nil {
		t.Fatal(err)
	}

	// Replace the audio with a file of another length; the sheet stays as it was.
	b, err := os.ReadFile(e.abs(other.Path))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.abs(rel), b, 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(e.abs(rel), later, later); err != nil {
		t.Fatal(err)
	}
	e.run(false)
	want := int64(other.Duration*1000 + 0.5)
	if got := e.segments(tr.ID); len(got) != 2 || got[1].EndMs != want {
		t.Fatalf("segments after the file changed = %+v, want the last to end at %d", got, want)
	}
}

// On a case-sensitive filesystem the exact "<base>.cue" wins, else the first case-insensitive
// match in name order (manage's findSidecarExt picks the same).
func TestCueName(t *testing.T) {
	names := []string{"SONG.CUE", "Song.Cue", "Song.cue", "other.cue"}
	if got := cueName("Song", names); got != "Song.cue" {
		t.Fatalf("exact: %q", got)
	}
	if got := cueName("Song", names[:2]); got != "SONG.CUE" {
		t.Fatalf("case-insensitive: %q", got)
	}
	if got := cueName("Missing", names); got != "" {
		t.Fatalf("none: %q", got)
	}
}
