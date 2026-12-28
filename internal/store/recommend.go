package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"rainy/internal/db"
	"rainy/internal/model"
	"rainy/internal/util"
)

// Recommendation queries (docs/architecture/contract.md §5.18). They return candidate tracks
// with the user's own signals; package recommend scores and picks them. Only tracks in the
// context's library scope are considered.

// SimilarArtistIDs returns the album artists whose songs are most like the given artists' by
// genre, best first, never one of the given artists. Every shared genre counts by how rare it
// is, ln(all album artists / those with a song of it) + 0.1, and by how much of either side's
// songs have it, √(share of the given artist's songs × share of the other's), summed over the
// given artists. So one rare genre outweighs one that everybody has, which still gives a
// result when there is nothing else, and having many songs is no advantage. Artists as similar
// as each other (a library tagged "Pop" throughout) come in an order that depends on the
// given artists only. Missing tracks are ignored, and everything is counted in the library
// scope.
func (s *Store) SimilarArtistIDs(ctx context.Context, artistIDs []string, limit int) ([]string, error) {
	artistIDs = slices.DeleteFunc(dedupe(artistIDs), func(id string) bool { return id == "" })
	if limit <= 0 || len(artistIDs) == 0 {
		return nil, nil
	}
	if len(artistIDs) > maxVars/2 {
		artistIDs = artistIDs[:maxVars/2]
	}
	ph := placeholders(len(artistIDs))
	hidden := "missing = 1"
	if c := trackSetCond(ctx, ""); c != "" {
		hidden += " OR NOT (" + c + ")"
	}
	// The CROSS JOINs fix the join order: from the shared genres to their tracks and on to
	// those tracks' album artists. Left to itself the planner may scan every track_artists
	// row instead. The tracks to leave out are listed once and looked up by id, which spares
	// reading the row of every track with a common genre.
	args := append(anys(artistIDs), anys(artistIDs)...)
	var ids []string
	err := s.db.R.SelectContext(ctx, &ids, `
		WITH hidden AS MATERIALIZED (
			SELECT id FROM tracks WHERE `+hidden+`
		), own AS MATERIALIZED (
			SELECT DISTINCT artist_id, track_id FROM track_artists
			WHERE artist_id IN (`+ph+`) AND track_id NOT IN (SELECT id FROM hidden)
		), g AS MATERIALIZED (
			SELECT c.genre_id, SUM(sqrt(1.0 * c.songs / n.songs)) AS share
			FROM (SELECT own.artist_id, tg.genre_id, COUNT(*) AS songs
				FROM own CROSS JOIN track_genres tg ON tg.track_id = own.track_id GROUP BY own.artist_id, tg.genre_id) c
			JOIN (SELECT artist_id, COUNT(*) AS songs FROM own GROUP BY artist_id) n ON n.artist_id = c.artist_id
			GROUP BY c.genre_id
		), p AS MATERIALIZED (
			SELECT tg.genre_id, ta.artist_id, COUNT(*) AS songs FROM g
			CROSS JOIN track_genres tg ON tg.genre_id = g.genre_id
			CROSS JOIN track_artists ta ON ta.track_id = tg.track_id AND ta.role = 'album_artist'
			WHERE tg.track_id NOT IN (SELECT id FROM hidden)
			GROUP BY tg.genre_id, ta.artist_id
		), d AS MATERIALIZED (
			SELECT genre_id, COUNT(*) AS artists FROM p GROUP BY genre_id
		), n AS MATERIALIZED (
			SELECT artist_id, COUNT(*) AS songs FROM track_artists
			WHERE role = 'album_artist' AND track_id NOT IN (SELECT id FROM hidden) GROUP BY artist_id
		)
		SELECT p.artist_id FROM p
		JOIN g ON g.genre_id = p.genre_id
		JOIN d ON d.genre_id = p.genre_id
		JOIN n ON n.artist_id = p.artist_id
		WHERE p.artist_id NOT IN (`+ph+`)
		GROUP BY p.artist_id
		ORDER BY SUM(g.share * sqrt(1.0 * p.songs / n.songs)
				* (ln((SELECT COUNT(*) FROM n) * 1.0 / d.artists) + 0.1)) DESC,
			`+db.ShuffleFunc+`(p.artist_id, ?), p.artist_id
		LIMIT ?`, append(args, tieSeed(artistIDs), limit)...)
	if err != nil {
		return nil, fmt.Errorf("similar artists: %w", err)
	}
	return ids, nil
}

