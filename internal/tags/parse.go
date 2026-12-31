package tags

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const MultiValueJoiner = " / "

func parse(raw map[string][]string) *Metadata {
	get := func(keys ...string) string {
		for _, k := range keys {
			for _, v := range raw[k] {
				if v = clean(v); v != "" {
					return v
				}
			}
		}
		return ""
	}
	values := func(key string) []string {
		parts := []string{}
		seen := map[string]bool{}
		for _, v := range raw[key] {
			if v = clean(v); v != "" && !seen[strings.ToLower(v)] {
				seen[strings.ToLower(v)] = true
				parts = append(parts, v)
			}
		}
		return parts
	}
	joined := func(key string) string { return strings.Join(values(key), MultiValueJoiner) }

	m := &Metadata{
		Title:            get("TITLE"),
		Album:            get("ALBUM"),
		Artists:          values("ARTIST"),
		AlbumArtists:     values("ALBUMARTIST"),
		DiscSubtitle:     get("DISCSUBTITLE", "SETSUBTITLE"),
		Composer:         joined("COMPOSER"),
		Comment:          get("COMMENT", "DESCRIPTION"),
		MbzTrackID:       get("MUSICBRAINZ_TRACKID"),
		MbzAlbumID:       get("MUSICBRAINZ_ALBUMID"),
		MbzArtistID:      get("MUSICBRAINZ_ARTISTID"),
		MbzAlbumArtistID: get("MUSICBRAINZ_ALBUMARTISTID"),
		SortTitle:        get("TITLESORT"),
		SortAlbum:        get("ALBUMSORT"),
		SortArtist:       get("ARTISTSORT"),
		SortAlbumArtist:  get("ALBUMARTISTSORT"),
		Genres:           []string{},
		Raw:              raw,
	}
	if m.Raw == nil {
		m.Raw = map[string][]string{}
	}
	m.joinArtists()

	m.TrackNumber, m.TrackTotal = parsePair(get("TRACKNUMBER"))
	if m.TrackTotal == 0 {
		m.TrackTotal = parseLeadingInt(get("TRACKTOTAL", "TOTALTRACKS"))
	}
	m.DiscNumber, m.DiscTotal = parsePair(get("DISCNUMBER"))
	if m.DiscTotal == 0 {
		m.DiscTotal = parseLeadingInt(get("DISCTOTAL", "TOTALDISCS"))
	}

	m.Date = get("DATE", "YEAR")
	m.Year = parseYear(m.Date)
	if m.Year == 0 {
		m.Year = parseYear(get("YEAR", "RELEASEDATE"))
	}
	m.OriginalYear = parseYear(get("ORIGINALDATE", "ORIGINALYEAR"))

	for _, g := range raw["GENRE"] {
		if g = clean(g); g != "" {
			m.Genres = append(m.Genres, g)
		}
	}

	m.Lyrics = rawText(raw, "LYRICS", "UNSYNCEDLYRICS")
	if m.Lyrics == "" {
		var keys []string
		for k := range raw {
			if strings.HasPrefix(k, "LYRICS:") {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		m.Lyrics = rawText(raw, keys...)
	}

	if bpm, err := strconv.ParseFloat(strings.TrimSpace(get("BPM")), 64); err == nil && bpm > 0 && bpm < 10000 {
		m.BPM = int(math.Round(bpm))
	}
	m.Compilation = parseBool(get("COMPILATION", "TCMP", "ITUNESCOMPILATION", "CPIL"))

	m.RGTrackGain = parseGain(get("REPLAYGAIN_TRACK_GAIN"))
	m.RGTrackPeak = parseFloat(get("REPLAYGAIN_TRACK_PEAK"))
	m.RGAlbumGain = parseGain(get("REPLAYGAIN_ALBUM_GAIN"))
	m.RGAlbumPeak = parseFloat(get("REPLAYGAIN_ALBUM_PEAK"))
	if m.RGTrackGain == nil {
		m.RGTrackGain = parseR128(get("R128_TRACK_GAIN"))
	}
	if m.RGAlbumGain == nil {
		m.RGAlbumGain = parseR128(get("R128_ALBUM_GAIN"))
	}
	return m
}

func (m *Metadata) joinArtists() {
	m.Artist = strings.Join(m.Artists, MultiValueJoiner)
	m.AlbumArtist = strings.Join(m.AlbumArtists, MultiValueJoiner)
}

func clean(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\x00", ""))
}

func rawText(raw map[string][]string, keys ...string) string {
	for _, k := range keys {
		for _, v := range raw[k] {
			v = strings.ReplaceAll(v, "\x00", "")
			v = strings.ReplaceAll(v, "\r\n", "\n")
			v = strings.ReplaceAll(v, "\r", "\n")
			if strings.TrimSpace(v) != "" {
				return strings.Trim(v, "\n ")
			}
		}
	}
	return ""
}

func parseLeadingInt(s string) int {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 || end > 6 {
		return 0
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

func parsePair(s string) (int, int) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0
	}
	num, rest := s, ""
	if i := strings.IndexByte(s, '/'); i >= 0 {
		num, rest = s[:i], s[i+1:]
	} else if i := strings.Index(strings.ToLower(s), " of "); i >= 0 {
		num, rest = s[:i], s[i+4:]
	}
	return parseLeadingInt(num), parseLeadingInt(rest)
}

var yearRe = regexp.MustCompile(`\d{4}`)

func parseYear(s string) int {
	for _, m := range yearRe.FindAllString(s, -1) {
		if y, _ := strconv.Atoi(m); y >= 1000 && y <= 2999 {
			return y
		}
	}
	return 0
}

func parseBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "y", "on":
		return true
	}
	return false
}

func parseFloat(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

func parseGain(s string) *float64 {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && strings.EqualFold(s[len(s)-2:], "db") {
		s = strings.TrimSpace(s[:len(s)-2])
	}
	s = strings.TrimPrefix(s, "+")
	f := parseFloat(s)
	if f == nil || math.Abs(*f) > 100 {
		return nil
	}
	return f
}

// R128 gains are Q7.8 fixed point relative to -23 LUFS, ReplayGain 2.0 to -18 LUFS.
func parseR128(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < -32768 || n > 32767 {
		return nil
	}
	g := math.Round((float64(n)/256+5)*100) / 100
	return &g
}

func (m *Metadata) fixEncoding() {
	for _, p := range []*string{
		&m.Title, &m.Album, &m.DiscSubtitle, &m.Composer, &m.Comment,
		&m.Lyrics, &m.SortTitle, &m.SortAlbum, &m.SortArtist, &m.SortAlbumArtist,
	} {
		if fixed, _, ok := FixMojibake(*p); ok {
			*p = fixed
		}
	}
	for _, f := range []struct {
		values []string
		joined *string
	}{{m.Artists, &m.Artist}, {m.AlbumArtists, &m.AlbumArtist}} {
		if len(f.values) == 0 {
			if fixed, _, ok := FixMojibake(*f.joined); ok {
				*f.joined = fixed
			}
			continue
		}
		for i, v := range f.values {
			if fixed, _, ok := FixMojibake(v); ok {
				f.values[i] = fixed
			}
		}
		*f.joined = strings.Join(f.values, MultiValueJoiner)
	}
	for i, g := range m.Genres {
		if fixed, _, ok := FixMojibake(g); ok {
			m.Genres[i] = fixed
		}
	}
}
