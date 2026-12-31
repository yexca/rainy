// Package lyrics parses lyrics, loads them from a sidecar or a tag, and pairs lines with translations: docs/architecture/contract.md §5.10.
package lyrics

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"

	"rainy/internal/model"
)

const (
	SourceLRC      = "lrc"
	SourceEmbedded = "embedded"
	SourceNone     = "none"
)

const maxSidecarSize = 1 << 20

type Line struct {
	Start int64
	Text  string
	Words []Word
	early int64 // ms before Start that the line begins, where Start is held at 0
}

type Word struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Text  string `json:"text"`
}

type Lyrics struct {
	Synced bool
	Lines  []Line
	Source string
	Raw    string
	Offset int64
	Lang   string
}

var (
	timeTag   = regexp.MustCompile(`^\[\s*(\d{1,4}):(\d{1,2})(?:[.:](\d{1,3}))?\s*\]`)
	metaTag   = regexp.MustCompile(`^\[\s*([A-Za-z#]+)\s*:(.*)\]$`)
	wordStamp = regexp.MustCompile(`<\s*\d{1,4}:\d{1,2}(?:[.:]\d{1,3})?\s*>`)
	// A bracketed stamp needs a fraction: "[12:30]" in a line is more likely text.
	wordMark = regexp.MustCompile(`<\s*(\d{1,4}):(\d{1,2})(?:[.:](\d{1,3}))?\s*>|\[\s*(\d{1,4}):(\d{1,2})[.:](\d{1,3})\s*\]`)
	spaces   = regexp.MustCompile(`[ \t]{2,}`)
)

var metaKeys = map[string]bool{
	"ti": true, "ar": true, "al": true, "au": true, "by": true, "re": true, "ve": true,
	"tool": true, "length": true, "offset": true, "la": true, "lang": true, "language": true, "#": true,
}

func parseTime(min, sec, frac string) (int64, bool) {
	m, err1 := strconv.ParseInt(min, 10, 64)
	s, err2 := strconv.ParseInt(sec, 10, 64)
	if err1 != nil || err2 != nil || s >= 60 {
		return 0, false
	}
	ms := (m*60 + s) * 1000
	switch len(frac) {
	case 0:
	case 1:
		f, _ := strconv.ParseInt(frac, 10, 64)
		ms += f * 100
	case 2:
		f, _ := strconv.ParseInt(frac, 10, 64)
		ms += f * 10
	default:
		f, _ := strconv.ParseInt(frac, 10, 64)
		ms += f
	}
	return ms, true
}

func cleanText(s string) string {
	if strings.IndexByte(s, '<') >= 0 {
		s = wordStamp.ReplaceAllString(s, "")
		s = spaces.ReplaceAllString(s, " ")
	}
	return strings.TrimSpace(s)
}

func splitWords(line string, start int64) (string, []Word) {
	marks := wordMark.FindAllStringSubmatchIndex(line, -1)
	if marks == nil {
		return cleanText(line), nil
	}
	var (
		text  = make([]byte, 0, len(line))
		words []Word
		ends  []int // end offsets in text; a word begins where the one before ends
		valid = true
	)
	add := func(at int64, part string) {
		blank := strings.TrimSpace(part) == ""
		if n := len(words); n > 0 && words[n-1].End < 0 {
			words[n-1].End = at
		}
		if !blank {
			words, ends = append(words, Word{Start: at, End: -1}), append(ends, 0)
		}
		for i := range len(part) {
			c := part[i]
			if n := len(text); (c == ' ' || c == '\t') && n > 0 && (text[n-1] == ' ' || text[n-1] == '\t') {
				text[n-1] = ' ' // a run of blanks is one space, which stays with the word before
				continue
			}
			text = append(text, c)
		}
		if n := len(ends); n > 0 {
			ends[n-1] = len(text)
		}
	}
	group := func(m []int, i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return line[m[2*i]:m[2*i+1]]
	}
	if head := line[:marks[0][0]]; strings.TrimSpace(head) != "" {
		add(start, head)
	} else {
		start = 0 // the first stamp may be a little before the line's
	}
	for i, m := range marks {
		at, ok := parseTime(group(m, 1)+group(m, 4), group(m, 2)+group(m, 5), group(m, 3)+group(m, 6))
		valid = valid && ok && at >= start
		start = at
		end := len(line)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		add(at, line[m[1]:end])
	}

	clean := strings.TrimSpace(string(text))
	if !valid || len(words) == 0 {
		return clean, nil
	}
	lead := len(text) - len(strings.TrimLeftFunc(string(text), unicode.IsSpace))
	from := 0
	for i, end := range ends {
		to := min(end-lead, len(clean))
		words[i].Text = clean[from:to]
		from = to
	}
	return clean, words
}

