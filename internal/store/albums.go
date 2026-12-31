package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"rainy/internal/model"
)

const albumCols = `al.id, al.library_id, al.name, al.sort_name, al.album_artist, al.album_artist_id, al.year,
	al.release_date, al.genre, al.compilation, al.song_count, al.disc_count, al.duration, al.size, al.cover_path, al.cover_track_id,
	al.mbz_album_id, al.search_text, al.created_at, al.updated_at, ` + albumArtistLinks + `, ` + annotationCols

func (s *Store) albumSelect(ctx context.Context) string {
	return s.albumSelectFrom(ctx, AlbumsFrom(ctx))
}

func (s *Store) albumSelectFrom(ctx context.Context, from string) string {
	return `SELECT ` + albumCols + `, ` + s.albumProgram(ctx, "al") + ` AS program FROM ` + from + ` al`
}

type AlbumQuery struct {
	UserID       string
	Q            string
	ArtistID     string
	SoleArtist   bool
	Genre        string
	LibraryID    int64
	FromYear     int
	ToYear       int
	Starred      bool
	Played       bool
	Programs     string
	CreatedAfter int64
	IDs          []string
	Sort         string
	Order        string
	Seed         uint32
	Offset       int
	Limit        int
	NoTotal      bool
}

const albumDate = "NULLIF(al.release_date, '')"

var albumSorts = map[string]sortSpec{
	"name":      {expr: "al.sort_name", then: []string{"al.name COLLATE NOCASE"}},
	"artist":    {expr: "COALESCE((SELECT ar.sort_name FROM artists ar WHERE ar.id = al.album_artist_id), lower(al.album_artist))", then: []string{"al.year", albumDate + " NULLS LAST", "al.sort_name"}},
	"year":      {expr: "al.year", with: []string{albumDate}, then: []string{"al.sort_name"}},
	"recent":    {expr: "al.created_at", desc: true},
	"random":    {expr: "RANDOM()"},
	"played":    {expr: "COALESCE(an.played_at, 0)", desc: true},
	"frequent":  {expr: "COALESCE(an.play_count, 0)", desc: true, then: []string{"COALESCE(an.played_at, 0) DESC"}},
	"starred":   {expr: "an.starred_at", desc: true, nullsLast: true},
	"rating":    {expr: "COALESCE(an.rating, 0)", desc: true, then: []string{"al.sort_name"}},
	"songCount": {expr: "al.song_count", desc: true},
	"duration":  {expr: "al.duration", desc: true},
}

func AlbumSorts() []string { return slices.Sorted(maps.Keys(albumSorts)) }

func (q *AlbumQuery) where(ctx context.Context, s *Store) *where {
	w := &where{}
	w.tokens("al", q.Q)
	if q.ArtistID != "" {
		w.add("(al.album_artist_id = ? OR al.id IN ("+albumArtistAlbums("?")+"))", q.ArtistID, q.ArtistID)
		if q.SoleArtist {
			w.add(`NOT EXISTS (SELECT 1 FROM tracks xt JOIN track_artists xa ON xa.track_id = xt.id AND xa.role = 'album_artist'
				WHERE xt.album_id = al.id AND xt.missing = 0 AND xa.artist_id != ?)`, q.ArtistID)
		}
	}
	if q.Genre != "" {
		w.add(`EXISTS (SELECT 1 FROM `+TracksFrom(ctx)+` t JOIN track_genres tg ON tg.track_id = t.id JOIN genres g ON g.id = tg.genre_id
			WHERE t.album_id = al.id AND t.missing = 0 AND g.name = ?)`, q.Genre)
	}
	if q.LibraryID > 0 {
		w.add("al.library_id = ?", q.LibraryID)
	}
	from, to := q.FromYear, q.ToYear
	if from > 0 && to > 0 && from > to {
		from, to = to, from
	}
	if from > 0 {
		w.add("al.year >= ?", from)
	}
	if to > 0 {
		w.add("al.year <= ?", to)
	}
	if q.Starred {
		w.add("an.starred_at IS NOT NULL")
	}
	if q.Played {
		w.add("COALESCE(an.play_count, 0) > 0")
	}
	if q.CreatedAfter > 0 {
		w.add("al.created_at >= ?", q.CreatedAfter)
	}
	if q.IDs != nil {
		w.in("al.id", q.IDs)
	}
	if q.Programs != ProgramsAll {
		programsFilter(w, q.Programs, s.albumProgram(ctx, "al"))
	}
	return w
}