// placeholderArtistIDs are the album artists that name nobody (scanner.UnknownArtist and
// scanner.VariousArtist): their songs are candidates like any others, but they are not similar
// artists to show.
var placeholderArtistIDs = []string{util.ArtistID("[Unknown Artist]"), util.ArtistID("Various Artists")}

// SimilarArtists returns the artists most like one artist (SimilarArtistIDs), best first, with
// the user's annotations and without the placeholder artists.
func (s *Store) SimilarArtists(ctx context.Context, artistID, userID string, limit int) ([]model.Artist, error) {
	if limit <= 0 {
		return []model.Artist{}, nil
	}
	ids, err := s.SimilarArtistIDs(ctx, []string{artistID}, limit+len(placeholderArtistIDs))
	if err != nil {
		return nil, err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(placeholderArtistIDs, id) })
	ids = ids[:min(len(ids), limit)]
	w := &where{}
	w.in("ar.id", ids)
	artists, _, err := s.artistPage(ctx, userID, w, "", 0, 0, false)
	if err != nil {
		return nil, fmt.Errorf("similar artists: %w", err)
	}
	rank := make(map[string]int, len(ids))
	for i, id := range ids {
		rank[id] = i
	}
	slices.SortFunc(artists, func(a, b model.Artist) int { return rank[a.ID] - rank[b.ID] })
	return artists, nil
}

// tieSeed is a seed for db.ShuffleFunc that depends on which ids are given, not their order.
func tieSeed(ids []string) int64 {
	h := fnv.New64a()
	for _, id := range slices.Sorted(slices.Values(ids)) {
		_, _ = h.Write([]byte(id + "\n"))
	}
	return int64(h.Sum64())
}

// TrackGenreIDs returns the distinct genre ids of the given tracks.
func (s *Store) TrackGenreIDs(ctx context.Context, trackIDs []string) ([]string, error) {
	trackIDs = dedupe(trackIDs)
	if len(trackIDs) == 0 {
		return nil, nil
	}
	if len(trackIDs) > maxVars {
		trackIDs = trackIDs[:maxVars]
	}
	var ids []string
	err := s.db.R.SelectContext(ctx, &ids, `SELECT DISTINCT genre_id FROM track_genres
		WHERE track_id IN (`+placeholders(len(trackIDs))+`) ORDER BY genre_id`, anys(trackIDs)...)
	if err != nil {
		return nil, fmt.Errorf("track genres: %w", err)
	}
	return ids, nil
}

// ListeningExposure is how much a user has heard of each artist and genre: the user's play
// counts of the tracks in scope that are not program episodes (Track.Program), summed per
// track artist (a track counts once for each; album artists do not count) and per genre,
// with Plays the sum over every such track.
type ListeningExposure struct {
	Plays   int
	Artists map[string]int
	Genres  map[string]int
}

