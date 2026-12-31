package lyrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"

	"rainy/internal/model"
)

func TestParseLRC(t *testing.T) {
	text := string(rune(0xFEFF)) + "[ti:Song]\r\n[ar:Artist]\r\n[la:ja]\r\n[length: 03:20]\r\n" +
		"[00:01.00]first\r\n" +
		"[00:12.34][01:02.5]chorus  line\r\n" +
		"[00:05.123]<00:05.123>word <00:05.600>by <00:06.000>word\r\n" +
		"[00:20:50]colon fraction\r\n" +
		"[00:30]\r\n" +
		"[02:00.00] \r\n" +
		"stray untimed line\r\n"
	l := Parse(text)
	if !l.Synced || l.Source != SourceEmbedded || l.Lang != "ja" || l.Offset != 0 {
		t.Fatalf("meta: %+v", l)
	}
	want := []Line{
		{Start: 1000, Text: "first"},
		{Start: 5123, Text: "word by word", Words: []Word{{5123, 5600, "word "}, {5600, 6000, "by "}, {6000, -1, "word"}}},
		{Start: 12340, Text: "chorus  line"},
		{Start: 20500, Text: "colon fraction"},
		{Start: 30000, Text: ""},
		{Start: 62500, Text: "chorus  line"},
		{Start: 120000, Text: ""},
	}
	if !reflect.DeepEqual(l.Lines, want) {
		t.Fatalf("lines:\n got %+v\nwant %+v", l.Lines, want)
	}
	if l.Raw[0] == 0xEF || l.Raw[:4] != "[ti:" {
		t.Error("raw must be kept without BOM")
	}
}

func TestParseWords(t *testing.T) {
	cases := []struct {
		name, text string
		want       []Line
	}{
		{"bracketed stamps, the first word timed by the line, an end stamp", "[00:01.00]下[00:01.30]雨[00:01.80]天[00:02.50]",
			[]Line{{Start: 1000, Text: "下雨天", Words: []Word{{1000, 1300, "下"}, {1300, 1800, "雨"}, {1800, 2500, "天"}}}}},
		{"spaces around stamps", "[00:01.00] <00:01.00>  Hello <00:01.50> \t rainy  <00:01.90>day <00:02.40> ",
			[]Line{{Start: 1000, Text: "Hello rainy day", Words: []Word{{1000, 1500, "Hello "}, {1500, 1900, "rainy "}, {1900, 2400, "day"}}}}},
		{"a pause between words", "[00:01.00]<00:01.00>one<00:01.20> <00:02.00>two",
			[]Line{{Start: 1000, Text: "one two", Words: []Word{{1000, 1200, "one "}, {2000, -1, "two"}}}}},
		{"a word a little before its line", "[00:01.00]<00:00.90>one <00:01.20>two",
			[]Line{{Start: 1000, Text: "one two", Words: []Word{{900, 1200, "one "}, {1200, -1, "two"}}}}},
		{"the offset moves words too", "[offset:+950]\n[00:01.00]<00:00.90>one <00:01.20>two<00:01.50>",
			[]Line{{Start: 50, Text: "one two", Words: []Word{{0, 250, "one "}, {250, 550, "two"}}}}},
		{"one word in a file timed by word, its translation without", "[00:01.00]<00:01.00>Oh<00:01.50>\n[00:01.00]噢\n[00:02.00]<00:02.00>rainy <00:02.40>day",
			[]Line{
				{Start: 1000, Text: "Oh", Words: []Word{{1000, 1500, "Oh"}}},
				{Start: 1000, Text: "噢"},
				{Start: 2000, Text: "rainy day", Words: []Word{{2000, 2400, "rainy "}, {2400, -1, "day"}}},
			}},
		{"stamps that only end the lines", "[00:01.00]one line[00:02.00]\n[00:03.00]another[00:04.00]",
			[]Line{{Start: 1000, Text: "one line"}, {Start: 3000, Text: "another"}}},
		{"stamps going back or invalid", "[00:01.00]<00:01.50>one <00:01.20>two\n[00:02.00]one <00:01.00>two\n[00:03.00]<00:03.00>one <00:75.00>two",
			[]Line{{Start: 1000, Text: "one two"}, {Start: 2000, Text: "one two"}, {Start: 3000, Text: "one two"}}},
		{"a line sung twice", "[00:01.00][00:05.00]<00:01.00>one <00:01.50>two",
			[]Line{{Start: 1000, Text: "one two"}, {Start: 5000, Text: "one two"}}},
		{"a time without a fraction is text", "[00:01.00]meet me at [12:30] <3",
			[]Line{{Start: 1000, Text: "meet me at [12:30] <3"}}},
		{"invalid UTF-8 around a stamp does not join to a space", "[00:01.00]\xe3<00:01.00>\x80\x80",
			[]Line{{Start: 1000, Text: "\uFFFD\uFFFD", Words: []Word{{1000, 1000, "\uFFFD"}, {1000, -1, "\uFFFD"}}}}},
	}
	for _, c := range cases {
		l := Parse(c.text)
		if !l.Synced || !reflect.DeepEqual(l.Lines, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, l.Lines, c.want)
		}
		for _, line := range l.Lines {
			joined := ""
			for _, w := range line.Words {
				joined += w.Text
			}
			if line.Words != nil && joined != line.Text {
				t.Errorf("%s: words join to %q, the line is %q", c.name, joined, line.Text)
			}
		}
	}
}