func (s *Store) ListAlbums(ctx context.Context, q AlbumQuery) ([]model.Album, int, error) {
	w := q.where(ctx, s)
	args := append([]any{q.UserID}, w.args...)
	join := annotationJoin("album", "al.id")
	total := -1
	if !q.NoTotal {
		var err error
		if total, err = s.countAlbums(ctx, w, args); err != nil {
			return nil, 0, err
		}
		if total == 0 || (q.Limit > 0 && q.Offset >= total) {
			return []model.Album{}, total, nil
		}
	}
	spec, ok := albumSorts[q.Sort]
	if !ok {
		spec = albumSorts["name"]
	}
	order := orderBy(spec, q.Order, "al.id", q.Seed)
	query := s.albumSelect(ctx) + join + w.sql() + order + limitClause(q.Offset, q.Limit)
	if q.Limit > 0 {
		query = s.albumSelectFrom(ctx, "albums") + join + pageOf("al.id", AlbumsFrom(ctx)+" al"+join+w.sql(), order, q.Offset, q.Limit)
		args = append([]any{q.UserID}, args...)
	}
	var albums []model.Album
	if err := s.db.R.SelectContext(ctx, &albums, query, args...); err != nil {
		return nil, 0, fmt.Errorf("listing albums: %w", err)
	}
	return fillAlbums(albums), total, nil
}

func (s *Store) CountAlbums(ctx context.Context, q AlbumQuery) (int, error) {
	w := q.where(ctx, s)
	return s.countAlbums(ctx, w, append([]any{q.UserID}, w.args...))
}

func (s *Store) countAlbums(ctx context.Context, w *where, args []any) (int, error) {
	var total int
	if err := s.db.R.GetContext(ctx, &total, `SELECT COUNT(*) FROM `+AlbumsFrom(ctx)+` al`+annotationJoin("album", "al.id")+w.sql(), args...); err != nil {
		return 0, fmt.Errorf("counting albums: %w", err)
	}
	return total, nil
}

func (s *Store) GetAlbum(ctx context.Context, id, userID string) (*model.Album, error) {
	var a model.Album
	if err := s.db.R.GetContext(ctx, &a, s.albumSelect(ctx)+annotationJoin("album", "al.id")+` WHERE al.id = ?`, userID, id); err != nil {
		return nil, notFound(err)
	}
	fillAlbum(&a)
	return &a, nil
}

func (s *Store) AlbumsAppearsOn(ctx context.Context, artistID, userID string) ([]model.Album, error) {
	var albums []model.Album
	err := s.db.R.SelectContext(ctx, &albums, s.albumSelect(ctx)+annotationJoin("album", "al.id")+`
		WHERE al.album_artist_id != ? AND al.id NOT IN (`+albumArtistAlbums("?")+`)
			AND EXISTS (SELECT 1 FROM track_artists ta JOIN `+TracksFrom(ctx)+` t ON t.id = ta.track_id
				WHERE ta.artist_id = ? AND ta.role = 'artist' AND t.album_id = al.id AND t.missing = 0)
		ORDER BY al.year, `+albumDate+` NULLS LAST, al.sort_name, al.id`, userID, artistID, artistID, artistID)
	if err != nil {
		return nil, err
	}
	return fillAlbums(albums), nil
}

const artistCols = `ar.id, ar.name, ar.sort_name, ar.index_key, ar.album_count, ar.song_count, ar.mbz_artist_id,
	ar.image_path, ar.search_text, ar.created_at, ar.updated_at, ` + annotationCols

