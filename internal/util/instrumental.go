package util

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Every title that matches the expressions below contains one of these, so most titles stop here.
var instrumentalWords = []string{
	"inst", "vocal", "karaoke", "backing", "minus", "mr",
	"伴奏", "人声", "人聲", "卡拉", "カラオケ", "ボーカル", "インスト", "반주",
}

// \s covers only ASCII.
const (
	titleSpaces = `\s\v\p{Z}\x{FEFF}`
	titleSpace  = `[` + titleSpaces + `]`
	titleHyphen = `[` + titleSpaces + `-]`
	titleMiddot = `[` + titleSpaces + `・]`
	titleDash   = `[-~〜–—]`

	versionWord = `(?:ver(?:sion|\.)?|mix|remix|edit|tv|size|short|full|remaster(?:ed)?|\d+)`
	// What may follow a Latin marker: version words, each ending before a letter, then the end or a list separator.
	afterLatin = `(?:` + titleSpace + `+` + versionWord + `(?:` + titleSpace + `+` + versionWord + `|\d+)*)?` +
		titleSpace + `*(?:$|[,;/&+:・-])`

	jaVersion = titleSpace + `*(?:版|ver(?:sion|\.)?|バージョン)`
)

var (
	instrumentalMarkerRe = regexp.MustCompile(strings.Join([]string{
		`\b(?:instrumentals?|inst\.?|off` + titleHyphen + `?vocals?|vocals?` + titleHyphen + `?off|karaoke|backing` + titleHyphen +
			`?tracks?|minus` + titleHyphen + `?one|(?:no|without)` + titleHyphen + `vocals?)` + afterLatin,
		`(?:^|[^无無])伴奏`,
		`[无無]人[声聲]`,
		`卡拉` + titleSpace + `?ok`,
		`カラオケ|オフ` + titleMiddot + `?ボーカル|インスト`,
		`반주`,
	}, `|`))
	instrumentalMRRe = regexp.MustCompile(`^mr(?:` + titleSpace + `*ver(?:sion|\.)?)?$`)

	titleCreditRe = regexp.MustCompile(`^(?:feat|ft|featuring|with|prod|produced by|cv|vo)(?:\P{L}|$)`)

	// The groups leave out the character that must not be 无.
	instrumentalTailRe = regexp.MustCompile(`(?:` + strings.Join([]string{
		`(?:^|[^无無])((?:纯|純)?伴奏(?:版|ver\.?)?)`,
		`([无無]人[声聲]版?)`,
		`(オフ` + titleMiddot + `?ボーカル(?:` + jaVersion + `)?)`,
		`((?:カラオケ|インスト(?:ゥルメンタル)?)` + jaVersion + `)`,
		`(` + titleSpace + `(?:off` + titleHyphen + `?vocals?|(?:instrumental|inst\.?|karaoke)` + titleSpace + `*ver(?:sion|\.)?))`,
	}, `|`) + `)` + titleSpace + `*$`)

	titleWrappedRe   = regexp.MustCompile(`(?:^|` + titleSpace + `)` + titleDash + `([^-~〜–—]+)` + titleDash + `(?:` + titleSpace + `|$)`)
	titleSeparatedRe = regexp.MustCompile(titleSpace + `[-~〜–—/]` + titleSpace + `([^\n\r\x{2028}\x{2029}]+)$`)
)

// IsInstrumentalTitle: the rule is in docs/architecture/contract.md §5.3.
func IsInstrumentalTitle(title string) bool {
	// ToLower would turn İ into a plain i.
	s := trimTitle(strings.ToLower(strings.ReplaceAll(norm.NFKC.String(title), "İ", "i\u0307")))
	if !slices.ContainsFunc(instrumentalWords, func(w string) bool { return strings.Contains(s, w) }) {
		return false
	}
	rest, notes := splitTitleNotes(s)
	if !hasLetterOrDigit(rest) {
		return false
	}
	for _, note := range notes {
		if !titleCreditRe.MatchString(note) && (instrumentalMarkerRe.MatchString(note) || instrumentalMRRe.MatchString(note)) {
			return true
		}
	}
	m := instrumentalTailRe.FindStringSubmatchIndex(rest)
	for i := 2; i < len(m); i += 2 {
		if m[i] >= 0 {
			return hasLetterOrDigit(rest[:m[i]])
		}
	}
	return false
}

// splitTitleNotes takes what stands in brackets, between dashes and after a spaced dash or slash out of the title.
func splitTitleNotes(s string) (rest string, notes []string) {
	rest, notes = takeBrackets(s)
	rest, notes = takeWrapped(rest, notes)
	if m := titleSeparatedRe.FindStringSubmatchIndex(rest); m != nil {
		notes = append(notes, trimTitle(rest[m[2]:m[3]]))
		rest = rest[:m[0]]
	}
	return trimTitle(rest), notes
}

// Any opening bracket pairs with any closing one. A taken note leaves a space, also inside the note around it.
func takeBrackets(s string) (rest string, notes []string) {
	out := make([]byte, 0, len(s))
	var open []int
	for _, r := range s {
		switch r {
		case '(', '[', '{', '【', '〔', '〈':
			open = append(open, len(out))
		case ')', ']', '}', '】', '〕', '〉':
			if len(open) == 0 {
				break
			}
			at := open[len(open)-1]
			open = open[:len(open)-1]
			_, size := utf8.DecodeRune(out[at:])
			notes = append(notes, trimTitle(string(out[at+size:])))
			out = append(out[:at], ' ')
			continue
		}
		out = utf8.AppendRune(out, r)
	}
	return string(out), notes
}

func takeWrapped(s string, notes []string) (string, []string) {
	var b strings.Builder
	for {
		m := titleWrappedRe.FindStringSubmatchIndex(s)
		if m == nil {
			b.WriteString(s)
			return b.String(), notes
		}
		notes = append(notes, trimTitle(s[m[2]:m[3]]))
		b.WriteString(s[:m[0]])
		b.WriteByte(' ')
		// The space after a note may also stand before the next one.
		end := m[1]
		if r, size := utf8.DecodeLastRuneInString(s[:end]); isTitleSpace(r) {
			end -= size
		}
		s = s[end:]
	}
}

func isTitleSpace(r rune) bool {
	return r >= '\t' && r <= '\r' || r == '\uFEFF' || unicode.Is(unicode.Z, r)
}

func trimTitle(s string) string { return strings.TrimFunc(s, isTitleSpace) }

func hasLetterOrDigit(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.N, r) })
}
