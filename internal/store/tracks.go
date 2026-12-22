package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// trackColumns are the tracks table columns in schema order (lyrics last-but-not-selected in
// list queries is handled separately).
var trackColumns = []string{
	"id", "library_id", "path", "dir", "filename", "suffix", "size", "mtime",
	"title", "album", "artist", "album_artist", "album_id", "artist_id", "album_artist_id",
	"track_number", "track_total", "disc_number", "disc_total", "disc_subtitle",
	"year", "date", "original_year", "genre", "composer", "comment", "lyrics", "has_lrc", "bpm", "compilation",
	"duration", "bitrate", "sample_rate", "bit_depth", "channels", "codec", "has_cover", "cover_hash",
	"rg_track_gain", "rg_track_peak", "rg_album_gain", "rg_album_peak",
	"mbz_track_id", "mbz_album_id", "mbz_artist_id", "mbz_album_artist_id",
	"sort_title", "sort_album", "sort_artist", "sort_album_artist",
	"search_text", "missing", "created_at", "updated_at", "album_artist_tag",
}

var (
	// trackListCols selects every column except the (potentially large) lyrics text.
	trackListCols = func() string {
		cols := make([]string, 0, len(trackColumns))
		for _, c := range trackColumns {
			if c != "lyrics" {
				cols = append(cols, "t."+c)
			}
		}
		return strings.Join(cols, ", ")
	}()

	trackUpsertSQL = func() string {
		named := make([]string, len(trackColumns))
		var sets []string
		for i, c := range trackColumns {
			named[i] = ":" + c
			if c != "id" && c != "created_at" {
				sets = append(sets, c+" = excluded."+c)
			}
		}
		return `INSERT INTO tracks (` + strings.Join(trackColumns, ", ") + `) VALUES (` + strings.Join(named, ", ") +
			`) ON CONFLICT (id) DO UPDATE SET ` + strings.Join(sets, ", ")
	}()
)

// trackSelect builds "SELECT <cols> FROM <from> LEFT JOIN albums … LEFT JOIN annotations …".
// from must introduce the tracks table as alias t and contain no bind parameters; the
// returned SQL has exactly one bind parameter (the user id) before any WHERE arguments.
func (s *Store) trackSelect(ctx context.Context, from string, withLyrics bool) string {
	cols := trackListCols
	if withLyrics {
		cols += ", t.lyrics"
	}
	return `SELECT ` + cols + `, t.segment_count, (t.lyrics != '') AS has_embedded_lyrics, ` + trackArtistLinks + `,
		COALESCE(al.updated_at, t.updated_at) AS album_updated_at, ` + coverRefCol(ctx) + ` AS cover_ref,
		tl.gain AS measured_gain, tl.peak AS measured_peak,
		(` + s.programCond(ctx, "t.") + `) AS program, ` + annotationCols + `
		FROM ` + from + `
		LEFT JOIN track_loudness tl ON tl.track_id = t.id AND tl.size = t.size AND tl.mtime = t.mtime
		LEFT JOIN albums al ON al.id = t.album_id` + annotationJoin("track", "t.id")
}

// coverRefCol selects model.Track.CoverRef: the smallest id of the live tracks readable by ctx
// whose embedded picture has t's hash (idx_tracks_cover_hash), so every track showing the
// same picture gets the same cover-art id.
func coverRefCol(ctx context.Context) string {
	scope := ""
	if c := trackCond(ctx, "c."); c != "" {
		scope = " AND (" + c + ")"
	}
	return `CASE WHEN t.has_cover = 1 AND length(t.cover_hash) = ` + strconv.Itoa(coverHashLen) + ` THEN COALESCE((SELECT MIN(c.id) FROM tracks c
		WHERE c.cover_hash = t.cover_hash AND c.missing = 0 AND c.has_cover = 1` + scope + `), '') ELSE '' END`
}