func artistSelect(ctx context.Context) string {
	return `SELECT ` + artistCols + ` FROM ` + ArtistsFrom(ctx) + ` ar`
}

type ArtistQuery struct {
	UserID           string
	Q                string
	LibraryID        int64
	AlbumArtistsOnly bool
	Starred          bool
	ExcludePrograms  bool
	Sort             string
	Order            string
	Seed             uint32
	Offset           int
	Limit            int
}

const artistLetter = `CASE WHEN ar.index_key = '' THEN '#' ELSE ar.index_key END`

var artistSorts = map[string]sortSpec{
	// Letters are contiguous runs, as the offsets of ArtistIndex need.
	"name":       {expr: artistLetter, with: []string{"ar.sort_name"}, then: []string{"ar.name COLLATE NOCASE"}},
	"albumCount": {expr: "ar.album_count", desc: true, then: []string{"ar.sort_name"}},
	"songCount":  {expr: "ar.song_count", desc: true, then: []string{"ar.sort_name"}},
	"played":     {expr: "COALESCE(an.played_at, 0)", desc: true},
	"frequent":   {expr: "COALESCE(an.play_count, 0)", desc: true, then: []string{"ar.sort_name"}},
	"random":     {expr: "RANDOM()"},
	"recent":     {expr: "ar.created_at", desc: true},
	"starred":    {expr: "an.starred_at", desc: true, nullsLast: true},
	"rating":     {expr: "COALESCE(an.rating, 0)", desc: true, then: []string{"ar.sort_name"}},
}

func ArtistSorts() []string { return slices.Sorted(maps.Keys(artistSorts)) }

func (q *ArtistQuery) where(ctx context.Context, s *Store) (*where, error) {
	w := &where{}
	w.tokens("ar", q.Q)
	if q.Starred {
		w.add("an.starred_at IS NOT NULL")
	}
	narrow, err := s.narrowScope(ctx)
	if err != nil {
		return nil, err
	}
	role := ""
	if q.AlbumArtistsOnly {
		role = RoleAlbumArtist
	}
	readable := false
	if q.LibraryID > 0 {
		w.add(artistHasTrack(ctx, narrow, "", inList("t.library_id", []int64{q.LibraryID})))
		readable = role == ""
	}
	if q.ExcludePrograms {
		if c := s.programCond(ctx, "t."); c != "0" {
			w.add(artistHasTrack(ctx, narrow, role, "NOT ("+c+")"))
			readable = true
		}
	}
	if _, restricted := LibraryScope(ctx); !restricted {
		if q.AlbumArtistsOnly {
			w.add("ar.album_count > 0")
		}
	} else if !readable {
		w.add(artistHasTrack(ctx, narrow, role, ""))
	}
	return w, nil
}

// Only picks the cheaper plan of artistHasTrack: both give the same artists.
func (s *Store) narrowScope(ctx context.Context) (bool, error) {
	c := trackSetCond(ctx, "st.")
	if c == "" {
		return false, nil
	}
	var narrow bool
	if err := s.db.R.GetContext(ctx, &narrow, `SELECT 2 * (SELECT COUNT(*) FROM tracks st WHERE `+c+`) < (SELECT COUNT(*) FROM tracks)`); err != nil {
		return false, fmt.Errorf("sizing the library scope: %w", err)
	}
	return narrow, nil
}

