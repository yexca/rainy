package util

import (
	"math/bits"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
)

// Readings returns how the Chinese characters and kana of parts are read in Latin letters, for
// MatchReadings: "音乐" → "yin le|yue", "すし" → "su shi|si". Every character is a syllable with
// all its readings, since only the listener knows which one a name uses: writing out every
// combination of a long title would not end. Syllables are separated by a space, the readings
// of one by "|" (one may be empty: the long vowel of "とう" is often left out), and runs that a
// search word cannot span by "/". A run goes on over spaces and punctuation, and ends at other
// letters, digits and the end of a part. A repeated run is kept once.
//
// Chinese characters have their pinyin only, in Japanese names too: reading those needs a
// dictionary. Their kana or Latin reading is often in the sort tags.
func Readings(parts ...string) string {
	var runs []string
	var run []string
	end := func() {
		if s := strings.Join(run, " "); s != "" && !slices.Contains(runs, s) {
			runs = append(runs, s)
		}
		run = run[:0]
	}
	for _, part := range parts {
		rs := kanaRunes(part)
		vowel := byte(0) // the vowel the kana before ends in
		for i := 0; i < len(rs); {
			r := rs[i]
			if kanaRomaji[r] != "" || r == 'っ' || r == 'ー' {
				alts, n := kanaSyllable(rs[i:], vowel)
				if len(alts) > 0 {
					run = append(run, strings.Join(alts, "|"))
					if last := alts[0]; last != "" && r != 'っ' {
						vowel = last[len(last)-1]
					}
				}
				i += n
				continue
			}
			i++
			vowel = 0
			if py := hanPinyin(r); py != "" {
				run = append(run, py)
			} else if unicode.IsLetter(r) || unicode.IsNumber(r) {
				end()
			}
		}
		end()
	}
	return strings.Join(runs, "/")
}

// maxReadingToken is the longest search word MatchReadings takes: its offsets fit 64 bits.
const maxReadingToken = 64

// IsReadingToken reports whether a search token can match readings: only Latin letters.
func IsReadingToken(token string) bool {
	if token == "" || len(token) > maxReadingToken {
		return false
	}
	for i := range len(token) {
		if token[i] < 'a' || token[i] > 'z' {
			return false
		}
	}
	return true
}

// MatchReadings reports whether token, a search token, reads consecutive syllables of readings
// (a result of Readings) from the start of one. The last one may be incomplete, so that names
// are found while they are typed: "chongq" matches "重庆", "hongqing" does not.
func MatchReadings(readings, token string) bool {
	if !IsReadingToken(token) {
		return false
	}
	// Bit i of here: the syllables before the current one read token[:i]. A match can start at
	// every syllable, so bit 0 is always set.
	here, next := uint64(1), uint64(1)
	for i := 0; i <= len(readings); i++ {
		end := i
		for end < len(readings) && readings[end] >= 'a' && readings[end] <= 'z' {
			end++
		}
		reading := readings[i:end]
		for set := here; set != 0; set &= set - 1 {
			at := bits.TrailingZeros64(set)
			if rest := token[at:]; len(reading) >= len(rest) {
				if strings.HasPrefix(reading, rest) {
					return true
				}
			} else if strings.HasPrefix(rest, reading) {
				next |= 1 << (at + len(reading))
			}
		}
		if end < len(readings) {
			switch readings[end] {
			case ' ':
				here, next = next, 1
			case '/':
				here, next = 1, 1
			}
		}
		i = end
	}
	return false
}

// ---- Chinese characters

var hanCache sync.Map // rune → string, "" for a character without pinyin

// hanPinyin returns the readings of a Chinese character without tones, joined by "|".
func hanPinyin(r rune) string {
	if !unicode.Is(unicode.Han, r) {
		return ""
	}
	if v, ok := hanCache.Load(r); ok {
		return v.(string)
	}
	var alts []string
	for v := range strings.SplitSeq(pinyin.PinyinDict[int(r)], ",") {
		var b strings.Builder
		umlaut := false
		for _, c := range norm.NFD.String(v) {
			if c >= 'a' && c <= 'z' {
				b.WriteRune(c)
			}
			umlaut = umlaut || c == '\u0308'
		}
		s := b.String()
		if s == "" {
			continue
		}
		if umlaut { // "nü" is typed "nv" or "nu"
			alts = addReading(alts, strings.Replace(s, "u", "v", 1))
		}
		alts = addReading(alts, s)
	}
	s := strings.Join(alts, "|")
	hanCache.Store(r, s)
	return s
}

func addReading(alts []string, s string) []string {
	if slices.Contains(alts, s) {
		return alts
	}
	return append(alts, s)
}

// ---- kana