// TrackQuery filters ListTracks. Zero values mean "no filter".
type TrackQuery struct {
	UserID    string   // per-user annotations (and Starred filter) for this user
	Q         string   // search tokens, all must match search_text
	IDs       []string // restrict to these ids (non-nil empty slice matches nothing)
	AlbumID   string
	ArtistID  string // linked to this artist as artist or album artist (track_artists)
	Genre     string // genre name (case-insensitive)
	LibraryID int64
	Dir       string // exact library-relative directory
	DirPrefix string // directory and all its sub-directories
	FromYear  int
	ToYear    int
	Starred   bool   // only tracks starred by UserID
	Played    bool   // only tracks played by UserID (play_count > 0)
	Missing   string // "" exclude missing | "include" | "only"
	Programs  string // ProgramsAll | ProgramsExclude | ProgramsOnly (Track.Program)
	Sort      string // see trackSorts; unknown → "title"
	Order     string // "asc" | "desc" | "" (natural for the sort)
	Seed      uint32 // as AlbumQuery.Seed
	Offset    int
	Limit     int // 0 = unlimited
}

var trackSorts = map[string]sortSpec{
	"title":       {expr: "COALESCE(NULLIF(t.sort_title, ''), t.title) COLLATE NOCASE"},
	"artist":      {expr: "COALESCE(NULLIF(t.sort_artist, ''), t.artist) COLLATE NOCASE", then: []string{"COALESCE(NULLIF(t.sort_album, ''), t.album) COLLATE NOCASE", "t.album_id", "t.disc_number", "t.track_number"}},
	"album":       {expr: "COALESCE(NULLIF(t.sort_album, ''), t.album) COLLATE NOCASE", then: []string{"t.album_id", "t.disc_number", "t.track_number", "t.path"}},
	"albumArtist": {expr: "COALESCE(NULLIF(t.sort_album_artist, ''), t.album_artist) COLLATE NOCASE", then: []string{"COALESCE(NULLIF(t.sort_album, ''), t.album) COLLATE NOCASE", "t.album_id", "t.disc_number", "t.track_number"}},
	"year":        {expr: "t.year", then: []string{"COALESCE(NULLIF(t.sort_album, ''), t.album) COLLATE NOCASE", "t.album_id", "t.disc_number", "t.track_number"}},
	"duration":    {expr: "t.duration"},
	"recent":      {expr: "t.created_at", desc: true},
	"updated":     {expr: "t.updated_at", desc: true},
	"played":      {expr: "COALESCE(an.played_at, 0)", desc: true},
	"frequent":    {expr: "COALESCE(an.play_count, 0)", desc: true},
	"rating":      {expr: "COALESCE(an.rating, 0)", desc: true},
	"starred":     {expr: "an.starred_at", desc: true, nullsLast: true},
	"random":      {expr: "RANDOM()"},
	"path":        {expr: "t.path"},
	"track":       {expr: "t.disc_number", then: []string{"t.track_number", "t.path"}},
	"size":        {expr: "t.size"},
	"bitrate":     {expr: "t.bitrate"},
	"suffix":      {expr: "t.suffix", then: []string{"t.path"}},
}

func (q *TrackQuery) where(ctx context.Context, s *Store) *where {
	w := &where{}
	w.tokens("t.search_text", q.Q)
	if q.IDs != nil {
		w.in("t.id", q.IDs)
	}
	if q.AlbumID != "" {
		w.add("t.album_id = ?", q.AlbumID)
	}
	if q.ArtistID != "" {
		w.add(LinkedToArtists("t.", "", 1), q.ArtistID)
	}
	if q.Genre != "" {
		w.add(`t.id IN (SELECT tg.track_id FROM track_genres tg JOIN genres g ON g.id = tg.genre_id WHERE g.name = ?)`, q.Genre)
	}
	if q.LibraryID > 0 {
		w.add("t.library_id = ?", q.LibraryID)
	}
	if q.Dir != "" {
		w.add("t.dir = ?", strings.Trim(q.Dir, "/"))
	}
	if p := strings.Trim(q.DirPrefix, "/"); p != "" {
		// Exact case-sensitive prefix range under BINARY collation ('/' is 0x2f, '0' is 0x30),
		// avoiding SQLite LIKE's ASCII case-insensitivity on case-sensitive filesystems.
		w.add(`(t.dir = ? OR (t.dir >= ? AND t.dir < ?))`, p, p+"/", p+"0")
	}
	from, to := q.FromYear, q.ToYear
	if from > 0 && to > 0 && from > to {
		from, to = to, from
	}
	if from > 0 {
		w.add("t.year >= ?", from)
	}
	if to > 0 {
		w.add("t.year <= ?", to)
	}
	if q.Starred {
		w.add("an.starred_at IS NOT NULL")
	}
	if q.Played {
		w.add("COALESCE(an.play_count, 0) > 0")
	}
	switch q.Missing {
	case "include":
	case "only":
		w.add("t.missing = 1")
	default:
		w.add("t.missing = 0")
	}
	if q.Programs != ProgramsAll {
		programsFilter(w, q.Programs, s.programCond(ctx, "t."))
	}
	return w
}

