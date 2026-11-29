package util

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// SplitArtists splits each artist value on the separators seps (the settings'
// artistSeparators), trims the parts, drops empty ones and removes case-insensitive
// duplicates (first spelling wins, order preserved). Separators match case-insensitively; one
// that contains a letter or digit, such as "feat.", only matches as a word: after the start,
// a space or an opening bracket, and before the end or a space. A bracket that a split leaves
// open or unopened at the end of a part ("A (feat. B)" → "A", "B") is dropped. With no
// separators the values are only trimmed and de-duplicated. Never returns nil.
func SplitArtists(values []string, seps []string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[strings.ToLower(p)] {
			return
		}
		seen[strings.ToLower(p)] = true
		out = append(out, p)
	}
	for _, v := range values {
		parts := splitOnSeparators(v, seps)
		if len(parts) == 1 {
			add(parts[0])
			continue
		}
		for _, p := range parts {
			add(trimSplitBrackets(p))
		}
	}
	return out
}

// splitOnSeparators splits s at every match of one of seps (see SplitArtists).
func splitOnSeparators(s string, seps []string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); {
		if n := matchSeparator(s, i, seps); n > 0 {
			parts = append(parts, s[start:i])
			i += n
			start = i
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return append(parts, s[start:])
}

// matchSeparator returns the byte length of the longest separator matching s at i, else 0.
func matchSeparator(s string, i int, seps []string) int {
	best := 0
	for _, sep := range seps {
		end := i + len(sep)
		if sep == "" || len(sep) <= best || end > len(s) || !strings.EqualFold(s[i:end], sep) {
			continue
		}
		if isWord(sep) {
			before, _ := utf8.DecodeLastRuneInString(s[:i])
			after, _ := utf8.DecodeRuneInString(s[end:])
			if (i > 0 && !unicode.IsSpace(before) && !strings.ContainsRune(openBrackets, before)) ||
				(end < len(s) && !unicode.IsSpace(after)) {
				continue
			}
		}
		best = len(sep)
	}
	return best
}

func isWord(sep string) bool {
	return strings.IndexFunc(sep, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

const openBrackets = "([{（［｛【「『"

// bracketPairs maps each closing bracket to its opening one.
var bracketPairs = map[rune]rune{')': '(', ']': '[', '}': '{', '）': '（', '］': '［', '｝': '｛', '】': '【', '」': '「', '』': '『'}

// trimSplitBrackets trims a part of a split value and drops the opening brackets it ends
// with and the closing brackets it ends with whose opening bracket is not in the part.
func trimSplitBrackets(p string) string {
	p = strings.TrimSpace(p)
	for {
		r, size := utf8.DecodeLastRuneInString(p)
		open, closing := bracketPairs[r]
		switch {
		case size > 0 && strings.ContainsRune(openBrackets, r),
			closing && !strings.ContainsRune(p[:len(p)-size], open):
			p = strings.TrimSpace(p[:len(p)-size])
		default:
			return p
		}
	}
}
