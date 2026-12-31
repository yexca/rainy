package util

import (
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
)

func NormalizeSearch(parts ...string) string {
	s := norm.NFKD.String(strings.Join(parts, " "))
	var b strings.Builder
	b.Grow(len(s))
	space := true
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
			continue
		case isApostrophe(r):
			continue
		case unicode.IsSpace(r) || unicode.IsControl(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			if !space {
				b.WriteByte(' ')
				space = true
			}
		default:
			b.WriteRune(unicode.ToLower(r))
			space = false
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func isApostrophe(r rune) bool {
	switch r {
	case '\'', '’', '‘', '`', '´', 'ʼ':
		return true
	}
	return false
}

func SearchTokens(q string) []string {
	fields := strings.Fields(NormalizeSearch(q))
	if len(fields) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(fields))
	out := fields[:0]
	for _, f := range fields {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

func EscapeLike(s string) string {
	if !strings.ContainsAny(s, `%_\`) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if r == '%' || r == '_' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func StripArticle(name string, ignoredArticles []string) string {
	name = strings.TrimSpace(name)
	for _, a := range ignoredArticles {
		if a == "" || len(name) <= len(a)+1 {
			continue
		}
		if strings.EqualFold(name[:len(a)], a) && name[len(a)] == ' ' {
			if rest := strings.TrimSpace(name[len(a)+1:]); rest != "" {
				return rest
			}
		}
	}
	return name
}

func SortName(name string, ignoredArticles []string) string {
	return NormalizeSearch(StripArticle(name, ignoredArticles))
}

var pinyinArgs = func() pinyin.Args {
	a := pinyin.NewArgs()
	a.Style = pinyin.FirstLetter
	return a
}()

func IndexKey(name string, ignoredArticles []string) string {
	s := norm.NFKD.String(StripArticle(name, ignoredArticles))
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r), unicode.IsSpace(r), unicode.IsPunct(r), unicode.IsSymbol(r), unicode.IsControl(r):
			continue
		case r >= 'a' && r <= 'z':
			return string(r - 'a' + 'A')
		case r >= 'A' && r <= 'Z':
			return string(r)
		case unicode.Is(unicode.Han, r):
			if py := pinyin.SinglePinyin(r, pinyinArgs); len(py) > 0 && py[0] != "" {
				if c := py[0][0]; c >= 'a' && c <= 'z' {
					return string(rune(c - 'a' + 'A'))
				}
			}
			return "#"
		default:
			return "#"
		}
	}
	return "#"
}

func SplitMulti(values []string, seps string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		k := strings.ToLower(p)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, p)
	}
	for _, v := range values {
		if seps == "" {
			add(v)
			continue
		}
		for _, p := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(seps, r) }) {
			add(p)
		}
	}
	return out
}

func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