// ListTracks returns a page of tracks and the total number of matches (ignoring
// offset/limit).
func (s *Store) ListTracks(ctx context.Context, q TrackQuery) ([]model.Track, int, error) {
	w := q.where(ctx, s)
	args := append([]any{q.UserID}, w.args...)

	var total int
	countSQL := `SELECT COUNT(*) FROM ` + TracksFrom(ctx) + ` t` + annotationJoin("track", "t.id") + w.sql()
	if err := s.db.R.GetContext(ctx, &total, countSQL, args...); err != nil {
		return nil, 0, fmt.Errorf("counting tracks: %w", err)
	}
	if total == 0 || (q.Limit > 0 && q.Offset >= total) {
		return []model.Track{}, total, nil
	}
	spec, ok := trackSorts[q.Sort]
	if !ok {
		spec = trackSorts["title"]
	}
	order := orderBy(spec, q.Order, "t.id", q.Seed)
	query := s.trackSelect(ctx, TracksFrom(ctx)+" t", false) + w.sql() + order + limitClause(q.Offset, q.Limit)
	if q.Limit > 0 {
		// artist_links and program only for the page's tracks
		query = s.trackSelect(ctx, "tracks t", false) +
			pageOf("t.id", TracksFrom(ctx)+" t"+annotationJoin("track", "t.id")+w.sql(), order, q.Offset, q.Limit)
		args = append([]any{q.UserID}, args...)
	}
	var tracks []model.Track
	if err := s.db.R.SelectContext(ctx, &tracks, query, args...); err != nil {
		return nil, 0, fmt.Errorf("listing tracks: %w", err)
	}
	return fillTracks(tracks), total, nil
}

// CountTracks returns the number of present tracks readable by ctx that are not program
// episodes: the total of ListTracks with Programs: ProgramsExclude and no other filter.
func (s *Store) CountTracks(ctx context.Context) (int, error) {
	var n int
	if err := s.db.R.GetContext(ctx, &n, `SELECT COUNT(*) FROM `+TracksFrom(ctx)+` t WHERE t.missing = 0`+
		s.andNotProgram(ctx, "t.")); err != nil {
		return 0, fmt.Errorf("counting tracks: %w", err)
	}
	return n, nil
}

// GetTrack returns one track including its embedded lyrics (missing tracks included;
// ErrNotFound outside the context's library scope).
func (s *Store) GetTrack(ctx context.Context, id, userID string) (*model.Track, error) {
	var t model.Track
	if err := s.db.R.GetContext(ctx, &t, s.trackSelect(ctx, TracksFrom(ctx)+" t", true)+` WHERE t.id = ?`, userID, id); err != nil {
		return nil, notFound(err)
	}
	fillTrack(&t)
	return &t, nil
}

