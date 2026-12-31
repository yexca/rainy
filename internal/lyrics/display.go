package lyrics

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Display struct {
	Synced bool          `json:"synced"`
	Lines  []DisplayLine `json:"lines"`
	Source string        `json:"source"`
	Raw    string        `json:"raw"`
	Offset int64         `json:"offset"`
	Lang   string        `json:"lang"`
}

type DisplayLine struct {
	Start        int64         `json:"start"`
	Text         string        `json:"text"`
	Lang         string        `json:"lang"`
	Translations []Translation `json:"translations"`
	Words        []Word        `json:"words,omitempty"`
}

type Translation struct {
	Text string `json:"text"`
	Lang string `json:"lang"`
}

const segmentLeadMs = 2000

func (l *Lyrics) Segment(startMs, endMs int64) *Lyrics {
	none := &Lyrics{Lines: []Line{}, Source: SourceNone}
	if !l.Synced {
		return none
	}
	shift := func(ms int64) int64 { return max(ms-startMs, 0) }
	lines := []Line{}
	for _, line := range l.Lines {
		if line.Start < startMs-segmentLeadMs || line.Start >= endMs {
			continue
		}
		line.early += max(startMs-line.Start, 0)
		line.Start = shift(line.Start)
		line.Words = slices.Clone(line.Words)
		for i := range line.Words {
			w := &line.Words[i]
			w.Start = shift(w.Start)
			if w.End >= 0 {
				w.End = shift(w.End)
			}
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return none
	}
	return &Lyrics{Synced: true, Lines: lines, Source: l.Source, Offset: l.Offset, Lang: l.Lang}
}

func (l *Lyrics) Display() *Display {
	lines := make([]DisplayLine, 0, len(l.Lines))
	for i, line := range l.Lines {
		text := strings.TrimFunc(line.Text, isBlank)
		together := i > 0 && l.Lines[i-1].Start == line.Start && l.Lines[i-1].early == line.early
		if n := len(lines); l.Synced && together && lines[n-1].Text != "" {
			prev := &lines[n-1]
			known := func(t Translation) bool { return t.Text == text }
			if text != "" && text != prev.Text && !slices.ContainsFunc(prev.Translations, known) {
				prev.Translations = append(prev.Translations, Translation{Text: text})
			}
			continue
		}
		lines = append(lines, DisplayLine{
			Start: line.Start, Text: text, Translations: []Translation{}, Words: wordsOf(text, line.Words),
		})
	}
	splitJoined(lines)
	for i := range lines {
		lines[i].Lang = guessLang(lines[i].Text)
		for j := range lines[i].Translations {
			t := &lines[i].Translations[j]
			t.Lang = guessLang(t.Text)
		}
	}
	return &Display{Synced: l.Synced, Lines: lines, Source: l.Source, Raw: l.Raw, Offset: l.Offset, Lang: l.Lang}
}

const (
	minSplitLines = 2
	minSplitRatio = 0.6
)

func splitJoined(lines []DisplayLine) {
	type split struct {
		line                  *DisplayLine
		original, translation string
	}
	var splits []split
	candidates := 0
	for i := range lines {
		line := &lines[i]
		if len(line.Translations) > 0 || !hasForeignText(line.Text) || creditLine.MatchString(line.Text) {
			continue
		}
		candidates++
		if original, translation, ok := splitBilingual(line.Text); ok {
			splits = append(splits, split{line, original, translation})
		}
	}
	if len(splits) < minSplitLines || float64(len(splits))/float64(candidates) < minSplitRatio {
		return
	}
	for _, s := range splits {
		s.line.Text = s.original
		s.line.Translations = []Translation{{Text: s.translation}}
		s.line.Words = wordsOf(s.original, s.line.Words)
	}
}

func wordsOf(text string, words []Word) []Word {
	var out []Word
	rest := text
	for _, w := range words {
		if rest == "" {
			break
		}
		switch {
		case strings.HasPrefix(rest, w.Text):
		case strings.HasPrefix(w.Text, rest):
			w.Text = rest
		default:
			return nil
		}
		out = append(out, w)
		rest = rest[len(w.Text):]
	}
	if rest != "" {
		return nil
	}
	return out
}

var (
	translationBrackets = map[rune]string{'」': "「", '』': "『", '）': "（", ')': "(", '】': "【"}
	creditLine          = regexp.MustCompile(`^\p{Han}{1,4}[\s\v\p{Z}\x{FEFF}]*[：:]`)
)

func splitBilingual(text string) (original, translation string, ok bool) {
	text = strings.TrimFunc(text, isBlank)
	if original, translation, ok = splitBracketed(text); ok {
		return original, translation, true
	}
	tokens := strings.FieldsFunc(text, isBlank)
	start := len(tokens)
	for start > 0 && kindOf(tokens[start-1]) != wordForeign {
		start--
	}
	// Leading punctuation ("♪", "—") of the Chinese run stays with the original.
	for start < len(tokens) && kindOf(tokens[start]) == wordNeutral {
		start++
	}
	if start > 0 && start < len(tokens) {
		original, after := strings.Join(tokens[:start], " "), tokens[start:]
		// A translation never starts with a Latin letter ("once「…」" is the end of the original).
		if !startsWithOtherLetter(after[0]) && canBeOriginal(original) && isChineseRun(after) {
			return original, strings.Join(after, " "), true
		}
	}
	// No space: only for originals without Han or kana, where the script change is unambiguous.
	at := strings.IndexFunc(text, func(r rune) bool {
		return unicode.Is(unicode.Han, r) || strings.ContainsRune("「『（【《〈", r)
	})
	if at <= 0 {
		return "", "", false
	}
	original, translation = strings.TrimFunc(text[:at], isBlank), text[at:]
	n := countLetters(original)
	if n.kana > 0 || n.han > 0 || !canBeOriginal(original) || !isChineseRun(strings.FieldsFunc(translation, isBlank)) {
		return "", "", false
	}
	return original, translation, true
}

func splitBracketed(text string) (original, translation string, ok bool) {
	closing, size := utf8.DecodeLastRuneInString(text)
	opening, ok := translationBrackets[closing]
	if !ok {
		return "", "", false
	}
	at := strings.LastIndex(text, opening)
	if at <= 0 {
		return "", "", false
	}
	original = strings.TrimFunc(text[:at], isBlank)
	translation = strings.TrimFunc(text[at+len(opening):len(text)-size], isBlank)
	if !canBeOriginal(original) || !isChineseRun(strings.FieldsFunc(translation, isBlank)) {
		return "", "", false
	}
	return original, translation, true
}

type wordKind int

const (
	wordNeutral wordKind = iota
	wordChinese
	wordForeign
)

func kindOf(token string) wordKind {
	n := countLetters(token)
	switch {
	case n.kana > 0 || n.hangul > 0:
		return wordForeign
	case n.chinese():
		return wordChinese
	case n.other > 0:
		return wordForeign
	}
	return wordNeutral
}

func isChineseRun(tokens []string) bool {
	chinese := false
	for _, token := range tokens {
		switch kindOf(token) {
		case wordForeign:
			return false
		case wordChinese:
			chinese = true
		}
	}
	return chinese
}

func canBeOriginal(text string) bool {
	n := countLetters(text)
	return n.kana > 0 || n.hangul > 0 || (n.han == 0 && n.other > 0)
}

func hasForeignText(text string) bool {
	n := countLetters(text)
	return n.kana > 0 || n.hangul > 0 || (n.other > 0 && n.other >= n.han)
}

func guessLang(text string) string {
	n := countLetters(text)
	switch {
	case n.kana > 0:
		return "ja"
	case n.hangul > 0:
		return "ko"
	case n.chinese():
		return "zh"
	}
	return ""
}

type letterCounts struct{ han, kana, hangul, other int }

// Chinese with a few Latin letters ("T恤", "卡拉OK") is still Chinese.
func (n letterCounts) chinese() bool { return n.han > 0 && n.other < n.han }

func countLetters(text string) (n letterCounts) {
	for _, r := range text {
		switch {
		case r == 'ー' || unicode.In(r, unicode.Hiragana, unicode.Katakana):
			n.kana++
		case unicode.Is(unicode.Hangul, r):
			n.hangul++
		case unicode.Is(unicode.Han, r):
			n.han++
		case unicode.IsLetter(r):
			n.other++
		}
	}
	return n
}

// The tag editor splits drafts by the same rules in JavaScript, where a blank is \s and charAt sees
// half of a character beyond U+FFFF.
func isBlank(r rune) bool { return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r)) }

func startsWithOtherLetter(token string) bool {
	r, _ := utf8.DecodeRuneInString(token)
	return r <= '\uFFFF' && countLetters(string(r)).other > 0
}
