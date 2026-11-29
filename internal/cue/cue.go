// Package cue reads and writes the cue sheets that describe the segments of one audio file:
// the songs of a recorded live stream, or the tracks of a single-file CD image
// (docs/architecture/contract.md §5.8).
//
// Only sheets with exactly one FILE entry describe segments. A track starts at its INDEX 01;
// it ends at `REM RAINY END` inside the track when present, else at the next track's INDEX 00
// (the gap before the next song), else at the next track's INDEX 01, else at the end of the
// file (End = -1).
package cue

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// MaxTracks is the most tracks a cue sheet can hold (TRACK 01–99).
const MaxTracks = 99

// bom is the UTF-8 byte order mark some editors write at the start of a sheet.
const bom = "\xef\xbb\xbf"

// FramesPerSecond is the resolution of cue sheet times (mm:ss:ff).
const FramesPerSecond = 75

// Segment is one track of a cue sheet, in milliseconds from the start of the file.
type Segment struct {
	StartMs   int64
	EndMs     int64 // -1: the end of the file
	Title     string
	Performer string
}

// Sheet is a parsed cue sheet.
type Sheet struct {
	Files     int // FILE entries; only a sheet with exactly one describes segments
	Title     string
	Performer string
	Segments  []Segment
}

type track struct {
	index0, index1, end int64 // -1 = absent
	title, performer    string
	hasPerformer        bool // a PERFORMER line, even an empty one, overrides the sheet's
}

// Parse reads a cue sheet. Unknown commands are ignored; tracks without an INDEX 01 are left
// out. Segments are in time order and never overlap; when two tracks start at the same time
// only the first is kept.
func Parse(text string) Sheet {
	var sh Sheet
	var tracks []*track
	var cur *track
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(strings.TrimPrefix(line, bom))
		cmd, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		switch strings.ToUpper(cmd) {
		case "FILE":
			sh.Files++
		case "TRACK":
			cur = &track{index0: -1, index1: -1, end: -1}
			tracks = append(tracks, cur)
		case "TITLE":
			if cur != nil {
				cur.title = unquote(rest)
			} else {
				sh.Title = unquote(rest)
			}
		case "PERFORMER":
			if cur != nil {
				cur.performer, cur.hasPerformer = unquote(rest), true
			} else {
				sh.Performer = unquote(rest)
			}
		case "INDEX":
			if cur == nil {
				continue
			}
			num, at, _ := strings.Cut(rest, " ")
			ms, ok := ParseTime(strings.TrimSpace(at))
			if !ok {
				continue
			}
			n, err := strconv.Atoi(num)
			if err != nil {
				continue
			}
			switch n {
			case 0:
				cur.index0 = ms
			case 1:
				cur.index1 = ms
			}
		case "REM":
			if cur == nil {
				continue
			}
			kind, value, _ := strings.Cut(rest, " ")
			if !strings.EqualFold(kind, "RAINY") {
				continue
			}
			key, at, _ := strings.Cut(strings.TrimSpace(value), " ")
			if ms, ok := ParseTime(strings.TrimSpace(at)); ok && strings.EqualFold(key, "END") {
				cur.end = ms
			}
		}
	}

	var valid []*track
	for _, t := range tracks {
		if t.index1 >= 0 && (len(valid) == 0 || t.index1 > valid[len(valid)-1].index1) {
			valid = append(valid, t)
		}
	}
	for i, t := range valid {
		end := t.end
		if i+1 < len(valid) {
			next := valid[i+1]
			limit := next.index1
			if next.index0 >= 0 && next.index0 < next.index1 && next.index0 > t.index1 {
				limit = next.index0
			}
			if end < 0 || end > limit {
				end = limit
			}
		}
		if end >= 0 && end <= t.index1 {
			continue
		}
		performer := t.performer
		if !t.hasPerformer {
			performer = sh.Performer
		}
		sh.Segments = append(sh.Segments, Segment{StartMs: t.index1, EndMs: end, Title: t.title, Performer: performer})
		if len(sh.Segments) == MaxTracks {
			break
		}
	}
	return sh
}