func TestParseOffset(t *testing.T) {
	l := Parse("[offset:+500]\n[00:01.00]a\n[00:00.20]b\n")
	if l.Offset != 500 || !reflect.DeepEqual(l.Lines, []Line{{Start: 0, Text: "b", early: 300}, {Start: 500, Text: "a"}}) {
		t.Fatalf("%+v", l)
	}
	l = Parse("[offset:-250]\n[00:01.00]a")
	if l.Offset != -250 || l.Lines[0].Start != 1250 {
		t.Fatalf("%+v", l)
	}
	l = Parse("[offset:abc]\n[00:01.00]a")
	if l.Offset != 0 || l.Lines[0].Start != 1000 {
		t.Fatalf("%+v", l)
	}
}

func TestParseMillisAndBadTags(t *testing.T) {
	l := Parse("[01:02.345]ms\n[00:61.00]bad seconds\n[1:02.3]tenths\n[100:00.00]long")
	want := []Line{{Start: 62300, Text: "tenths"}, {Start: 62345, Text: "ms"}, {Start: 6000000, Text: "long"}}
	// "[00:61.00]" is not a valid time: the line is dropped from synced output (but keeps no stamp).
	if !l.Synced || !reflect.DeepEqual(l.Lines, want) {
		t.Fatalf("got %+v", l.Lines)
	}
}

func TestParsePlain(t *testing.T) {
	l := Parse("\n\nLine one\r\nLine two\n\n\n[Chorus]\nLa la <not a stamp>\n\n")
	if l.Synced || l.Source != SourceEmbedded {
		t.Fatalf("%+v", l)
	}
	want := []Line{{Start: -1, Text: "Line one"}, {Start: -1, Text: "Line two"}, {Start: -1, Text: ""}, {Start: -1, Text: "[Chorus]"}, {Start: -1, Text: "La la <not a stamp>"}}
	if !reflect.DeepEqual(l.Lines, want) {
		t.Fatalf("got %+v", l.Lines)
	}
}

func TestParseEmpty(t *testing.T) {
	for _, s := range []string{"", "   \n\n", "[ar:Only]\n[ti:Meta]"} {
		l := Parse(s)
		if l.Synced || len(l.Lines) != 0 || l.Lines == nil || l.Source != SourceNone {
			t.Errorf("%q: %+v", s, l)
		}
	}
	b, _ := json.Marshal(Parse("").Display())
	if string(b) != `{"synced":false,"lines":[],"source":"none","raw":"","offset":0,"lang":""}` {
		t.Errorf("json %s", b)
	}
}

