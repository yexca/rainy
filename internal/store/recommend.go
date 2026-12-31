package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"modernc.org/sqlite"

	"rainy/internal/db"
	"rainy/internal/model"
	"rainy/internal/util"
)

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
	// The CROSS JOINs fix the join order: the planner may scan every track_artists row otherwise. The hidden tracks are
	// listed once, which spares reading the row of every track with a common genre.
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

// scanner.UnknownArtist and scanner.VariousArtist, which store cannot import.
var placeholderArtistIDs = []string{util.ArtistID("[Unknown Artist]"), util.ArtistID("Various Artists")}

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

func tieSeed(ids []string) int64 {
	h := fnv.New64a()
	for _, id := range slices.Sorted(slices.Values(ids)) {
		_, _ = h.Write([]byte(id + "\n"))
	}
	return int64(h.Sum64())
}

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

type ListeningExposure struct {
	Plays   int
	Artists map[string]int
	Genres  map[string]int
}

func (s *Store) ListeningExposure(ctx context.Context, userID string) (*ListeningExposure, error) {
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

type ArtistOpinion struct {
	ArtistID string
	Starred  bool
	Rating   int
	Stars    float64
	Rated    [6]float64
	Plays    float64
}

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

type LinkName struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

type TrackLinks struct {
	Artists []LinkName
	Genres  []LinkName
}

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

type Candidate struct {
	ID            string  `db:"id"`
	ArtistID      string  `db:"artist_id"`
	AlbumArtistID string  `db:"album_artist_id"`
	AlbumID       string  `db:"album_id"`
	Duration      float64 `db:"duration"`
	Plays         int     `db:"plays"`
	PlayedAt      int64   `db:"played_at"`
	Starred       bool    `db:"starred"`
	Rating        int     `db:"rating"`
}

const (
	PlayedAny    = ""
	PlayedNever  = "never"
	PlayedBefore = "before"
)

type CandidateQuery struct {
	ArtistIDs []string
	GenreIDs  []string
	Played    string
	Before    int64
	Favorites bool
	Limit     int
	Only      *CandidateFilter
}

type CandidateFilter struct {
	Exclude         []string
	ShorterThan     float64
	NoInstrumentals bool
}

const instrumentalFunc = "rainy_instrumental"

func init() {
	sqlite.MustRegisterDeterministicScalarFunction(instrumentalFunc, 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		title, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("%s: want (text)", instrumentalFunc)
		}
		return util.IsInstrumentalTitle(title), nil
	})
}

func (w *where) only(f *CandidateFilter) error {
	if f == nil {
		return nil
	}
	w.add("COALESCE(an.rating, 0) != 1")
	if len(f.Exclude) > 0 {
		ids, err := json.Marshal(f.Exclude)
		if err != nil {
			return err
		}
		w.add("t.id NOT IN (SELECT value FROM json_each(?))", string(ids))
	}
	if f.ShorterThan > 0 {
		w.add("t.duration < ?", f.ShorterThan)
	}
	if f.NoInstrumentals {
		w.add("NOT " + instrumentalFunc + "(t.title)")
	}
	return nil
}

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

	w := s.candidateWhere(ctx)
	if err := w.only(q.Only); err != nil {
		return nil, err
	}
	annotated := q.Favorites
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
	// Probing costs about one lookup per rowid tried, reading the links one per linked track.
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

func (s *Store) candidateWhere(ctx context.Context) *where {
	w := &where{}
	w.add("t.missing = 0")
	if c := trackCond(ctx, "t."); c != "" {
		w.add("(" + c + ")")
	}
	programsFilter(w, ProgramsExclude, s.programCond(ctx, "t."))
	return w
}

const candidateCols = `t.id, t.artist_id, t.album_artist_id, t.album_id, t.duration,
	COALESCE(an.play_count, 0) AS plays, COALESCE(an.played_at, 0) AS played_at,
	an.starred_at IS NOT NULL AS starred, COALESCE(an.rating, 0) AS rating`

func (s *Store) shuffledCandidates(ctx context.Context, from string, fromArgs []any, w *where, limit int) ([]Candidate, error) {
	var out []Candidate
	err := s.db.R.SelectContext(ctx, &out, `SELECT `+candidateCols+` FROM `+from+w.sql()+` ORDER BY RANDOM() LIMIT ?`,
		append(append(slices.Clone(fromArgs), w.args...), limit)...)
	if err != nil {
		return nil, fmt.Errorf("recommendation candidates: %w", err)
	}
	return out, nil
}

const (
	sampleBatch  = 2000
	sampleRounds = 8
)

// Rejection sampling: each rowid is tried once, in random order, so gaps between rowids favour no track.
// False when it would take over a quarter of the rowids: reading every candidate is as cheap then.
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
		// Integers drawn here, so inlining them is safe.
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

type linkSet struct{ artists, genres []string }

func (l linkSet) empty() bool { return len(l.artists) == 0 && len(l.genres) == 0 }

// The bind order of match, tracks and countLinks.
func (l linkSet) args() []any { return append(anys(l.artists), anys(l.genres)...) }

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

// A track usually links its artist in both roles, so artist links count half.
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

type DailyMixRow struct {
	Day       string
	TrackIDs  []string
	CreatedAt int64
}

func (s *Store) GetDailyMix(ctx context.Context, userID, day string) (*DailyMixRow, error) {
	ids, createdAt, err := s.getMix(ctx, dailyMixes, userID, day)
	if err != nil {
		return nil, err
	}
	return &DailyMixRow{Day: day, TrackIDs: ids, CreatedAt: createdAt}, nil
}

func (s *Store) SaveDailyMix(ctx context.Context, userID string, mix DailyMixRow, pruneBefore int64) (*DailyMixRow, error) {
	if err := s.saveMix(ctx, dailyMixes, userID, mix.Day, mix.TrackIDs, mix.CreatedAt, pruneBefore); err != nil {
		return nil, err
	}
	return s.GetDailyMix(ctx, userID, mix.Day)
}

type WeeklyMixRow struct {
	Week      string
	TrackIDs  []string
	CreatedAt int64
}

func (s *Store) GetWeeklyMix(ctx context.Context, userID, week string) (*WeeklyMixRow, error) {
	ids, createdAt, err := s.getMix(ctx, weeklyMixes, userID, week)
	if err != nil {
		return nil, err
	}
	return &WeeklyMixRow{Week: week, TrackIDs: ids, CreatedAt: createdAt}, nil
}

func (s *Store) SaveWeeklyMix(ctx context.Context, userID string, mix WeeklyMixRow, pruneBefore int64) (*WeeklyMixRow, error) {
	if err := s.saveMix(ctx, weeklyMixes, userID, mix.Week, mix.TrackIDs, mix.CreatedAt, pruneBefore); err != nil {
		return nil, err
	}
	return s.GetWeeklyMix(ctx, userID, mix.Week)
}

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

func (s *Store) ReplaceDailyMix(ctx context.Context, userID string, mix DailyMixRow, prevCreatedAt int64) (*DailyMixRow, error) {
	if err := s.replaceMix(ctx, dailyMixes, userID, mix.Day, mix.TrackIDs, mix.CreatedAt, prevCreatedAt); err != nil {
		return nil, err
	}
	return s.GetDailyMix(ctx, userID, mix.Day)
}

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