// ListeningExposure returns the user's exposure (see ListeningExposure).
func (s *Store) ListeningExposure(ctx context.Context, userID string) (*ListeningExposure, error) {
	// played is the user's music tracks in scope with their play counts: program episodes
	// are left out as in RecommendCandidates, so podcast listening never makes music "heard".
	played := `WITH p AS (SELECT t.id, an.play_count AS plays FROM annotations an CROSS JOIN ` + TracksFrom(ctx) + ` t
		ON an.user_id = ? AND an.item_type = 'track' AND t.id = an.item_id
		WHERE an.play_count > 0` + s.andNotProgram(ctx, "t.") + `) `
	out := &ListeningExposure{Artists: map[string]int{}, Genres: map[string]int{}}
	if err := s.db.R.GetContext(ctx, &out.Plays, played+`SELECT CAST(TOTAL(plays) AS INTEGER) FROM p`, userID); err != nil {
		return nil, fmt.Errorf("listening exposure: %w", err)
	}
	type row struct {
		ID    string `db:"id"`
		Plays int    `db:"plays"`
	}
	for _, q := range []struct {
		sql string
		to  map[string]int
	}{
		{`SELECT artist_id AS id, SUM(plays) AS plays FROM (
			SELECT DISTINCT p.id, ta.artist_id, p.plays FROM p JOIN track_artists ta ON ta.track_id = p.id AND ta.role = 'artist'
		) GROUP BY artist_id`, out.Artists},
		{`SELECT tg.genre_id AS id, SUM(p.plays) AS plays FROM p JOIN track_genres tg ON tg.track_id = p.id
			GROUP BY tg.genre_id`, out.Genres},
	} {
		var rows []row
		if err := s.db.R.SelectContext(ctx, &rows, played+q.sql, userID); err != nil {
			return nil, fmt.Errorf("listening exposure: %w", err)
		}
		for _, r := range rows {
			q.to[r.ID] = r.Plays
		}
	}
	return out, nil
}

// ArtistOpinion sums up what a user said and did about an artist: the star and rating given
// to the artist itself, and how many of the artist's songs the user starred, rated (Rated by
// number of stars) and played (Plays, without the plays of songs rated one or two stars). A
// song counts for its track artists, divided among them when it has several, so the sums are
// fractions; album artists do not count.
type ArtistOpinion struct {
	ArtistID string
	Starred  bool
	Rating   int // 0 = not rated, 1..5
	Stars    float64
	Rated    [6]float64
	Plays    float64
}

// ArtistOpinions returns the user's opinion of every artist they have one of, whatever became
// of the songs since.
func (s *Store) ArtistOpinions(ctx context.Context, userID string) ([]ArtistOpinion, error) {
	byID := map[string]*ArtistOpinion{}
	opinion := func(id string) *ArtistOpinion {
		o := byID[id]
		if o == nil {
			o = &ArtistOpinion{ArtistID: id}
			byID[id] = o
		}
		return o
	}
	type row struct {
		ItemID   string `db:"item_id"`
		ArtistID string `db:"artist_id"`
		Starred  bool   `db:"starred"`
		Rating   int    `db:"rating"`
		Plays    int    `db:"play_count"`
	}
	var artists, songs []row
	if err := s.db.R.SelectContext(ctx, &artists, `SELECT item_id AS artist_id, starred_at IS NOT NULL AS starred, rating
		FROM annotations WHERE user_id = ? AND item_type = 'artist' AND (starred_at IS NOT NULL OR rating > 0)`, userID); err != nil {
		return nil, fmt.Errorf("artist opinions: %w", err)
	}
	for _, r := range artists {
		o := opinion(r.ArtistID)
		o.Starred, o.Rating = r.Starred, r.Rating
	}
	if err := s.db.R.SelectContext(ctx, &songs, `SELECT an.item_id, ta.artist_id, an.starred_at IS NOT NULL AS starred, an.rating, an.play_count
		FROM annotations an CROSS JOIN track_artists ta ON ta.track_id = an.item_id AND ta.role = 'artist'
		WHERE an.user_id = ? AND an.item_type = 'track' AND (an.starred_at IS NOT NULL OR an.rating > 0 OR an.play_count > 0)
		ORDER BY an.item_id`, userID); err != nil {
		return nil, fmt.Errorf("artist opinions: %w", err)
	}
	for len(songs) > 0 {
		r := songs[0]
		var ids []string // the song's artists; aliases may give it the same one twice
		for len(songs) > 0 && songs[0].ItemID == r.ItemID {
			if !slices.Contains(ids, songs[0].ArtistID) {
				ids = append(ids, songs[0].ArtistID)
			}
			songs = songs[1:]
		}
		part := 1 / float64(len(ids))
		for _, id := range ids {
			o := opinion(id)
			if r.Starred {
				o.Stars += part
			}
			if r.Rating > 0 {
				o.Rated[r.Rating] += part
			}
			if r.Rating == 0 || r.Rating > 2 {
				o.Plays += part * float64(r.Plays)
			}
		}
	}
	out := make([]ArtistOpinion, 0, len(byID))
	for _, o := range byID {
		out = append(out, *o)
	}
	return out, nil
}

