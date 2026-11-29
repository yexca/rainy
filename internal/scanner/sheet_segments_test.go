package scanner

import (
	"testing"

	"rainy/internal/cue"
)

// Without the file's length the last song of a sheet has no end, so no segments are indexed
// rather than all but the last.
func TestSheetSegmentsNeedTheDuration(t *testing.T) {
	sh := cue.Parse("FILE \"Live.flac\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n" +
		"  TRACK 02 AUDIO\n    INDEX 01 10:00:00\n  TRACK 03 AUDIO\n    INDEX 01 20:00:00\n")
	if got := SheetSegments(sh, 0); len(got) != 0 {
		t.Fatalf("unknown duration: %+v", got)
	}
	got := SheetSegments(sh, 1800)
	if len(got) != 3 || got[2].StartMs != 1_200_000 || got[2].EndMs != 1_800_000 {
		t.Fatalf("known duration: %+v", got)
	}
}