// unquote returns a cue string argument: the text between the first pair of double quotes,
// or the whole (trimmed) argument when it is not quoted.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			return strings.TrimSpace(s[1 : 1+end])
		}
		return strings.TrimSpace(s[1:])
	}
	return s
}

// ParseTime parses mm:ss:ff (minutes may exceed 99) into milliseconds.
func ParseTime(s string) (int64, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	var n [3]int64
	for i, p := range parts {
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil || v < 0 || p == "" {
			return 0, false
		}
		n[i] = v
	}
	if n[1] >= 60 || n[2] >= FramesPerSecond || n[0] > 100_000 {
		return 0, false
	}
	return (n[0]*60+n[1])*1000 + int64(math.Round(float64(n[2])*1000/FramesPerSecond)), true
}

// FormatTime formats milliseconds as mm:ss:ff, rounded to the nearest frame.
func FormatTime(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	frames := int64(math.Round(float64(ms) * FramesPerSecond / 1000))
	sec := frames / FramesPerSecond
	return fmt.Sprintf("%02d:%02d:%02d", sec/60, sec%60, frames%FramesPerSecond)
}

// Format writes a cue sheet for the segments of the audio file named filename (segments in
// time order, not overlapping). durationMs is the length of the file: a last segment ending
// earlier gets a `REM RAINY END`. A gap before a segment becomes its INDEX 00.
func Format(filename string, segs []Segment, durationMs int64) string {
	return Update("", filename, segs, durationMs)
}

// Update is Format for a sheet that replaces old (a sheet of one file, or "" for none). It keeps
// what old says besides the segments: its lines outside tracks (album TITLE and PERFORMER, REM
// DATE and GENRE, CATALOG, …, written before FILE), the FILE type, and the other lines (ISRC,
// FLAGS, SONGWRITER, PREGAP, POSTGAP, REM …) of each track whose INDEX 01 is unchanged.
func Update(old, filename string, segs []Segment, durationMs int64) string {
	l := readLayout(old)
	var b strings.Builder
	b.WriteString(rainyComment + "\n")
	for _, line := range l.header {
		b.WriteString(line + "\n")
	}
	fileType := l.fileType
	if fileType == "" {
		fileType = "WAVE"
		if strings.EqualFold(filepath.Ext(filename), ".mp3") {
			fileType = "MP3"
		}
	}
	fmt.Fprintf(&b, "FILE %s %s\n", quote(filename), fileType)
	prevEnd := int64(0)
	for i, s := range segs {
		start := FormatTime(s.StartMs)
		var before, after []string
		for _, line := range l.extras[start] {
			if cmd, _, _ := strings.Cut(line, " "); strings.EqualFold(cmd, "POSTGAP") {
				after = append(after, line)
			} else {
				before = append(before, line)
			}
		}
		fmt.Fprintf(&b, "  TRACK %02d AUDIO\n", i+1)
		if s.Title != "" {
			fmt.Fprintf(&b, "    TITLE %s\n", quote(s.Title))
		}
		// An empty PERFORMER keeps the sheet's from applying to this track.
		if s.Performer != "" || l.performer {
			fmt.Fprintf(&b, "    PERFORMER %s\n", quote(s.Performer))
		}
		for _, line := range before {
			b.WriteString("    " + line + "\n")
		}
		if i > 0 && prevEnd >= 0 && FormatTime(prevEnd) != start && prevEnd < s.StartMs {
			fmt.Fprintf(&b, "    INDEX 00 %s\n", FormatTime(prevEnd))
		}
		fmt.Fprintf(&b, "    INDEX 01 %s\n", start)
		for _, line := range after {
			b.WriteString("    " + line + "\n")
		}
		last := i == len(segs)-1
		if last && s.EndMs >= 0 && (durationMs <= 0 || (s.EndMs < durationMs && FormatTime(s.EndMs) != FormatTime(durationMs))) {
			fmt.Fprintf(&b, "    REM RAINY END %s\n", FormatTime(s.EndMs))
		}
		prevEnd = s.EndMs
	}
	return b.String()
}