// LinkName is the id and name of an artist or genre linked to a track.
type LinkName struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

// TrackLinks is a track's artists (track artists in tag order, not album artists) and genres
// (by name).
type TrackLinks struct {
	Artists []LinkName
	Genres  []LinkName
}

// TrackLinksOf returns the artists and genres of the given tracks, by track id. A track
// without either is left out.
func (s *Store) TrackLinksOf(ctx context.Context, trackIDs []string) (map[string]*TrackLinks, error) {
	out := map[string]*TrackLinks{}
	get := func(id string) *TrackLinks {
		if out[id] == nil {
			out[id] = &TrackLinks{}
		}
		return out[id]
	}
	type row struct {
		Track string `db:"track_id"`
		LinkName
	}
	for _, part := range chunks(dedupe(trackIDs)) {
		ph := placeholders(len(part))
		var artists, genres []row
		if err := s.db.R.SelectContext(ctx, &artists, `SELECT track_id, artist_id AS id, name FROM track_artists
			WHERE role = 'artist' AND track_id IN (`+ph+`) ORDER BY track_id, position`, anys(part)...); err != nil {
			return nil, fmt.Errorf("track links: %w", err)
		}
		if err := s.db.R.SelectContext(ctx, &genres, `SELECT tg.track_id, g.id, g.name FROM track_genres tg
			JOIN genres g ON g.id = tg.genre_id WHERE tg.track_id IN (`+ph+`) ORDER BY tg.track_id, g.name`, anys(part)...); err != nil {
			return nil, fmt.Errorf("track links: %w", err)
		}
		for _, r := range artists {
			l := get(r.Track)
			l.Artists = append(l.Artists, r.LinkName)
		}
		for _, r := range genres {
			l := get(r.Track)
			l.Genres = append(l.Genres, r.LinkName)
		}
	}
	return out, nil
}

// Candidate is a track that could be recommended, with the user's signals for it.
type Candidate struct {
	ID            string  `db:"id"`
	ArtistID      string  `db:"artist_id"`
	AlbumArtistID string  `db:"album_artist_id"`
	AlbumID       string  `db:"album_id"`
	Duration      float64 `db:"duration"`
	Plays         int     `db:"plays"`     // the user's play count
	PlayedAt      int64   `db:"played_at"` // the user's last play (0 = never)
	Starred       bool    `db:"starred"`
	Rating        int     `db:"rating"` // 0 = not rated, 1..5
}

// Values of CandidateQuery.Played.
const (
	PlayedAny    = ""
	PlayedNever  = "never"  // the user never played the track
	PlayedBefore = "before" // played, last time before CandidateQuery.Before
)

// CandidateQuery selects a random sample of tracks that are not missing. ArtistIDs and
// GenreIDs narrow the sample (a track matches when one of its artists or album artists is listed, or
// when it has one of the genres); both empty means the whole library. Favorites keeps the
// tracks the user starred or played at least twice.
type CandidateQuery struct {
	ArtistIDs []string
	GenreIDs  []string
	Played    string // PlayedAny | PlayedNever | PlayedBefore
	Before    int64  // unix ms, for PlayedBefore
	Favorites bool
	Limit     int // sample size (default 50, at most 1000)
}