// kanaRomaji holds the readings of a hiragana, Hepburn first, then the other spellings people
// type. "は", "へ" and "を" are also read as the particles they often are.
var kanaRomaji = func() map[rune]string {
	const table = `あa いi うu えe おo ぁa ぃi ぅu ぇe ぉo ゔvu
		かka きki くku けke こko がga ぎgi ぐgu げge ごgo ゕka ゖke|ka|ga
		さsa しshi|si すsu せse そso ざza じji|zi ずzu ぜze ぞzo
		たta ちchi|ti つtsu|tu てte とto だda ぢji|di|zi づzu|du でde どdo
		なna にni ぬnu ねne のno まma みmi むmu めme もmo
		はha|wa ひhi ふfu|hu へhe|e ほho ばba びbi ぶbu べbe ぼbo ぱpa ぴpi ぷpu ぺpe ぽpo
		やya ゆyu よyo ゃya ゅyu ょyo らra りri るru れre ろro わwa ゎwa ゐi|wi ゑe|we をo|wo んn`
	m := map[rune]string{}
	for entry := range strings.FieldsSeq(table) {
		rs := []rune(entry)
		m[rs[0]] = string(rs[1:])
	}
	return m
}()

// kanaRunes returns s with half-width kana widened, katakana as hiragana and the marks that
// repeat a character replaced by it ("佐々木" → "佐佐木", "すゞ" → "すず").
func kanaRunes(s string) []rune {
	rs := []rune(norm.NFKC.String(s))
	for i, r := range rs {
		switch {
		case r >= 'ァ' && r <= 'ヶ':
			rs[i] = r - 'ァ' + 'ぁ'
		case i == 0:
		case r == '々' && unicode.Is(unicode.Han, rs[i-1]), (r == 'ゝ' || r == 'ヽ') && kanaRomaji[rs[i-1]] != "":
			rs[i] = rs[i-1]
		case (r == 'ゞ' || r == 'ヾ') && kanaRomaji[rs[i-1]] != "":
			rs[i] = []rune(norm.NFC.String(string(rs[i-1]) + "\u3099"))[0]
		}
	}
	return rs
}

// kanaSyllable returns the readings of the kana syllable at the start of rs and its length in
// runes. vowel is the one the syllable before ends in, 0 without one. It returns no readings
// for a mark that is silent where it stands.
func kanaSyllable(rs []rune, vowel byte) (alts []string, n int) {
	next := rune(0)
	if len(rs) > 1 {
		next = rs[1]
	}
	switch r := rs[0]; r {
	case 'ー':
		if vowel == 0 {
			return nil, 1
		}
		alts = []string{"", string(vowel)}
		if vowel == 'o' {
			alts = append(alts, "u")
		}
		return alts, 1
	case 'っ': // doubles the consonant after it: "いっしょ" → "issho", "マッチ" → "matchi"
		if kanaRomaji[next] == "" {
			return nil, 1
		}
		after, _ := kanaSyllable(rs[1:], 0)
		for _, s := range after {
			if strings.HasPrefix(s, "ch") {
				alts = addReading(alts, "t")
			}
			if !strings.ContainsRune("aiueo", rune(s[0])) {
				alts = addReading(alts, s[:1])
			}
		}
		return alts, 1
	case 'ん':
		alts = []string{"n"}
		if s := kanaRomaji[next]; s != "" && strings.ContainsRune("bpm", rune(s[0])) {
			alts = append(alts, "m") // "しんぶん" → "shimbun"
		}
		return alts, 1
	case 'あ', 'い', 'う', 'え', 'お':
		s := kanaRomaji[r]
		if !isSmallKana(next) && (s[0] == vowel || s == "u" && vowel == 'o') {
			return []string{s, ""}, 1 // a long vowel: "とうきょう" → "toukyou", "tokyo"
		}
	}
	bases := strings.Split(kanaRomaji[rs[0]], "|")
	if !isSmallKana(next) {
		return bases, 1
	}
	for _, base := range bases {
		for _, s := range contract(base, kanaRomaji[next]) {
			alts = addReading(alts, s)
		}
	}
	return alts, 2
}

func isSmallKana(r rune) bool { return r != 0 && strings.ContainsRune("ゃゅょぁぃぅぇぉ", r) }

// contract returns the readings of a kana read base and the small kana after it: "ki" and "ya"
// → "kya", "shi" and "ya" → "sha", "fu" and "a" → "fa". A small vowel can also just follow, as
// in "ねぇ" → "nee".
func contract(base, small string) []string {
	stem := base[:len(base)-1]
	if small[0] == 'y' {
		switch base {
		case "shi", "chi":
			return []string{stem + small[1:]}
		case "ji":
			return []string{stem + small[1:], stem + small}
		}
		return []string{stem + small}
	}
	switch base {
	case "u", "ku", "gu": // "ウィ" → "wi", "クァ" → "kwa"
		return []string{stem + "w" + small, base + small}
	case "i": // "イェ" → "ye"
		return []string{"y" + small, base + small}
	}
	return []string{stem + small, base + small}
}