// GetTracks returns the tracks for ids in the order given (duplicates repeated, unknown ids
// and ids outside the library scope skipped, missing tracks included, no lyrics text).
func (s *Store) GetTracks(ctx context.Context, ids []string, userID string) ([]model.Track, error) {
	byID := make(map[string]model.Track, len(ids))
	for _, chunk := range chunks(dedupe(ids)) {
		var ts []model.Track
		q := s.trackSelect(ctx, TracksFrom(ctx)+" t", false) + ` WHERE t.id IN (` + placeholders(len(chunk)) + `)`
		if err := s.db.R.SelectContext(ctx, &ts, q, append([]any{userID}, anys(chunk)...)...); err != nil {
			return nil, fmt.Errorf("getting tracks: %w", err)
		}
		for _, t := range ts {
			fillTrack(&t)
			byID[t.ID] = t
		}
	}
	out := make([]model.Track, 0, len(ids))
	for _, id := range ids {
		if t, ok := byID[id]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

// GetTrackByPath returns the track at a library-relative path (lyrics included). It is an
// indexing lookup and ignores the library scope.
func (s *Store) GetTrackByPath(ctx context.Context, libraryID int64, path string) (*model.Track, error) {
	var t model.Track
	err := s.db.R.GetContext(ctx, &t, s.trackSelect(ctx, "tracks t", true)+` WHERE t.library_id = ? AND t.path = ?`, "", libraryID, path)
	if err != nil {
		return nil, notFound(err)
	}
	fillTrack(&t)
	return &t, nil
}

// TrackFileState is the scanner's view of a stored track.
type TrackFileState struct {
	ID      string `db:"id"`
	Size    int64  `db:"size"`
	Mtime   int64  `db:"mtime"`
	Missing bool   `db:"missing"`
}

// TrackFileStates returns every track of a library keyed by relative path.
func (s *Store) TrackFileStates(ctx context.Context, libraryID int64) (map[string]TrackFileState, error) {
	rows, err := s.db.R.QueryxContext(ctx, `SELECT id, path, size, mtime, missing FROM tracks WHERE library_id = ?`, libraryID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]TrackFileState{}
	for rows.Next() {
		var st TrackFileState
		var path string
		if err := rows.Scan(&st.ID, &path, &st.Size, &st.Mtime, &st.Missing); err != nil {
			return nil, err
		}
		out[path] = st
	}
	return out, rows.Err()
}

// normalizeTrack derives the columns the store owns so every writer stays consistent:
// dir/filename/suffix from Path, Genre/Genres, search_text and timestamps.
func normalizeTrack(t *model.Track, now int64, aliases aliasMap) {
	t.Path = strings.Trim(strings.ReplaceAll(t.Path, `\`, "/"), "/")
	t.Dir, t.Filename, t.Suffix = util.PathParts(t.Path)
	if len(t.Genres) > 0 {
		t.Genres = util.SplitMulti(t.Genres, "")
	} else {
		t.Genres = util.SplitMulti([]string{t.Genre}, ";")
	}
	t.Genre = strings.Join(t.Genres, model.GenreJoiner)
	t.Artists = normalizeArtists(t.Artists, t.ArtistID, t.Artist, aliases)
	t.AlbumArtists = normalizeArtists(t.AlbumArtists, t.AlbumArtistID, t.AlbumArtist, aliases)
	if len(t.Artists) > 0 {
		t.ArtistID = t.Artists[0].ID
	}
	if len(t.AlbumArtists) > 0 {
		t.AlbumArtistID = t.AlbumArtists[0].ID
	}
	t.SearchText = util.NormalizeSearch(t.Title, t.Artist, t.Album, t.AlbumArtist, t.Composer, t.Filename)
	if t.CreatedAt == 0 {
		t.CreatedAt = now
	}
	if t.UpdatedAt == 0 {
		t.UpdatedAt = now
	}
}

// UpsertTracks inserts or updates tracks in one transaction (ON CONFLICT(id) DO UPDATE;
// an existing created_at is kept). IDs are generated when empty. Dir, Filename, Suffix,
// Genre and SearchText are derived from the other fields; track_genres and genres are
// rewritten from t.Genres (or Genre split on ";"). Aggregates are NOT refreshed.
func (s *Store) UpsertTracks(ctx context.Context, tracks []model.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	now := util.NowMs()
	for i := range tracks {
		if tracks[i].ID == "" {
			tracks[i].ID = util.NewID()
		}
	}
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		// Inside the transaction, so a concurrent change of the aliases is either seen here
		// or relinks these rows after they are written.
		aliases, err := loadAliasMap(ctx, tx)
		if err != nil {
			return err
		}
		for i := range tracks {
			normalizeTrack(&tracks[i], now, aliases)
		}
		upsert, err := tx.PrepareNamedContext(ctx, trackUpsertSQL)
		if err != nil {
			return fmt.Errorf("preparing track upsert: %w", err)
		}
		defer func() { _ = upsert.Close() }()
		delGenres, err := tx.PreparexContext(ctx, `DELETE FROM track_genres WHERE track_id = ?`)
		if err != nil {
			return err
		}
		defer func() { _ = delGenres.Close() }()
		addGenre, err := tx.PreparexContext(ctx, `INSERT INTO genres (id, name) VALUES (?, ?) ON CONFLICT DO NOTHING`)
		if err != nil {
			return err
		}
		defer func() { _ = addGenre.Close() }()
		link, err := tx.PreparexContext(ctx, `INSERT OR IGNORE INTO track_genres (track_id, genre_id) VALUES (?, ?)`)
		if err != nil {
			return err
		}
		defer func() { _ = link.Close() }()

		for i := range tracks {
			t := &tracks[i]
			if err := parkTrashedTrackAtPath(ctx, tx, t.LibraryID, t.Path, t.ID); err != nil {
				return err
			}
			if _, err := upsert.ExecContext(ctx, t); err != nil {
				return fmt.Errorf("upserting track %s (%s): %w", t.ID, t.Path, constraint(err, "track path"))
			}
			if err := writeTrackArtists(ctx, tx, t.ID, RoleArtist, t.Artists); err != nil {
				return err
			}
			if err := writeTrackArtists(ctx, tx, t.ID, RoleAlbumArtist, t.AlbumArtists); err != nil {
				return err
			}
			if _, err := delGenres.ExecContext(ctx, t.ID); err != nil {
				return err
			}
			for _, g := range t.Genres {
				gid := util.GenreID(g)
				if _, err := addGenre.ExecContext(ctx, gid, g); err != nil {
					return fmt.Errorf("adding genre %q: %w", g, err)
				}
				if _, err := link.ExecContext(ctx, t.ID, gid); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// SetCoverHashes stores the embedded-picture hash of tracks whose other columns did not
// change (track id → hash). updated_at stays: the hash versions the cover-art id itself.
// When a stored hash changes (a new picture, not the first hash of an indexed one), the
// albums showing that track's picture and their album artists get a new version, since
// their cover-art ids are versioned by updated_at.
func (s *Store) SetCoverHashes(ctx context.Context, hashes map[string]string) error {
	if len(hashes) == 0 {
		return nil
	}
	now := util.NowMs()
	const changed = `EXISTS (SELECT 1 FROM tracks WHERE id = ? AND cover_hash != '' AND cover_hash != ?)`
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		for id, hash := range hashes {
			if _, err := tx.ExecContext(ctx, `UPDATE artists SET updated_at = `+bumpVersion+`
				WHERE id IN (SELECT album_artist_id FROM albums WHERE cover_track_id = ?) AND `+changed,
				now, now, id, id, hash); err != nil {
				return fmt.Errorf("versioning artists of %s: %w", id, err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE albums SET updated_at = `+bumpVersion+`
				WHERE cover_track_id = ? AND `+changed, now, now, id, id, hash); err != nil {
				return fmt.Errorf("versioning albums of %s: %w", id, err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tracks SET cover_hash = ? WHERE id = ?`, hash, id); err != nil {
				return fmt.Errorf("saving cover hash of %s: %w", id, err)
			}
		}
		return nil
	})
}

// TrackIDByCoverVersion returns the smallest id of the live tracks readable by ctx whose
// embedded picture has cover-art version v (CoverVersionMatches), or ErrNotFound: the track
// a shared "tr-" id still names once its own track changed picture.
func (s *Store) TrackIDByCoverVersion(ctx context.Context, v int64) (string, error) {
	if v < 0 || v >= 1<<48 {
		return "", ErrNotFound
	}
	prefix := fmt.Sprintf("%012x", v)
	q := `SELECT MIN(c.id) FROM tracks c WHERE c.cover_hash >= ? AND c.cover_hash < ?
		AND length(c.cover_hash) = ` + strconv.Itoa(coverHashLen) + ` AND c.missing = 0 AND c.has_cover = 1`
	if c := trackCond(ctx, "c."); c != "" {
		q += ` AND (` + c + `)`
	}
	var id *string
	if err := s.db.R.GetContext(ctx, &id, q, prefix, prefix+"g"); err != nil {
		return "", err
	}
	if id == nil {
		return "", ErrNotFound
	}
	return *id, nil
}

// MarkTracksMissing sets or clears the missing flag (bumping updated_at).
func (s *Store) MarkTracksMissing(ctx context.Context, ids []string, missing bool) error {
	ids = dedupe(ids)
	if len(ids) == 0 {
		return nil
	}
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		for _, chunk := range chunks(ids) {
			args := append([]any{missing, now}, anys(chunk)...)
			if _, err := tx.ExecContext(ctx, `UPDATE tracks SET missing = ?, updated_at = ? WHERE id IN (`+placeholders(len(chunk))+`)`, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteTracks purges track rows together with their annotations and bookmarks
// (track_genres cascade). Playlist entries are kept (filtered out by joins).
func (s *Store) DeleteTracks(ctx context.Context, ids []string) error {
	ids = dedupe(ids)
	if len(ids) == 0 {
		return nil
	}
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		for _, chunk := range chunks(ids) {
			ph, args := placeholders(len(chunk)), anys(chunk)
			if _, err := tx.ExecContext(ctx, `DELETE FROM annotations WHERE item_type = 'track' AND item_id IN (`+ph+`)`, args...); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM bookmarks WHERE track_id IN (`+ph+`)`, args...); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id IN (`+ph+`)`, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateTrackPath moves a track to a new library-relative path (updating dir, filename,
// suffix, search_text and updated_at). A path already used by another track yields
// ErrConflict.
func (s *Store) UpdateTrackPath(ctx context.Context, id string, path string) error {
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var t model.Track
		err := tx.GetContext(ctx, &t, `SELECT title, artist, album, album_artist, composer FROM tracks WHERE id = ?`, id)
		if err != nil {
			return notFound(err)
		}
		t.Path = strings.Trim(strings.ReplaceAll(path, `\`, "/"), "/")
		t.Dir, t.Filename, t.Suffix = util.PathParts(t.Path)
		search := util.NormalizeSearch(t.Title, t.Artist, t.Album, t.AlbumArtist, t.Composer, t.Filename)
		_, err = tx.ExecContext(ctx, `UPDATE tracks SET path = ?, dir = ?, filename = ?, suffix = ?, search_text = ?, updated_at = ? WHERE id = ?`,
			t.Path, t.Dir, t.Filename, t.Suffix, search, util.NowMs(), id)
		return constraint(err, "track path")
	})
}

// AlbumIDsForTracks returns the distinct album ids of the given tracks.
func (s *Store) AlbumIDsForTracks(ctx context.Context, ids []string) ([]string, error) {
	return s.distinctForTracks(ctx, ids, `SELECT DISTINCT album_id FROM tracks WHERE id IN (%s)`)
}

// ArtistIDsForTracks returns the distinct ids of every artist and album artist of the given
// tracks.
func (s *Store) ArtistIDsForTracks(ctx context.Context, ids []string) ([]string, error) {
	return trackArtistIDs(ctx, s.db.R, ids)
}

func (s *Store) distinctForTracks(ctx context.Context, ids []string, query string) ([]string, error) {
	var out []string
	for _, chunk := range chunks(dedupe(ids)) {
		var got []string
		ph := placeholders(len(chunk))
		q := fmt.Sprintf(query, ph)
		args := anys(chunk)
		if strings.Count(q, "?") == 2*len(chunk) {
			args = append(args, anys(chunk)...)
		}
		if err := s.db.R.SelectContext(ctx, &got, q, args...); err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return dedupe(out), nil
}
