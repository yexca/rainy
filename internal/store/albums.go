package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"rainy/internal/model"
)

const albumCols = `al.id, al.library_id, al.name, al.sort_name, al.album_artist, al.album_artist_id, al.year,
	al.release_date, al.genre, al.compilation, al.song_count, al.disc_count, al.duration, al.size, al.cover_path, al.cover_track_id,
	al.mbz_album_id, al.search_text, al.created_at, al.updated_at, ` + albumArtistLinks + `, ` + annotationCols

// albumSelect is "SELECT <album columns>, <program> FROM <albums as seen by ctx> al".
func (s *Store) albumSelect(ctx context.Context) string {
	return s.albumSelectFrom(ctx, AlbumsFrom(ctx))
}

// albumSelectFrom is albumSelect over from, an albums table or sub-select.
func (s *Store) albumSelectFrom(ctx context.Context, from string) string {
	return `SELECT ` + albumCols + `, ` + s.albumProgram(ctx, "al") + ` AS program FROM ` + from + ` al`
}

// AlbumQuery filters ListAlbums.
type AlbumQuery struct {
	UserID   string
	Q        string
	ArtistID string // albums it is an album artist of (track_artists)
	// SoleArtist keeps, with ArtistID, only the albums ArtistID is the only album artist of.
	SoleArtist bool
	Genre      string // albums containing a readable non-missing track of this genre
	LibraryID  int64
	FromYear   int // if FromYear > ToYear the bounds are swapped (Subsonic byYear)
	ToYear     int
	Starred    bool
	Played     bool   // only albums played by UserID (play_count > 0)
	Programs   string // ProgramsAll | ProgramsExclude | ProgramsOnly (Album.Program)
	// CreatedAfter keeps albums whose created_at is at or after this unix ms time (0 = any).
	CreatedAfter int64
	IDs          []string // only these albums when non-nil (an empty list matches nothing)
	Sort         string   // name, artist, year, recent, random, played, frequent, starred, rating, songCount, duration
	Order        string
	Seed         uint32 // with Sort "random": the same non-zero seed gives the same order; 0 = a new one per query
	Offset       int
	Limit        int  // 0 = unlimited
	NoTotal      bool // skip counting the matches; ListAlbums then returns -1 as the total
}

// albumDate orders albums within a year by release date, undated ones last ("NULLS LAST").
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
		// Only readable tracks count, so a hidden track's genre never matches its album.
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

// ListAlbums returns a page of albums and the total number of matches (-1 with NoTotal).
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
		// artist_links and program only for the page's albums
		query = s.albumSelectFrom(ctx, "albums") + join + pageOf("al.id", AlbumsFrom(ctx)+" al"+join+w.sql(), order, q.Offset, q.Limit)
		args = append([]any{q.UserID}, args...)
	}
	var albums []model.Album
	if err := s.db.R.SelectContext(ctx, &albums, query, args...); err != nil {
		return nil, 0, fmt.Errorf("listing albums: %w", err)
	}
	return fillAlbums(albums), total, nil
}

// CountAlbums returns the number of albums matching q (its paging, sort and NoTotal ignored):
// the ListAlbums total without listing a page.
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

// GetAlbum returns one album.
func (s *Store) GetAlbum(ctx context.Context, id, userID string) (*model.Album, error) {
	var a model.Album
	if err := s.db.R.GetContext(ctx, &a, s.albumSelect(ctx)+annotationJoin("album", "al.id")+` WHERE al.id = ?`, userID, id); err != nil {
		return nil, notFound(err)
	}
	fillAlbum(&a)
	return &a, nil
}

// AlbumsAppearsOn returns albums containing non-missing tracks linked to artistID as one of
// their artists whose album artists do not include it (compilations, features, a circle's
// albums), ordered by year, release date and name.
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

// ---- artists

const artistCols = `ar.id, ar.name, ar.sort_name, ar.index_key, ar.album_count, ar.song_count, ar.mbz_artist_id,
	ar.image_path, ar.search_text, ar.created_at, ar.updated_at, ` + annotationCols

// artistSelect is "SELECT <artist columns> FROM <artists as seen by ctx> ar".
func artistSelect(ctx context.Context) string {
	return `SELECT ` + artistCols + ` FROM ` + ArtistsFrom(ctx) + ` ar`
}

// ArtistQuery filters ListArtists.
type ArtistQuery struct {
	UserID           string
	Q                string
	LibraryID        int64 // artists with non-missing tracks in this library
	AlbumArtistsOnly bool  // album_count > 0
	Starred          bool
	ExcludePrograms  bool   // only artists with a present track outside program folders (of their albums, with AlbumArtistsOnly)
	Sort             string // name, albumCount, songCount, played, frequent, random, recent
	Order            string
	Seed             uint32 // as AlbumQuery.Seed
	Offset           int
	Limit            int // 0 = unlimited
}

// artistLetter is an artist's index letter ("#" when unset); "#" sorts before "A".
const artistLetter = `CASE WHEN ar.index_key = '' THEN '#' ELSE ar.index_key END`

var artistSorts = map[string]sortSpec{
	// Index letter first, so each letter is one contiguous run (a Han name sorts under its
	// pinyin initial) and the offsets of ArtistIndex line up with the list.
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

// where returns the conditions of q over artistsCounted, those of ctx's scope included.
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
	readable := false // a condition already requires a readable track in role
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

// narrowScope reports whether ctx reads less than half of the indexed tracks: then an artist
// list is cheaper to find from the readable tracks than artist by artist (artistHasTrack).
// Either way gives the same artists.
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

// artistPage returns the page of artists matching w in order and, with count, the number of
// all matches (else 0). It picks and counts the matches by id in one inner query, so the
// album and song counts of a scoped ctx are computed for the page only, or for every match
// when order needs them. An unseeded random order is drawn anew within the page. orderArgs
// are the arguments of order.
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

// ListArtists returns a page of artists and the total number of matches.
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

// ArtistIndex returns the index letters of ListArtists(q) sorted by name in q.Order, each
// with its artist count and the offset of its first artist; q.Sort, Offset and Limit are
// ignored and letters without artists are left out.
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

// GetArtist returns one artist; the id of an alias returns the artist it is merged into.
func (s *Store) GetArtist(ctx context.Context, id, userID string) (*model.Artist, error) {
	var a model.Artist
	err := s.db.R.GetContext(ctx, &a, artistSelect(ctx)+annotationJoin("artist", "ar.id")+` WHERE ar.id = ?`, userID, id)
	if errors.Is(err, sql.ErrNoRows) {
		// The id of an alias (a link from before the merge) finds the artist it is merged into.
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

// ListGenres returns genres that have non-missing tracks, with song/album counts, sorted
// by name.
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

// ---- search

// SearchQuery is a combined artist/album/track search. A limit <= 0 returns no items of
// that kind (Subsonic semantics: artistCount=0 means none).
type SearchQuery struct {
	UserID       string
	Q            string // "" matches everything (Subsonic search3 full sync)
	LibraryID    int64
	ArtistOffset int
	ArtistLimit  int
	AlbumOffset  int
	AlbumLimit   int
	TrackOffset  int
	TrackLimit   int
}

// SearchResult holds the matches of Search; slices are never nil.
type SearchResult struct {
	Artists []model.Artist `json:"artists"`
	Albums  []model.Album  `json:"albums"`
	Tracks  []model.Track  `json:"tracks"`
}

// Search matches every token of q (where.tokens) against the search columns of artists (only
// those with albums or songs), albums and non-missing tracks. Rows found by a reading alone
// come last (textFirst).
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