const (
	// Bounds against quadratic amplification: thousands of leading time tags on thousands of lines.
	maxStampsPerLine = 64
	maxParsedLines   = 10000
)

func Parse(text string) *Lyrics {
	text = strings.TrimPrefix(text, string(rune(0xFEFF)))
	l := &Lyrics{Lines: []Line{}, Raw: text, Source: SourceNone}

	var timed, plain []Line
	var prevStamps []int64
	byWord := false
	// Removing a stamp must not join the bytes around it to another character, and the offsets of
	// words count bytes: the lines have to be valid UTF-8.
	for _, raw := range splitLines(strings.ToValidUTF8(text, string(utf8.RuneError))) {
		if len(timed) >= maxParsedLines && len(plain) >= maxParsedLines {
			break
		}
		line := strings.TrimSpace(raw)
		var stamps []int64
		tagged := false
		for {
			m := timeTag.FindStringSubmatch(line)
			if m == nil {
				break
			}
			tagged = true
			if ms, ok := parseTime(m[1], m[2], m[3]); ok && len(stamps) < maxStampsPerLine {
				stamps = append(stamps, ms)
			}
			line = line[len(m[0]):]
		}
		if tagged && len(stamps) == 0 {
			continue
		}
		if len(stamps) > 0 {
			t, words := splitWords(line, stamps[0])
			if len(stamps) > 1 {
				words = nil
			}
			byWord = byWord || len(words) > 1
			for _, ms := range stamps {
				if len(timed) >= maxParsedLines {
					break
				}
				timed = append(timed, Line{Start: ms, Text: t, Words: words})
			}
			prevStamps = stamps
			if t == "" {
				prevStamps = nil
			}
			continue
		}
		if m := metaTag.FindStringSubmatch(line); m != nil && metaKeys[strings.ToLower(m[1])] {
			value := strings.TrimSpace(m[2])
			switch strings.ToLower(m[1]) {
			case "offset":
				if v, err := strconv.ParseInt(strings.TrimPrefix(value, "+"), 10, 64); err == nil {
					l.Offset = v
				}
			case "la", "lang", "language":
				l.Lang = value
			}
			continue
		}
		t := cleanText(line)
		if len(plain) < maxParsedLines {
			plain = append(plain, Line{Start: -1, Text: t})
		}
		if t != "" {
			for _, ms := range prevStamps {
				if len(timed) >= maxParsedLines {
					break
				}
				timed = append(timed, Line{Start: ms, Text: t})
			}
		}
	}

	if len(timed) > 0 {
		sort.SliceStable(timed, func(i, j int) bool { return timed[i].Start < timed[j].Start })
		for i := range timed {
			line := &timed[i]
			line.early = max(l.Offset-line.Start, 0)
			line.Start = max(line.Start-l.Offset, 0)
			if !byWord {
				line.Words = nil
			}
			for j := range line.Words {
				w := &line.Words[j]
				w.Start = max(w.Start-l.Offset, 0)
				if w.End >= 0 {
					w.End = max(w.End-l.Offset, 0)
				}
			}
		}
		l.Synced, l.Lines = true, timed
	} else {
		l.Lines = compactPlain(plain)
	}
	if len(l.Lines) > 0 {
		l.Source = SourceEmbedded
	}
	return l
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

func compactPlain(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for _, ln := range lines {
		if ln.Text == "" && (len(out) == 0 || out[len(out)-1].Text == "") {
			continue
		}
		out = append(out, ln)
	}
	for len(out) > 0 && out[len(out)-1].Text == "" {
		out = out[:len(out)-1]
	}
	return out
}

func LrcPath(audioAbsPath string) string {
	return strings.TrimSuffix(audioAbsPath, filepath.Ext(audioAbsPath)) + ".lrc"
}

func Load(t *model.Track, audioAbsPath string) (*Lyrics, error) {
	return LoadWithPriority(t, audioAbsPath, model.LyricsPriorityLRC)
}

func LoadWithPriority(t *model.Track, audioAbsPath, priority string) (*Lyrics, error) {
	if priority == model.LyricsPriorityEmbedded {
		if l := loadEmbedded(t); l != nil {
			return l, nil
		}
		if l := loadSidecar(audioAbsPath); l != nil {
			return l, nil
		}
	} else {
		if l := loadSidecar(audioAbsPath); l != nil {
			return l, nil
		}
		if l := loadEmbedded(t); l != nil {
			return l, nil
		}
	}
	return &Lyrics{Lines: []Line{}, Source: SourceNone}, nil
}

func loadSidecar(audioAbsPath string) *Lyrics {
	if audioAbsPath == "" {
		return nil
	}
	base := strings.TrimSuffix(audioAbsPath, filepath.Ext(audioAbsPath))
	for _, p := range []string{base + ".lrc", base + ".LRC"} {
		text, err := readSidecar(p)
		if err != nil || strings.TrimSpace(text) == "" {
			continue
		}
		if l := Parse(text); len(l.Lines) > 0 {
			l.Source = SourceLRC
			return l
		}
	}
	return nil
}

func loadEmbedded(t *model.Track) *Lyrics {
	if t == nil || strings.TrimSpace(t.Lyrics) == "" {
		return nil
	}
	if l := Parse(t.Lyrics); len(l.Lines) > 0 {
		l.Source = SourceEmbedded
		return l
	}
	return nil
}

var errTooLarge = errors.New("lyrics: sidecar file too large")

// Never follows a link; SameFile catches one put in place after the Lstat.
func readSidecar(path string) (string, error) {
	lfi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !lfi.Mode().IsRegular() {
		return "", fs.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || !os.SameFile(lfi, fi) {
		return "", fs.ErrNotExist
	}
	b, err := io.ReadAll(io.LimitReader(f, maxSidecarSize+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxSidecarSize {
		return "", errTooLarge
	}
	return DecodeText(b), nil
}

func DecodeText(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:])
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return decodeUTF16(b[2:], false)
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return decodeUTF16(b[2:], true)
	case utf8.Valid(b):
		return string(b)
	}
	replacement := string(utf8.RuneError)
	// GB18030 accepts almost any byte sequence, so it cannot be the first judge.
	if out, err := japanese.ShiftJIS.NewDecoder().Bytes(b); err == nil {
		if s := string(out); !strings.Contains(s, replacement) && hasKana(s) {
			return s
		}
	}
	best, bestBad := strings.ToValidUTF8(string(b), replacement), -1
	for _, enc := range []encoding.Encoding{simplifiedchinese.GB18030, traditionalchinese.Big5, japanese.ShiftJIS} {
		out, err := enc.NewDecoder().Bytes(b)
		if err != nil {
			continue
		}
		bad := strings.Count(string(out), replacement)
		if bestBad < 0 || bad < bestBad {
			best, bestBad = string(out), bad
		}
	}
	return best
}

func hasKana(s string) bool {
	for _, r := range s {
		if r >= 0x3041 && r <= 0x30FF {
			return true
		}
	}
	return false
}

func decodeUTF16(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}