// RecommendCandidates returns a random sample of tracks matching q with the user's signals:
// every matching track is as likely to be in it as any other, and it comes in random order.
// Program episodes (Track.Program) are never candidates.
//
// Sampling avoids sorting the whole library. Favorites and played tracks are read from the
// user's annotations, a small artist or genre selection from its links, and anything else
// by probing random rowids (sampleByRowid). When probing finds too few tracks, every
// matching track is read and shuffled.
func (s *Store) RecommendCandidates(ctx context.Context, userID string, q CandidateQuery) ([]Candidate, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 1000)
	links := linkSet{artists: dedupe(q.ArtistIDs), genres: dedupe(q.GenreIDs)}
	if len(links.artists) > maxVars/2 {
		links.artists = links.artists[:maxVars/2]
	}
	if len(links.genres) > maxVars/2 {
		links.genres = links.genres[:maxVars/2]
	}

	// w holds the conditions on the track t and the user's annotation an that every
	// candidate meets, apart from the artist and genre links.
	w := s.candidateWhere(ctx)
	annotated := q.Favorites // only tracks with an annotation can match
	switch q.Played {
	case PlayedAny:
	case PlayedNever:
		w.add("COALESCE(an.play_count, 0) = 0")
	case PlayedBefore:
		w.add("COALESCE(an.play_count, 0) > 0 AND COALESCE(an.played_at, 0) < ?", q.Before)
		annotated = true
	default:
		return nil, fmt.Errorf("%w: played filter %q", ErrInvalid, q.Played)
	}
	if q.Favorites {
		w.add("(an.starred_at IS NOT NULL OR COALESCE(an.play_count, 0) >= 2)")
	}

	if annotated {
		if !links.empty() {
			w.add(links.match(), links.args()...)
		}
		return s.shuffledCandidates(ctx, `annotations an CROSS JOIN tracks t
			ON an.user_id = ? AND an.item_type = 'track' AND t.id = an.item_id`, []any{userID}, w, limit)
	}
	maxRowid, err := s.maxTrackRowid(ctx)
	if err != nil {
		return nil, err
	}
	if links.empty() {
		if out, ok, err := s.sampleByRowid(ctx, userID, w, limit, maxRowid, 1); err != nil || ok {
			return out, err
		}
		return s.shuffledCandidates(ctx, `tracks t`+annotationJoin("track", "t.id"), []any{userID}, w, limit)
	}
	n, err := s.countLinks(ctx, links)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	// Probing costs about one lookup per rowid tried, reading the links about one per
	// linked track: probe when that should try fewer rowids than there are linked tracks.
	if probes := 1.25*float64(limit)*float64(maxRowid)/float64(n) + 16; probes < float64(n) {
		lw := &where{conds: slices.Clone(w.conds), args: slices.Clone(w.args)}
		lw.add(links.match(), links.args()...)
		if out, ok, err := s.sampleByRowid(ctx, userID, lw, limit, maxRowid, float64(n)/float64(maxRowid)); err != nil || ok {
			return out, err
		}
	}
	return s.shuffledCandidates(ctx, `(`+links.tracks()+`) c CROSS JOIN tracks t ON t.id = c.track_id`+
		annotationJoin("track", "t.id"), append(links.args(), userID), w, limit)
}

// candidateWhere returns the conditions every recommended track t meets: not missing, in the
// library scope (the condition TracksFrom applies) and no program episode.
func (s *Store) candidateWhere(ctx context.Context) *where {
	w := &where{}
	w.add("t.missing = 0")
	if c := trackCond(ctx, "t."); c != "" {
		w.add("(" + c + ")")
	}
	programsFilter(w, ProgramsExclude, s.programCond(ctx, "t."))
	return w
}

// candidateCols are the Candidate columns of a track t and the user's annotation an.
const candidateCols = `t.id, t.artist_id, t.album_artist_id, t.album_id, t.duration,
	COALESCE(an.play_count, 0) AS plays, COALESCE(an.played_at, 0) AS played_at,
	an.starred_at IS NOT NULL AS starred, COALESCE(an.rating, 0) AS rating`

