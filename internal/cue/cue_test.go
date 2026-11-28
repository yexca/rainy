package cue

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseEndsAtGapsAndNextTrack(t *testing.T) {
	sh := Parse(`REM GENRE Live
PERFORMER "Streamer"
TITLE "Karaoke night"
FILE "stream.m4a" WAVE
  TRACK 01 AUDIO
    TITLE "First Song"
    PERFORMER "Original Artist"
    INDEX 01 03:21:00
  TRACK 02 AUDIO
    TITLE "Second Song"
    INDEX 00 07:45:00
    INDEX 01 09:00:37
  TRACK 03 AUDIO
    TITLE "No Index"
  TRACK 04 AUDIO
    TITLE Unquoted title
    INDEX 01 12:00:00
    REM RAINY END 15:30:00
`)
	want := []Segment{
		{StartMs: 201_000, EndMs: 465_000, Title: "First Song", Performer: "Original Artist"},
		{StartMs: 540_493, EndMs: 720_000, Title: "Second Song", Performer: "Streamer"},
		{StartMs: 720_000, EndMs: 930_000, Title: "Unquoted title", Performer: "Streamer"},
	}
	if sh.Files != 1 || sh.Title != "Karaoke night" || !reflect.DeepEqual(sh.Segments, want) {
		t.Fatalf("Parse = %+v", sh)
	}
}

func TestParseLastTrackRunsToEndOfFile(t *testing.T) {
	sh := Parse("FILE \"a.flac\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nINDEX 01 00:00:00\nTRACK 03 AUDIO\nINDEX 01 01:00:00\n")
	want := []Segment{{StartMs: 0, EndMs: 60_000}, {StartMs: 60_000, EndMs: -1}}
	if !reflect.DeepEqual(sh.Segments, want) {
		t.Fatalf("segments = %+v, want %+v (same start kept once)", sh.Segments, want)
	}
}

func TestParseTime(t *testing.T) {
	for in, want := range map[string]int64{"00:00:00": 0, "01:02:74": 62_987, "125:00:00": 7_500_000} {
		if got, ok := ParseTime(in); !ok || got != want {
			t.Errorf("ParseTime(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "1:2", "00:60:00", "00:00:75", "a:00:00", "-1:00:00"} {
		if _, ok := ParseTime(bad); ok {
			t.Errorf("ParseTime(%q) accepted", bad)
		}
	}
}

func TestFormatRoundTrip(t *testing.T) {
	segs := []Segment{
		{StartMs: 201_000, EndMs: 465_000, Title: `Say "Hi"`, Performer: "Original Artist"},
		{StartMs: 540_000, EndMs: 720_000, Title: "Next"},
		{StartMs: 720_000, EndMs: 930_000, Title: "Last"},
	}
	text := Format("stream.mp3", segs, 1_000_000)
	sh := Parse(text)
	segs[0].Title = "Say 'Hi'"
	if sh.Files != 1 || !reflect.DeepEqual(sh.Segments, segs) {
		t.Fatalf("round trip = %+v\n%s", sh.Segments, text)
	}
	// A last segment ending with the file needs no END remark and parses as open-ended.
	sh = Parse(Format("a.flac", []Segment{{StartMs: 1000, EndMs: 5000}}, 5000))
	if want := []Segment{{StartMs: 1000, EndMs: -1}}; !reflect.DeepEqual(sh.Segments, want) {
		t.Fatalf("open-ended = %+v", sh.Segments)
	}
}

// Rewriting a sheet changes only its segments: the album lines, the FILE type and the other
// lines of a track that still starts where it did are kept; an emptied artist stays empty.
func TestUpdateKeepsTheRestOfTheSheet(t *testing.T) {
	old := "\xef\xbb\xbfREM GENRE Pop\nREM DATE 2001\nPERFORMER \"Band\"\nTITLE \"Album\"\nCATALOG 0123456789012\n" +
		"FILE \"disc.flac\" FLAC\n" +
		"  TRACK 01 AUDIO\n    TITLE \"One\"\n    ISRC AAAA00000001\n    FLAGS DCP\n    INDEX 01 00:00:00\n" +
		"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    ISRC AAAA00000002\n    INDEX 01 03:00:00\n    POSTGAP 00:02:00\n"
	segs := []Segment{
		{StartMs: 0, EndMs: 180_000, Title: "One (edit)"},
		{StartMs: 190_000, EndMs: 300_000, Title: "Two", Performer: "Guest"},
	}
	text := Update(old, "disc.flac", segs, 300_000)
	for _, want := range []string{"REM GENRE Pop\n", "REM DATE 2001\n", "TITLE \"Album\"\n", "CATALOG 0123456789012\n",
		"FILE \"disc.flac\" FLAC\n", "ISRC AAAA00000001\n", "FLAGS DCP\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	// Track 2 moved: its own lines belonged to the old start.
	if strings.Contains(text, "AAAA00000002") || strings.Contains(text, "POSTGAP") {
		t.Errorf("moved track kept its old lines:\n%s", text)
	}
	sh := Parse(text)
	want := []Segment{{StartMs: 0, EndMs: 180_000, Title: "One (edit)"}, {StartMs: 190_000, EndMs: -1, Title: "Two", Performer: "Guest"}}
	if sh.Title != "Album" || sh.Performer != "Band" || !reflect.DeepEqual(sh.Segments, want) {
		t.Fatalf("Parse(Update) = %+v\n%s", sh, text)
	}
	// Writing the result again changes nothing (no second Rainy comment, no duplicated lines).
	if again := Update(text, "disc.flac", segs, 300_000); again != text {
		t.Fatalf("not stable:\n%s\n---\n%s", text, again)
	}
}

// A renamed audio file renames the FILE entry that names it (any extension, any case), and
// nothing else in the sheet; a sheet naming another file, or several, is left alone.
func TestRetarget(t *testing.T) {
	in := "\xef\xbb\xbfREM X\r\nFILE \"Album.WAV\" WAVE\r\n  TRACK 01 AUDIO\r\n    INDEX 01 00:00:00\r\n"
	out, ok := Retarget(in, "album.flac", "Band - Album.flac")
	if want := "\xef\xbb\xbfREM X\r\nFILE \"Band - Album.WAV\" WAVE\r\n  TRACK 01 AUDIO\r\n    INDEX 01 00:00:00\r\n"; !ok || out != want {
		t.Fatalf("Retarget = %q, %v", out, ok)
	}
	for _, text := range []string{
		"FILE \"Other.flac\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\n",
		"FILE \"Album.flac\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nFILE \"Album2.flac\" WAVE\nTRACK 02 AUDIO\nINDEX 01 00:00:00\n",
	} {
		if got, ok := Retarget(text, "Album.flac", "New.flac"); ok || got != text {
			t.Errorf("Retarget changed %q to %q", text, got)
		}
	}
}