func TestLrcPath(t *testing.T) {
	if got := LrcPath(filepath.Join("a", "b.c", "song.flac")); got != filepath.Join("a", "b.c", "song.lrc") {
		t.Errorf("got %q", got)
	}
	if got := LrcPath("noext"); got != "noext.lrc" {
		t.Errorf("got %q", got)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(dir, "song.flac")
	tr := &model.Track{Lyrics: "embedded plain"}

	// Embedded only.
	l, err := Load(tr, audio)
	if err != nil || l.Source != SourceEmbedded || l.Synced || l.Lines[0].Text != "embedded plain" {
		t.Fatalf("embedded: %+v %v", l, err)
	}
	// Sidecar wins.
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:01.00]from lrc"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err = Load(tr, audio)
	if err != nil || l.Source != SourceLRC || !l.Synced || l.Lines[0].Text != "from lrc" {
		t.Fatalf("sidecar: %+v %v", l, err)
	}
	// Empty sidecar falls back to embedded.
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if l, _ = Load(tr, audio); l.Source != SourceEmbedded {
		t.Fatalf("empty sidecar: %+v", l)
	}
	// Nothing.
	l, err = Load(&model.Track{}, filepath.Join(dir, "other.mp3"))
	if err != nil || l.Source != SourceNone || l.Lines == nil || len(l.Lines) != 0 {
		t.Fatalf("none: %+v %v", l, err)
	}
	if l, _ = Load(nil, ""); l.Source != SourceNone {
		t.Fatal("nil track")
	}
	// A directory named like the sidecar is ignored.
	if err := os.Mkdir(filepath.Join(dir, "dir.lrc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if l, _ = Load(&model.Track{}, filepath.Join(dir, "dir.mp3")); l.Source != SourceNone {
		t.Fatal("directory sidecar")
	}
	// Oversized sidecars are skipped.
	big := make([]byte, maxSidecarSize+10)
	for i := range big {
		big[i] = 'a'
	}
	if err := os.WriteFile(filepath.Join(dir, "big.lrc"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if l, _ = Load(&model.Track{Lyrics: "x"}, filepath.Join(dir, "big.mp3")); l.Source != SourceEmbedded {
		t.Fatal("oversized sidecar")
	}
}

func TestLoadWithPriority(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(dir, "song.flac")
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:01.00]from lrc"), 0o644); err != nil {
		t.Fatal(err)
	}
	both := &model.Track{Lyrics: "[00:02.00]from embedded"}

	l, err := LoadWithPriority(both, audio, model.LyricsPriorityLRC)
	if err != nil || l.Source != SourceLRC || l.Lines[0].Text != "from lrc" {
		t.Fatalf("lrc priority: %+v %v", l, err)
	}
	l, err = LoadWithPriority(both, audio, model.LyricsPriorityEmbedded)
	if err != nil || l.Source != SourceEmbedded || l.Lines[0].Text != "from embedded" {
		t.Fatalf("embedded priority: %+v %v", l, err)
	}
	// Embedded priority still falls back to sidecar when embedded is empty.
	l, err = LoadWithPriority(&model.Track{}, audio, model.LyricsPriorityEmbedded)
	if err != nil || l.Source != SourceLRC || l.Lines[0].Text != "from lrc" {
		t.Fatalf("embedded fallback to lrc: %+v %v", l, err)
	}
	// Empty/unknown priority defaults to sidecar first.
	l, err = LoadWithPriority(both, audio, "")
	if err != nil || l.Source != SourceLRC {
		t.Fatalf("default priority: %+v %v", l, err)
	}
}

func TestDecodeText(t *testing.T) {
	if got := DecodeText([]byte("\xEF\xBB\xBFhello")); got != "hello" {
		t.Errorf("utf8 bom: %q", got)
	}
	if got := DecodeText([]byte{0xFF, 0xFE, 'h', 0, 0x28, 0x96}); got != "h"+string(rune(0x9628)) {
		t.Errorf("utf16le: %q", got)
	}
	if got := DecodeText([]byte{0xFE, 0xFF, 0, 'h', 0, 'i'}); got != "hi" {
		t.Errorf("utf16be: %q", got)
	}
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String("[00:01.00]下雨天的歌词")
	if got := DecodeText([]byte(gbk)); got != "[00:01.00]下雨天的歌词" {
		t.Errorf("gbk: %q", got)
	}
	sjis, _ := japanese.ShiftJIS.NewEncoder().String("雨上がりの空")
	if got := DecodeText([]byte(sjis)); got != "雨上がりの空" {
		t.Errorf("shift-jis: %q", got)
	}
	if got := DecodeText([]byte("plain ascii")); got != "plain ascii" {
		t.Errorf("ascii: %q", got)
	}
}

func TestParseUntimedContinuationLines(t *testing.T) {
	// Untimed lines after a timed line (translations, wrapped text) keep its time; untimed
	// text before the first timed line and blank lines are dropped.
	l := Parse("Lyrics by someone\n[00:01.00]one\n一\n\n[00:02.00][00:04.00]chorus\n副歌\n[00:03.00]three")
	want := []Line{{Start: 1000, Text: "one"}, {Start: 1000, Text: "一"}, {Start: 2000, Text: "chorus"}, {Start: 2000, Text: "副歌"}, {Start: 3000, Text: "three"}, {Start: 4000, Text: "chorus"}, {Start: 4000, Text: "副歌"}}
	if !l.Synced || !reflect.DeepEqual(l.Lines, want) {
		t.Fatalf("got %+v", l.Lines)
	}
}

func TestLoadIgnoresSymlinkSidecar(t *testing.T) {
	lib := t.TempDir()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("[00:01.00]top-secret-data\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(lib, "song.flac")
	if err := os.WriteFile(audio, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretFile, filepath.Join(lib, "song.lrc")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got, err := Load(&model.Track{}, audio)
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != SourceNone || len(got.Lines) != 0 || got.Raw != "" {
		t.Fatalf("symlink sidecar was read: %+v", got)
	}
}

func TestParseBoundsQuadraticAmplification(t *testing.T) {
	var b strings.Builder
	for range 2000 {
		b.WriteString("[00:01.00]")
	}
	b.WriteString("head\n")
	for range 2000 {
		b.WriteString("a\n")
	}
	got := Parse(b.String())
	if len(got.Lines) > maxParsedLines {
		t.Fatalf("parsed %d lines, exceeds cap %d", len(got.Lines), maxParsedLines)
	}
}