// Retarget points the FILE entry of a sheet of one file at an audio file renamed from oldName
// to newName: a FILE whose name has oldName's stem (case-insensitively; "Album.wav" for
// "Album.flac") gets newName's stem, keeping its own extension. The rest of the text, line
// endings included, is unchanged. ok is false when nothing changed.
func Retarget(text, oldName, newName string) (out string, ok bool) {
	if Parse(text).Files != 1 {
		return text, false
	}
	oldStem := strings.TrimSuffix(oldName, filepath.Ext(oldName))
	newStem := strings.TrimSuffix(newName, filepath.Ext(newName))
	var b strings.Builder
	for line := range strings.Lines(text) {
		body := strings.TrimRight(line, "\r\n")
		eol := line[len(body):]
		trimmed := strings.TrimSpace(strings.TrimPrefix(body, bom))
		if cmd, rest, _ := strings.Cut(trimmed, " "); !ok && strings.EqualFold(cmd, "FILE") {
			name, typ := fileArg(strings.TrimSpace(rest))
			if ext := filepath.Ext(name); strings.EqualFold(strings.TrimSuffix(name, ext), oldStem) && oldStem != newStem {
				lead := body[:strings.Index(body, cmd)]
				body, ok = lead+"FILE "+quote(newStem+ext)+" "+typ, true
			}
		}
		b.WriteString(body + eol)
	}
	if !ok {
		return text, false
	}
	return b.String(), true
}

// fileArg splits a FILE argument (`"name with spaces" WAVE`, `name WAVE`) into name and type.
func fileArg(arg string) (name, typ string) {
	if strings.HasPrefix(arg, `"`) {
		if end := strings.Index(arg[1:], `"`); end >= 0 {
			return arg[1 : 1+end], strings.TrimSpace(arg[2+end:])
		}
	}
	name, typ, _ = strings.Cut(arg, " ")
	return name, strings.TrimSpace(typ)
}

// rainyComment starts the sheets Rainy writes.
const rainyComment = `REM COMMENT "Rainy"`

// layout is what a sheet says besides its segments (Update).
type layout struct {
	header    []string            // lines outside tracks other than FILE and Rainy's comment
	performer bool                // the header has a PERFORMER
	fileType  string              // of the first FILE; "" = none
	extras    map[string][]string // FormatTime(INDEX 01) → the track's other lines
}

func readLayout(text string) layout {
	l := layout{extras: map[string][]string{}}
	seenFile, inTrack := false, false // the type of the first FILE counts
	var lines []string
	start := ""
	flush := func() {
		if _, dup := l.extras[start]; start != "" && len(lines) > 0 && !dup {
			l.extras[start] = lines
		}
		lines, start = nil, ""
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(strings.TrimPrefix(line, bom))
		if line == "" {
			continue
		}
		cmd, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		switch up := strings.ToUpper(cmd); {
		case up == "FILE":
			if !seenFile {
				l.fileType = fileTypeOf(rest)
			}
			seenFile = true
		case up == "TRACK":
			flush()
			inTrack = true
		case !inTrack:
			if !strings.EqualFold(line, rainyComment) {
				l.header = append(l.header, line)
				l.performer = l.performer || up == "PERFORMER"
			}
		case up == "INDEX":
			if num, at, _ := strings.Cut(rest, " "); strings.TrimLeft(num, "0") == "1" {
				if ms, ok := ParseTime(strings.TrimSpace(at)); ok {
					start = FormatTime(ms)
				}
			}
		case up == "TITLE", up == "PERFORMER":
		case up == "REM" && isRainyRem(rest):
		default:
			lines = append(lines, line)
		}
	}
	flush()
	return l
}

// fileTypeOf returns the type of a FILE argument (`"name" WAVE`), or "".
func fileTypeOf(arg string) string {
	f := strings.Fields(arg)
	if len(f) < 2 {
		return ""
	}
	t := f[len(f)-1]
	for _, r := range t {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return strings.ToUpper(t)
}

func isRainyRem(rest string) bool {
	kind, _, _ := strings.Cut(rest, " ")
	return strings.EqualFold(kind, "RAINY")
}

// quote returns s as a cue string argument. Cue sheets cannot escape a double quote, so it
// becomes a single one; line breaks become spaces.
func quote(s string) string {
	s = strings.NewReplacer(`"`, `'`, "\r", " ", "\n", " ").Replace(s)
	return `"` + s + `"`
}