// The inner query picks and counts the matches by id, so a scoped ctx counts albums and songs for the page only.
func (s *Store) artistPage(ctx context.Context, userID string, w *where, order string, offset, limit int, count bool, orderArgs ...any) ([]model.Artist, int, error) {
	from := artistsCounted(ctx) + ` ar` + annotationJoin("artist", "ar.id")
	total := "0"
	if count {
		total = "COUNT(*) OVER ()"
	}
	args := slices.Concat([]any{userID}, w.args, orderArgs)
	query := `SELECT ` + artistCols + `, ` + total + ` AS total FROM ` + from + w.sql() + order + limitClause(offset, limit)
	if limit > 0 {
		query = `SELECT ` + artistCols + `, page.total FROM (SELECT ar.id, ` + total + ` AS total FROM ` + from + w.sql() + order + limitClause(offset, limit) + `) page
			CROSS JOIN ` + artistsCounted(ctx) + ` ar ON ar.id = page.id` + annotationJoin("artist", "ar.id") + order
		args = slices.Concat(args, []any{userID}, orderArgs)
	}
	var rows []struct {
		model.Artist
		Total int `db:"total"`
	}
	if err := s.db.R.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, 0, err
	}
	artists := make([]model.Artist, len(rows))
	for i := range rows {
		artists[i] = rows[i].Artist
	}
	n := 0
	if len(rows) > 0 {
		n = rows[0].Total
	} else if count && offset > 0 { // past the end: no row carries the total
		if err := s.db.R.GetContext(ctx, &n, `SELECT COUNT(*) FROM `+from+w.sql(), append([]any{userID}, w.args...)...); err != nil {
			return nil, 0, err
		}
	}
	return fillArtists(artists), n, nil
}

func (s *Store) ListArtists(ctx context.Context, q ArtistQuery) ([]model.Artist, int, error) {
	w, err := q.where(ctx, s)
	if err != nil {
		return nil, 0, err
	}
	spec, ok := artistSorts[q.Sort]
	if !ok {
		spec = artistSorts["name"]
	}
	artists, total, err := s.artistPage(ctx, q.UserID, w, orderBy(spec, q.Order, "ar.id", q.Seed), q.Offset, q.Limit, true)
	if err != nil {
		return nil, 0, fmt.Errorf("listing artists: %w", err)
	}
	return artists, total, nil
}

func (s *Store) ArtistIndex(ctx context.Context, q ArtistQuery) ([]model.ArtistLetter, error) {
	w, err := q.where(ctx, s)
	if err != nil {
		return nil, err
	}
	dir := " ASC"
	if strings.EqualFold(q.Order, "desc") {
		dir = " DESC"
	}
	letters := []model.ArtistLetter{}
	query := `SELECT ` + artistLetter + ` AS "key", COUNT(*) AS "count" FROM ` + artistsCounted(ctx) + ` ar` +
		annotationJoin("artist", "ar.id") + w.sql() + ` GROUP BY 1 ORDER BY 1` + dir
	if err := s.db.R.SelectContext(ctx, &letters, query, append([]any{q.UserID}, w.args...)...); err != nil {
		return nil, fmt.Errorf("indexing artists: %w", err)
	}
	offset := 0
	for i := range letters {
		letters[i].Offset = offset
		offset += letters[i].Count
	}
	return letters, nil
}

func (s *Store) GetArtist(ctx context.Context, id, userID string) (*model.Artist, error) {
	var a model.Artist
	err := s.db.R.GetContext(ctx, &a, artistSelect(ctx)+annotationJoin("artist", "ar.id")+` WHERE ar.id = ?`, userID, id)
	if errors.Is(err, sql.ErrNoRows) {
		to, rerr := s.ResolveArtistID(ctx, id)
		if rerr != nil {
			return nil, rerr
		}
		if to != id {
			err = s.db.R.GetContext(ctx, &a, artistSelect(ctx)+annotationJoin("artist", "ar.id")+` WHERE ar.id = ?`, userID, to)
		}
	}
	if err != nil {
		return nil, notFound(err)
	}
	fillArtist(&a)
	return &a, nil
}

func (s *Store) ListGenres(ctx context.Context) ([]model.Genre, error) {
	genres := []model.Genre{}
	err := s.db.R.SelectContext(ctx, &genres, `SELECT g.id, g.name, COUNT(DISTINCT t.id) AS song_count,
			COUNT(DISTINCT t.album_id) AS album_count
		FROM genres g
		JOIN track_genres tg ON tg.genre_id = g.id
		JOIN `+TracksFrom(ctx)+` t ON t.id = tg.track_id AND t.missing = 0
		GROUP BY g.id, g.name
		ORDER BY g.name COLLATE NOCASE, g.id`)
	return genres, err
}