// shuffledCandidates reads every candidate of from (which binds fromArgs and names the
// tracks t and the annotations an) that meets w, and returns limit of them at random.
func (s *Store) shuffledCandidates(ctx context.Context, from string, fromArgs []any, w *where, limit int) ([]Candidate, error) {
	var out []Candidate
	err := s.db.R.SelectContext(ctx, &out, `SELECT `+candidateCols+` FROM `+from+w.sql()+` ORDER BY RANDOM() LIMIT ?`,
		append(append(slices.Clone(fromArgs), w.args...), limit)...)
	if err != nil {
		return nil, fmt.Errorf("recommendation candidates: %w", err)
	}
	return out, nil
}

// Rowid sampling probes at most sampleBatch rowids per query, in at most sampleRounds
// rounds.
const (
	sampleBatch  = 2000
	sampleRounds = 8
)

// sampleByRowid draws limit candidates meeting w by probing random rowids of the tracks
// table (1..maxRowid): rejection sampling. Each rowid is tried once, in random order, and
// the candidates are kept in the order drawn, so every candidate is as likely to be drawn as
// any other whatever the gaps between rowids, and the sample is uniform. density is the
// expected share of rowids that are candidates; later rounds size their batch from the
// share seen so far. It reports false, and returns nothing, when the sample would take more
// than a quarter of the rowids (few tracks match, or the library is small): reading every
// candidate is about as cheap then.
func (s *Store) sampleByRowid(ctx context.Context, userID string, w *where, limit int, maxRowid int64, density float64) ([]Candidate, bool, error) {
	budget := int(maxRowid / 4)
	drawn := make(map[int64]bool)
	var out []Candidate
	hits := 0
	for range sampleRounds {
		need := limit - len(out)
		if need <= 0 {
			break
		}
		n := int(math.Ceil(1.25*float64(need)/density)) + 16
		if len(drawn)+n > budget {
			return nil, false, nil
		}
		n = min(n, sampleBatch)
		rowids := make([]int64, 0, n)
		list := make([]string, 0, n)
		for len(rowids) < n {
			if r := rand.Int64N(maxRowid) + 1; !drawn[r] {
				drawn[r] = true
				rowids = append(rowids, r)
				list = append(list, strconv.FormatInt(r, 10))
			}
		}
		// The rowids are integers drawn here, so they are inlined like library ids.
		var rows []struct {
			RowID int64 `db:"rid"`
			Candidate
		}
		if err := s.db.R.SelectContext(ctx, &rows, `SELECT t.rowid AS rid, `+candidateCols+`
			FROM tracks t`+annotationJoin("track", "t.id")+`
			WHERE t.rowid IN (`+strings.Join(list, ", ")+`) AND `+strings.Join(w.conds, " AND "),
			append([]any{userID}, w.args...)...); err != nil {
			return nil, false, fmt.Errorf("recommendation candidates: %w", err)
		}
		found := make(map[int64]Candidate, len(rows))
		for _, r := range rows {
			found[r.RowID] = r.Candidate
		}
		for _, r := range rowids {
			if c, ok := found[r]; ok && len(out) < limit {
				out = append(out, c)
			}
		}
		hits += len(rows)
		density = max(float64(hits)/float64(len(drawn)), 1/float64(maxRowid))
	}
	return out, len(out) == limit, nil
}

func (s *Store) maxTrackRowid(ctx context.Context) (int64, error) {
	var n int64
	if err := s.db.R.GetContext(ctx, &n, `SELECT COALESCE(MAX(rowid), 0) FROM tracks`); err != nil {
		return 0, fmt.Errorf("recommendation candidates: %w", err)
	}
	return n, nil
}

// linkSet is the artist and genre selection of a CandidateQuery: a track matches when one of
// its artists or album artists, or one of its genres, is listed.
type linkSet struct{ artists, genres []string }

func (l linkSet) empty() bool { return len(l.artists) == 0 && len(l.genres) == 0 }

// args binds the placeholders of match, tracks and countLinks: the artists, then the genres.
func (l linkSet) args() []any { return append(anys(l.artists), anys(l.genres)...) }

