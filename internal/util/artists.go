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
// open or unopened at the end of a part ("A (feat. B)" → "A", "B") is dropped. A name of keep
// (the settings' artistSplitExceptions) that fills a whole part, from where the part starts
// to the end of the value, a separator or a closing bracket, is never split ("Simon &
// Garfunkel feat. C" → "Simon & Garfunkel", "C"); it matches case-insensitively and the
// longest name wins. With no separators the values are only trimmed and de-duplicated.
// Never returns nil.
func SplitArtists(values []string, seps, keep []string) []string {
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
		parts := splitOnSeparators(v, seps, keep)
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

// splitOnSeparators splits s at every match of one of seps outside the names of keep (see
// SplitArtists).
func splitOnSeparators(s string, seps, keep []string) []string {
	if len(seps) == 0 {
		return []string{s}
	}
	var parts []string
	start := 0
	for i := 0; i < len(s); {
		if n := matchKept(s, start, i, seps, keep); n > 0 {
			i += n
			continue
		}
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

// matchKept returns the byte length of the longest name of keep matching s at i, else 0. It
// matches only where the part that begins at start begins (spaces and opening brackets
// before i) and when the name ends the value or is followed, after spaces, by a separator or
// a closing bracket.
func matchKept(s string, start, i int, seps, keep []string) int {
	if len(keep) == 0 || strings.TrimLeftFunc(s[start:i], isPartLead) != "" {
		return 0
	}
	best := 0
	for _, k := range keep {
		end := i + len(k)
		if k == "" || len(k) <= best || end > len(s) || !strings.EqualFold(s[i:end], k) {
			continue
		}
		j := end
		for j < len(s) {
			r, size := utf8.DecodeRuneInString(s[j:])
			if !unicode.IsSpace(r) {
				break
			}
			j += size
		}
		r, _ := utf8.DecodeRuneInString(s[j:])
		if _, closing := bracketPairs[r]; j == len(s) || closing || matchSeparator(s, j, seps) > 0 {
			best = len(k)
		}
	}
	return best
}

// isPartLead reports whether r may come before the first name of a part.
func isPartLead(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(openBrackets, r) }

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