const minListedYear, maxListedYear = 1900, 2099

func (s *Store) ListYears(ctx context.Context) ([]model.Year, error) {
	years := []model.Year{}
	err := s.db.R.SelectContext(ctx, &years, `SELECT year, SUM(songs) AS song_count, SUM(albums) AS album_count FROM (
			SELECT t.year AS year, COUNT(*) AS songs, 0 AS albums FROM `+TracksFrom(ctx)+` t
				WHERE t.missing = 0 AND t.year BETWEEN ? AND ? GROUP BY t.year
			UNION ALL
			SELECT al.year, 0, COUNT(*) FROM `+AlbumsFrom(ctx)+` al WHERE al.year BETWEEN ? AND ? GROUP BY al.year
		) GROUP BY year ORDER BY year DESC`, minListedYear, maxListedYear, minListedYear, maxListedYear)
	if err != nil {
		return nil, fmt.Errorf("listing years: %w", err)
	}
	return years, nil
}

type SearchQuery struct {
	UserID       string
	Q            string
	LibraryID    int64
	ArtistOffset int
	ArtistLimit  int
	AlbumOffset  int
	AlbumLimit   int
	TrackOffset  int
	TrackLimit   int
}

type SearchResult struct {
	Artists []model.Artist `json:"artists"`
	Albums  []model.Album  `json:"albums"`
	Tracks  []model.Track  `json:"tracks"`
}

func (s *Store) Search(ctx context.Context, q SearchQuery) (*SearchResult, error) {
	res := &SearchResult{Artists: []model.Artist{}, Albums: []model.Album{}, Tracks: []model.Track{}}
	if q.ArtistLimit > 0 {
		aq := ArtistQuery{Q: q.Q, LibraryID: q.LibraryID}
		w, err := aq.where(ctx, s)
		if err != nil {
			return nil, err
		}
		if _, restricted := LibraryScope(ctx); !restricted {
			w.add("(ar.album_count > 0 OR ar.song_count > 0)") // a scope only has artists with songs
		}
		first, args := textFirst("ar", q.Q)
		res.Artists, _, err = s.artistPage(ctx, q.UserID, w, ` ORDER BY `+first+`ar.sort_name, ar.id`, q.ArtistOffset, q.ArtistLimit, false, args...)
		if err != nil {
			return nil, fmt.Errorf("searching artists: %w", err)
		}
	}
	if q.AlbumLimit > 0 {
		aq := AlbumQuery{UserID: q.UserID, Q: q.Q, LibraryID: q.LibraryID}
		w := aq.where(ctx, s)
		var albums []model.Album
		first, args := textFirst("al", q.Q)
		query := s.albumSelect(ctx) + annotationJoin("album", "al.id") + w.sql() + ` ORDER BY ` + first + `al.sort_name, al.id` + limitClause(q.AlbumOffset, q.AlbumLimit)
		if err := s.db.R.SelectContext(ctx, &albums, query, slices.Concat([]any{q.UserID}, w.args, args)...); err != nil {
			return nil, fmt.Errorf("searching albums: %w", err)
		}
		res.Albums = fillAlbums(albums)
	}
	if q.TrackLimit > 0 {
		tq := TrackQuery{UserID: q.UserID, Q: q.Q, LibraryID: q.LibraryID}
		w := tq.where(ctx, s)
		var tracks []model.Track
		first, args := textFirst("t", q.Q)
		query := s.trackSelect(ctx, TracksFrom(ctx)+" t", false) + w.sql() +
			` ORDER BY ` + first + `COALESCE(NULLIF(t.sort_title, ''), t.title) COLLATE NOCASE, t.id` + limitClause(q.TrackOffset, q.TrackLimit)
		if err := s.db.R.SelectContext(ctx, &tracks, query, slices.Concat([]any{q.UserID}, w.args, args)...); err != nil {
			return nil, fmt.Errorf("searching tracks: %w", err)
		}
		res.Tracks = fillTracks(tracks)
	}
	return res, nil
}