// match is the condition that the track t matches, checked track by track.
func (l linkSet) match() string {
	var parts []string
	if len(l.artists) > 0 {
		parts = append(parts, `EXISTS (SELECT 1 FROM track_artists la WHERE la.track_id = t.id AND la.artist_id IN (`+
			placeholders(len(l.artists))+`))`)
	}
	if len(l.genres) > 0 {
		parts = append(parts, `EXISTS (SELECT 1 FROM track_genres lg WHERE lg.track_id = t.id AND lg.genre_id IN (`+
			placeholders(len(l.genres))+`))`)
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// tracks selects the distinct ids (track_id) of the matching tracks, missing ones included.
func (l linkSet) tracks() string {
	var parts []string
	if len(l.artists) > 0 {
		parts = append(parts, `SELECT DISTINCT track_id FROM track_artists WHERE artist_id IN (`+placeholders(len(l.artists))+`)`)
	}
	if len(l.genres) > 0 {
		parts = append(parts, `SELECT DISTINCT track_id FROM track_genres WHERE genre_id IN (`+placeholders(len(l.genres))+`)`)
	}
	return strings.Join(parts, " UNION ")
}

// countLinks estimates from the link indexes alone how many tracks l matches. A track
// usually links its artist both as artist and as album artist, so artist links count half.
func (s *Store) countLinks(ctx context.Context, l linkSet) (int64, error) {
	var parts []string
	if len(l.artists) > 0 {
		parts = append(parts, `(SELECT COUNT(*) + 1 FROM track_artists WHERE artist_id IN (`+placeholders(len(l.artists))+`)) / 2`)
	}
	if len(l.genres) > 0 {
		parts = append(parts, `(SELECT COUNT(*) FROM track_genres WHERE genre_id IN (`+placeholders(len(l.genres))+`))`)
	}
	var n int64
	if err := s.db.R.GetContext(ctx, &n, `SELECT `+strings.Join(parts, " + "), l.args()...); err != nil {
		return 0, fmt.Errorf("recommendation candidates: %w", err)
	}
	return n, nil
}

// DailyMixRow is a stored daily mix.
type DailyMixRow struct {
	Day       string
	TrackIDs  []string
	CreatedAt int64
}

// GetDailyMix returns the user's mix of a local day (ErrNotFound when none was made).
func (s *Store) GetDailyMix(ctx context.Context, userID, day string) (*DailyMixRow, error) {
	ids, createdAt, err := s.getMix(ctx, dailyMixes, userID, day)
	if err != nil {
		return nil, err
	}
	return &DailyMixRow{Day: day, TrackIDs: ids, CreatedAt: createdAt}, nil
}

// SaveDailyMix stores the user's mix of a day unless one already exists (the first one wins),
// removes the user's mixes created before pruneBefore (unix ms), and returns the stored mix.
func (s *Store) SaveDailyMix(ctx context.Context, userID string, mix DailyMixRow, pruneBefore int64) (*DailyMixRow, error) {
	if err := s.saveMix(ctx, dailyMixes, userID, mix.Day, mix.TrackIDs, mix.CreatedAt, pruneBefore); err != nil {
		return nil, err
	}
	return s.GetDailyMix(ctx, userID, mix.Day)
}

// WeeklyMixRow is a stored weekly mix. Week is the local date of the week's Monday.
type WeeklyMixRow struct {
	Week      string
	TrackIDs  []string
	CreatedAt int64
}

// GetWeeklyMix returns the user's mix of a local week (ErrNotFound when none was made).
func (s *Store) GetWeeklyMix(ctx context.Context, userID, week string) (*WeeklyMixRow, error) {
	ids, createdAt, err := s.getMix(ctx, weeklyMixes, userID, week)
	if err != nil {
		return nil, err
	}
	return &WeeklyMixRow{Week: week, TrackIDs: ids, CreatedAt: createdAt}, nil
}

// SaveWeeklyMix stores the user's mix of a week unless one already exists (the first one
// wins), removes the user's mixes created before pruneBefore (unix ms), and returns the
// stored mix.
func (s *Store) SaveWeeklyMix(ctx context.Context, userID string, mix WeeklyMixRow, pruneBefore int64) (*WeeklyMixRow, error) {
	if err := s.saveMix(ctx, weeklyMixes, userID, mix.Week, mix.TrackIDs, mix.CreatedAt, pruneBefore); err != nil {
		return nil, err
	}
	return s.GetWeeklyMix(ctx, userID, mix.Week)
}

// mixTable is a table of stored mixes: one row per user and period.
type mixTable struct{ name, period, label string }

var (
	dailyMixes  = mixTable{name: "daily_mixes", period: "day", label: "daily mix"}
	weeklyMixes = mixTable{name: "weekly_mixes", period: "week", label: "weekly mix"}
)

func (s *Store) getMix(ctx context.Context, tb mixTable, userID, period string) ([]string, int64, error) {
	var row struct {
		TrackIDs  string `db:"track_ids"`
		CreatedAt int64  `db:"created_at"`
	}
	err := s.db.R.GetContext(ctx, &row, `SELECT track_ids, created_at FROM `+tb.name+` WHERE user_id = ? AND `+tb.period+` = ?`, userID, period)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("getting %s: %w", tb.label, err)
	}
	var ids []string
	if err := json.Unmarshal([]byte(row.TrackIDs), &ids); err != nil {
		return nil, 0, fmt.Errorf("decoding %s: %w", tb.label, err)
	}
	return ids, row.CreatedAt, nil
}

func (s *Store) saveMix(ctx context.Context, tb mixTable, userID, period string, ids []string, createdAt, pruneBefore int64) error {
	if ids == nil {
		ids = []string{}
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if _, err := s.db.W.ExecContext(ctx, `INSERT INTO `+tb.name+` (user_id, `+tb.period+`, track_ids, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, `+tb.period+`) DO NOTHING`, userID, period, string(b), createdAt); err != nil {
		return fmt.Errorf("saving %s: %w", tb.label, err)
	}
	if _, err := s.db.W.ExecContext(ctx, `DELETE FROM `+tb.name+` WHERE user_id = ? AND created_at < ?`, userID, pruneBefore); err != nil {
		return fmt.Errorf("pruning %s: %w", tb.label, err)
	}
	return nil
}

// ReplaceDailyMix replaces the user's stored mix of mix.Day with mix unless another request
// replaced it first: only a stored mix still created at prevCreatedAt changes. It returns
// the stored mix either way.
func (s *Store) ReplaceDailyMix(ctx context.Context, userID string, mix DailyMixRow, prevCreatedAt int64) (*DailyMixRow, error) {
	if err := s.replaceMix(ctx, dailyMixes, userID, mix.Day, mix.TrackIDs, mix.CreatedAt, prevCreatedAt); err != nil {
		return nil, err
	}
	return s.GetDailyMix(ctx, userID, mix.Day)
}

// ReplaceWeeklyMix is ReplaceDailyMix for the mix of a week.
func (s *Store) ReplaceWeeklyMix(ctx context.Context, userID string, mix WeeklyMixRow, prevCreatedAt int64) (*WeeklyMixRow, error) {
	if err := s.replaceMix(ctx, weeklyMixes, userID, mix.Week, mix.TrackIDs, mix.CreatedAt, prevCreatedAt); err != nil {
		return nil, err
	}
	return s.GetWeeklyMix(ctx, userID, mix.Week)
}

func (s *Store) replaceMix(ctx context.Context, tb mixTable, userID, period string, ids []string, createdAt, prevCreatedAt int64) error {
	if ids == nil {
		ids = []string{}
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if _, err := s.db.W.ExecContext(ctx, `UPDATE `+tb.name+` SET track_ids = ?, created_at = ?
		WHERE user_id = ? AND `+tb.period+` = ? AND created_at = ?`, string(b), createdAt, userID, period, prevCreatedAt); err != nil {
		return fmt.Errorf("replacing %s: %w", tb.label, err)
	}
	return nil
}
