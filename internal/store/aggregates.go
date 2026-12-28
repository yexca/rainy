package store

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// tally counts string occurrences and returns the most common one; ties go to the value
// seen first (callers feed values in album order, so the first track wins ties).
type tally struct {
	order []string
	n     map[string]int
}

func (c *tally) add(v string) {
	if v == "" {
		return
	}
	if c.n == nil {
		c.n = map[string]int{}
	}
	if _, ok := c.n[v]; !ok {
		c.order = append(c.order, v)
	}
	c.n[v]++
}

func (c *tally) top() string {
	best, bestN := "", 0
	for _, v := range c.order {
		if c.n[v] > bestN {
			best, bestN = v, c.n[v]
		}
	}
	return best
}

// ignoredArticles reads the configured articles (defaults when unset/unreadable).
func (s *Store) ignoredArticles(ctx context.Context) []string {
	set, err := s.GetSettings(ctx, model.DefaultSettings(0))
	if err != nil {
		set = model.DefaultSettings(0)
	}
	return set.IgnoredArticleList()
}

// aggregateState records whether the stored aggregates follow from the tracks, so that
// refreshing only the albums and artists a change touched keeps them right. Its zero value
// says no: what an earlier process left behind is unknown.
type aggregateState struct {
	mu       sync.Mutex
	settled  bool     // a RefreshAll succeeded and nothing marked them stale since
	marks    int      // MarkAggregatesStale calls
	articles []string // the ignored articles that RefreshAll used
}

// MarkAggregatesStale records that tracks may have changed without the refresh of their
// albums and artists, until the next RefreshAll. A failed refresh does it by itself.
func (s *Store) MarkAggregatesStale() {
	s.aggregates.mu.Lock()
	defer s.aggregates.mu.Unlock()
	s.aggregates.settled = false
	s.aggregates.marks++
}

// AggregatesStale reports whether only RefreshAll brings the aggregates up to date: none
// succeeded since start, MarkAggregatesStale was called after the last one began, or the
// ignored articles, which every sort name depends on, changed since.
func (s *Store) AggregatesStale(ctx context.Context) bool {
	articles := s.ignoredArticles(ctx)
	s.aggregates.mu.Lock()
	defer s.aggregates.mu.Unlock()
	return !s.aggregates.settled || !slices.Equal(s.aggregates.articles, articles)
}

// RefreshAll recomputes every album, artist and genre.
func (s *Store) RefreshAll(ctx context.Context) (err error) {
	s.aggregates.mu.Lock()
	marks := s.aggregates.marks
	s.aggregates.mu.Unlock()
	articles := s.ignoredArticles(ctx)
	defer func() {
		if err != nil {
			s.MarkAggregatesStale()
			return
		}
		s.aggregates.mu.Lock()
		defer s.aggregates.mu.Unlock()
		if s.aggregates.marks == marks { // else a write this run may not have seen went wrong
			s.aggregates.settled, s.aggregates.articles = true, articles
		}
	}()
	if err := s.RelinkArtistAliases(ctx); err != nil {
		return err
	}
	if err := s.RefreshAlbums(ctx, nil); err != nil {
		return err
	}
	if err := s.RefreshArtists(ctx, nil); err != nil {
		return err
	}
	return s.RefreshGenres(ctx)
}

// RefreshGenres deletes genres no track references any more.
func (s *Store) RefreshGenres(ctx context.Context) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM genres WHERE id NOT IN (SELECT DISTINCT genre_id FROM track_genres)`)
	return err
}

// ---- albums

type albumTrackRow struct {
	ID            string  `db:"id"`
	AlbumID       string  `db:"album_id"`
	LibraryID     int64   `db:"library_id"`
	Album         string  `db:"album"`
	AlbumArtist   string  `db:"album_artist"`
	AlbumArtistID string  `db:"album_artist_id"`
	SortAlbum     string  `db:"sort_album"`
	SortArtist    string  `db:"sort_album_artist"`
	Year          int     `db:"year"`
	Date          string  `db:"date"`
	Genre         string  `db:"genre"`
	Compilation   bool    `db:"compilation"`
	DiscNumber    int     `db:"disc_number"`
	HasCover      bool    `db:"has_cover"`
	Duration      float64 `db:"duration"`
	Size          int64   `db:"size"`
	MbzAlbumID    string  `db:"mbz_album_id"`
	CreatedAt     int64   `db:"created_at"`
	UpdatedAt     int64   `db:"updated_at"`
}

// An album artist without a sort tag takes the one of the same name as the track's artist.
const albumTrackRowSQL = `SELECT id, album_id, library_id, album, album_artist, album_artist_id, sort_album,
	CASE WHEN sort_album_artist = '' AND artist = album_artist THEN sort_artist ELSE sort_album_artist END AS sort_album_artist, year, date, genre,
	compilation, disc_number, has_cover, duration, size, mbz_album_id, created_at, updated_at
	FROM tracks WHERE missing = 0`

const albumOrder = ` ORDER BY album_id, disc_number, track_number, path, id`

type albumAgg struct {
	names, artists, sorts, genres, mbz tally
	dates                              map[string]int    // month- or day-precise track date → tracks
	artistNames                        map[string]string // album_artist_id → first name seen
	artistSorts                        map[string]string // album_artist_id → first sort tag seen
	libs                               map[int64]int
	discs                              map[int]bool
	maxDisc                            int
	a                                  model.Album
	maxTrackUpdated                    int64
}

func (g *albumAgg) add(r *albumTrackRow) {
	if g.a.SongCount == 0 {
		g.a.CreatedAt = r.CreatedAt
		g.artistNames = map[string]string{}
		g.artistSorts = map[string]string{}
		g.libs = map[int64]int{}
		g.discs = map[int]bool{}
		g.dates = map[string]int{}
	}
	g.a.SongCount++
	g.names.add(r.Album)
	g.artists.add(r.AlbumArtistID)
	if _, ok := g.artistNames[r.AlbumArtistID]; !ok {
		g.artistNames[r.AlbumArtistID] = r.AlbumArtist
	}
	if g.artistSorts[r.AlbumArtistID] == "" {
		g.artistSorts[r.AlbumArtistID] = r.SortArtist
	}
	g.sorts.add(r.SortAlbum)
	g.genres.add(r.Genre)
	g.mbz.add(r.MbzAlbumID)
	if d := util.NormalizeDate(r.Date); len(d) > len("YYYY") {
		g.dates[d]++ // a year alone says no more than the album's year
	}
	g.libs[r.LibraryID]++
	disc := r.DiscNumber
	if disc < 1 {
		disc = 1
	}
	g.discs[disc] = true
	g.maxDisc = max(g.maxDisc, disc)
	g.a.Year = max(g.a.Year, r.Year)
	g.a.Compilation = g.a.Compilation || r.Compilation
	g.a.Duration += r.Duration
	g.a.Size += r.Size
	g.a.CreatedAt = min(g.a.CreatedAt, r.CreatedAt)
	g.maxTrackUpdated = max(g.maxTrackUpdated, r.UpdatedAt)
	if r.HasCover && g.a.CoverTrackID == "" {
		g.a.CoverTrackID = r.ID // rows arrive ordered by disc, track
	}
}

func (g *albumAgg) album(id string, articles []string) model.Album {
	a := g.a
	a.ID = id
	a.Name = g.names.top()
	a.AlbumArtistID = g.artists.top()
	a.AlbumArtist = g.artistNames[a.AlbumArtistID]
	if st := g.sorts.top(); st != "" {
		a.SortName = util.NormalizeSearch(st)
	} else {
		a.SortName = util.SortName(a.Name, articles)
	}
	a.Genre = g.genres.top()
	a.MbzAlbumID = g.mbz.top()
	a.ReleaseDate = g.releaseDate(a.Year)
	bestLib, bestN := int64(0), 0
	for lib, n := range g.libs {
		if n > bestN || (n == bestN && lib < bestLib) {
			bestLib, bestN = lib, n
		}
	}
	a.LibraryID = bestLib
	a.DiscCount = max(len(g.discs), g.maxDisc)
	a.SearchText, a.SearchReadings = searchColumns([]string{a.Name, a.AlbumArtist},
		append(slices.Sorted(slices.Values(g.sorts.order)), g.artistSorts[a.AlbumArtistID])...)
	return a
}

// releaseDate is the most common month- or day-precise date of the album's tracks (ties go
// to the earliest), or "" when there is none or it is not in the album's year.
func (g *albumAgg) releaseDate(year int) string {
	best, bestN := "", 0
	for d, n := range g.dates {
		if n > bestN || (n == bestN && d < best) {
			best, bestN = d, n
		}
	}
	if y, _, _ := util.DateParts(best); y != year {
		return ""
	}
	return best
}

// albumChanged compares what an album shows. The search columns do not count: updated_at versions
// the cover-art ids of clients.
func albumChanged(old, n *model.Album) bool {
	return old.LibraryID != n.LibraryID || old.Name != n.Name || old.SortName != n.SortName ||
		old.AlbumArtist != n.AlbumArtist || old.AlbumArtistID != n.AlbumArtistID || old.Year != n.Year ||
		old.ReleaseDate != n.ReleaseDate ||
		old.Genre != n.Genre || old.Compilation != n.Compilation || old.SongCount != n.SongCount ||
		old.DiscCount != n.DiscCount || math.Abs(old.Duration-n.Duration) > 0.0005 || old.Size != n.Size ||
		old.CoverTrackID != n.CoverTrackID || old.MbzAlbumID != n.MbzAlbumID ||
		old.CreatedAt != n.CreatedAt
}

const albumStoredCols = `id, library_id, name, sort_name, album_artist, album_artist_id, year, release_date, genre,
	compilation, song_count, disc_count, duration, size, cover_path, cover_track_id, mbz_album_id, search_text,
	search_readings, created_at, updated_at`

const albumUpsertSQL = `INSERT INTO albums (` + albumStoredCols + `)
	VALUES (:id, :library_id, :name, :sort_name, :album_artist, :album_artist_id, :year, :release_date, :genre, :compilation,
		:song_count, :disc_count, :duration, :size, :cover_path, :cover_track_id, :mbz_album_id, :search_text, :search_readings, :created_at, :updated_at)
	ON CONFLICT (id) DO UPDATE SET library_id = excluded.library_id, name = excluded.name, sort_name = excluded.sort_name,
		album_artist = excluded.album_artist, album_artist_id = excluded.album_artist_id, year = excluded.year,
		release_date = excluded.release_date, genre = excluded.genre, compilation = excluded.compilation, song_count = excluded.song_count,
		disc_count = excluded.disc_count, duration = excluded.duration, size = excluded.size,
		cover_track_id = excluded.cover_track_id, mbz_album_id = excluded.mbz_album_id,
		search_text = excluded.search_text, search_readings = excluded.search_readings, created_at = excluded.created_at, updated_at = excluded.updated_at`

// RefreshAlbums recomputes the given albums (nil = all) from their non-missing tracks:
// name/artist = most common values, year = max, release_date = releaseDate, genre = most
// common, counts, duration, size, created_at = min(tracks.created_at), cover_track_id =
// first track with an embedded picture ordered by disc/track. updated_at = max(previous, tracks.updated_at), raised to
// now when anything but the search columns changed. cover_path is preserved. Albums without tracks are deleted.
// A failure marks the aggregates stale (MarkAggregatesStale).
func (s *Store) RefreshAlbums(ctx context.Context, ids []string) (err error) {
	all := ids == nil
	ids = dedupe(ids)
	if !all && len(ids) == 0 {
		return nil
	}
	defer func() {
		if err != nil {
			s.MarkAggregatesStale()
		}
	}()
	articles := s.ignoredArticles(ctx)
	now := util.NowMs()

	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		aggs := map[string]*albumAgg{}
		existing := map[string]model.Album{}
		collect := func(query string, args ...any) error {
			rows, err := tx.QueryxContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var r albumTrackRow
				if err := rows.StructScan(&r); err != nil {
					return err
				}
				g := aggs[r.AlbumID]
				if g == nil {
					g = &albumAgg{}
					aggs[r.AlbumID] = g
				}
				g.add(&r)
			}
			return rows.Err()
		}
		loadExisting := func(query string, args ...any) error {
			var as []model.Album
			if err := tx.SelectContext(ctx, &as, query, args...); err != nil {
				return err
			}
			for _, a := range as {
				existing[a.ID] = a
			}
			return nil
		}

		targets := ids
		if all {
			if err := collect(albumTrackRowSQL + albumOrder); err != nil {
				return fmt.Errorf("loading album tracks: %w", err)
			}
			if err := loadExisting(`SELECT ` + albumStoredCols + ` FROM albums`); err != nil {
				return err
			}
			set := map[string]bool{}
			for id := range aggs {
				set[id] = true
			}
			for id := range existing {
				set[id] = true
			}
			targets = make([]string, 0, len(set))
			for id := range set {
				targets = append(targets, id)
			}
		} else {
			for _, chunk := range chunks(ids) {
				ph, args := placeholders(len(chunk)), anys(chunk)
				if err := collect(albumTrackRowSQL+` AND album_id IN (`+ph+`)`+albumOrder, args...); err != nil {
					return fmt.Errorf("loading album tracks: %w", err)
				}
				if err := loadExisting(`SELECT `+albumStoredCols+` FROM albums WHERE id IN (`+ph+`)`, args...); err != nil {
					return err
				}
			}
		}

		upsert, err := tx.PrepareNamedContext(ctx, albumUpsertSQL)
		if err != nil {
			return err
		}
		defer func() { _ = upsert.Close() }()
		var toDelete []string
		for _, id := range targets {
			if id == "" {
				continue
			}
			g := aggs[id]
			old, exists := existing[id]
			if g == nil {
				if exists {
					toDelete = append(toDelete, id)
				}
				continue
			}
			n := g.album(id, articles)
			sameSearch := old.SearchText == n.SearchText && old.SearchReadings == n.SearchReadings
			n.CoverPath = old.CoverPath
			updated := max(old.UpdatedAt, g.maxTrackUpdated)
			changed := !exists || albumChanged(&old, &n)
			if changed {
				updated = max(updated, now)
				if exists && updated <= old.UpdatedAt {
					updated = old.UpdatedAt + 1
				}
			}
			n.UpdatedAt = updated
			if !changed && sameSearch && n.UpdatedAt == old.UpdatedAt {
				continue
			}
			if _, err := upsert.ExecContext(ctx, &n); err != nil {
				return fmt.Errorf("saving album %s: %w", id, err)
			}
		}
		for _, chunk := range chunks(toDelete) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM albums WHERE id IN (`+placeholders(len(chunk))+`)`, anys(chunk)...); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---- artists

// artistTrackRow is one track_artists link of a present track. Sort is the track's sort tag
// and Mbz its MusicBrainz artist id for that role; both only describe the link's artist when
// the track has that one artist in the role (Whole: the joined display string is its name).
type artistTrackRow struct {
	ArtistID  string `db:"artist_id"`
	Role      string `db:"role"`
	Name      string `db:"name"`
	Whole     bool   `db:"whole"`
	ID        string `db:"id"`
	AlbumID   string `db:"album_id"`
	Sort      string `db:"sort"`
	Mbz       string `db:"mbz"`
	CreatedAt int64  `db:"created_at"`
	UpdatedAt int64  `db:"updated_at"`
}

const artistTrackRowSQL = `SELECT ta.artist_id, ta.role, ta.name, t.id, t.album_id, t.created_at, t.updated_at,
	CASE ta.role WHEN 'artist' THEN t.artist = ta.name ELSE t.album_artist = ta.name END AS whole,
	CASE ta.role WHEN 'artist' THEN t.sort_artist ELSE t.sort_album_artist END AS sort,
	CASE ta.role WHEN 'artist' THEN t.mbz_artist_id ELSE t.mbz_album_artist_id END AS mbz
	FROM track_artists ta JOIN tracks t ON t.id = ta.track_id WHERE t.missing = 0`

// artistOrder is the order links were written in, so that a tie between two spellings of a
// name goes the same way whether one artist or all are refreshed.
const artistOrder = ` ORDER BY ta.rowid`

type artistAgg struct {
	names, sorts, mbz tally
	albums            map[string]bool
	songs             map[string]bool
	createdAt         int64
	maxTrackUpdated   int64
}

func (g *artistAgg) add(trackID, name, sortName, mbz string, albumID string, isAlbumArtist bool, created, updated int64) {
	if g.songs == nil {
		g.songs = map[string]bool{}
		g.albums = map[string]bool{}
		g.createdAt = created
	}
	g.names.add(name)
	g.sorts.add(sortName)
	g.mbz.add(mbz)
	g.songs[trackID] = true
	if isAlbumArtist {
		g.albums[albumID] = true
	}
	g.createdAt = min(g.createdAt, created)
	g.maxTrackUpdated = max(g.maxTrackUpdated, updated)
}

const artistStoredCols = `id, name, sort_name, index_key, album_count, song_count, mbz_artist_id, image_path,
	search_text, search_readings, created_at, updated_at`

const artistUpsertSQL = `INSERT INTO artists (` + artistStoredCols + `)
	VALUES (:id, :name, :sort_name, :index_key, :album_count, :song_count, :mbz_artist_id, :image_path,
		:search_text, :search_readings, :created_at, :updated_at)
	ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_name = excluded.sort_name, index_key = excluded.index_key,
		album_count = excluded.album_count, song_count = excluded.song_count, mbz_artist_id = excluded.mbz_artist_id,
		search_text = excluded.search_text, search_readings = excluded.search_readings, created_at = excluded.created_at, updated_at = excluded.updated_at`

// RefreshArtists recomputes the given artists (nil = all) from the non-missing tracks
// track_artists links to them as artist or album artist: album_count = distinct albums as
// album artist, song_count = distinct tracks in either role, name = most common spelling,
// sort name from the sort tags of tracks they are the only artist of (in that role) or the
// name, index key, created_at = min. image_path is preserved. Artists without tracks are
// deleted. The id of an alias also refreshes the artist it is merged into; an artist with
// aliases (artist_aliases) is named after its shown name, sorted by it (by a sort tag only
// when it is also the most common spelling), and found by every one of its names. Every artist
// is also found by those sort tags.
// A failure marks the aggregates stale (MarkAggregatesStale).
func (s *Store) RefreshArtists(ctx context.Context, ids []string) (err error) {
	all := ids == nil
	ids = dedupe(ids)
	if !all && len(ids) == 0 {
		return nil
	}
	defer func() {
		if err != nil {
			s.MarkAggregatesStale()
		}
	}()
	articles := s.ignoredArticles(ctx)
	now := util.NowMs()

	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		aliases, err := loadAliasMap(ctx, tx)
		if err != nil {
			return err
		}
		merged, err := loadArtistAliases(ctx, tx, "")
		if err != nil {
			return err
		}
		if !all {
			for _, id := range ids {
				ids = append(ids, aliases.resolve(id))
			}
			ids = dedupe(ids)
		}
		aggs := map[string]*artistAgg{}
		existing := map[string]model.Artist{}
		collect := func(query string, args ...any) error {
			rows, err := tx.QueryxContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var r artistTrackRow
				if err := rows.StructScan(&r); err != nil {
					return err
				}
				if r.ArtistID == "" {
					continue
				}
				g := aggs[r.ArtistID]
				if g == nil {
					g = &artistAgg{}
					aggs[r.ArtistID] = g
				}
				sort, mbz := "", ""
				if r.Whole {
					sort, mbz = r.Sort, r.Mbz
				}
				g.add(r.ID, r.Name, sort, mbz, r.AlbumID, r.Role == RoleAlbumArtist, r.CreatedAt, r.UpdatedAt)
			}
			return rows.Err()
		}
		loadExisting := func(query string, args ...any) error {
			var as []model.Artist
			if err := tx.SelectContext(ctx, &as, query, args...); err != nil {
				return err
			}
			for _, a := range as {
				existing[a.ID] = a
			}
			return nil
		}

		targets := ids
		if all {
			if err := collect(artistTrackRowSQL + artistOrder); err != nil {
				return fmt.Errorf("loading artist tracks: %w", err)
			}
			if err := loadExisting(`SELECT ` + artistStoredCols + ` FROM artists`); err != nil {
				return err
			}
			set := map[string]bool{}
			for id := range aggs {
				set[id] = true
			}
			for id := range existing {
				set[id] = true
			}
			targets = make([]string, 0, len(set))
			for id := range set {
				targets = append(targets, id)
			}
		} else {
			for _, chunk := range chunks(ids) {
				ph, args := placeholders(len(chunk)), anys(chunk)
				if err := collect(artistTrackRowSQL+` AND ta.artist_id IN (`+ph+`)`+artistOrder, args...); err != nil {
					return fmt.Errorf("loading artist tracks: %w", err)
				}
				if err := loadExisting(`SELECT `+artistStoredCols+` FROM artists WHERE id IN (`+ph+`)`, args...); err != nil {
					return err
				}
			}
		}

		upsert, err := tx.PrepareNamedContext(ctx, artistUpsertSQL)
		if err != nil {
			return err
		}
		defer func() { _ = upsert.Close() }()
		var toDelete []string
		for _, id := range targets {
			if id == "" {
				continue
			}
			g := aggs[id]
			old, exists := existing[id]
			if g == nil {
				if exists {
					toDelete = append(toDelete, id)
				}
				continue
			}
			n := model.Artist{ID: id, ImagePath: old.ImagePath, MbzArtistID: g.mbz.top(),
				AlbumCount: len(g.albums), SongCount: len(g.songs), CreatedAt: g.createdAt}
			n.Name = g.names.top()
			names := merged[id]
			if names != nil {
				n.Name = names.Display
			}
			if st := g.sorts.top(); st != "" && n.Name == g.names.top() {
				n.SortName = util.NormalizeSearch(st)
				n.IndexKey = util.IndexKey(st, articles)
			} else {
				n.SortName = util.SortName(n.Name, articles)
				n.IndexKey = util.IndexKey(n.Name, articles)
			}
			found := []string{n.Name}
			if names != nil {
				found = append([]string{n.Name, names.Name}, names.Aliases...)
			}
			n.SearchText, n.SearchReadings = searchColumns(found, slices.Sorted(slices.Values(g.sorts.order))...)
			sameSearch := old.SearchText == n.SearchText && old.SearchReadings == n.SearchReadings
			changed := !exists || old.Name != n.Name || old.SortName != n.SortName || old.IndexKey != n.IndexKey ||
				old.AlbumCount != n.AlbumCount || old.SongCount != n.SongCount || old.MbzArtistID != n.MbzArtistID ||
				old.CreatedAt != n.CreatedAt
			updated := max(old.UpdatedAt, g.maxTrackUpdated)
			if changed {
				updated = max(updated, now)
				if exists && updated <= old.UpdatedAt {
					updated = old.UpdatedAt + 1
				}
			}
			n.UpdatedAt = updated
			if !changed && sameSearch && n.UpdatedAt == old.UpdatedAt {
				continue
			}
			if _, err := upsert.ExecContext(ctx, &n); err != nil {
				return fmt.Errorf("saving artist %s: %w", id, err)
			}
		}
		for _, chunk := range chunks(toDelete) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM artists WHERE id IN (`+placeholders(len(chunk))+`)`, anys(chunk)...); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetAlbumCoverPath sets an album's folder image (absolute path, "" for none) and bumps
// updated_at (and the album artist's) when it changed.
func (s *Store) SetAlbumCoverPath(ctx context.Context, albumID, coverPath string) error {
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var cur struct {
			CoverPath     string `db:"cover_path"`
			AlbumArtistID string `db:"album_artist_id"`
		}
		if err := tx.GetContext(ctx, &cur, `SELECT cover_path, album_artist_id FROM albums WHERE id = ?`, albumID); err != nil {
			return notFound(err)
		}
		if cur.CoverPath == coverPath {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE albums SET cover_path = ?, updated_at = `+bumpVersion+` WHERE id = ?`,
			coverPath, now, now, albumID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE artists SET updated_at = `+bumpVersion+` WHERE id = ?`, now, now, cur.AlbumArtistID)
		return err
	})
}

// SetArtistImagePath sets an artist's image (absolute path, "" for none) and bumps
// updated_at when it changed.
func (s *Store) SetArtistImagePath(ctx context.Context, artistID, path string) error {
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var cur string
		if err := tx.GetContext(ctx, &cur, `SELECT image_path FROM artists WHERE id = ?`, artistID); err != nil {
			return notFound(err)
		}
		if cur == path {
			return nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE artists SET image_path = ?, updated_at = `+bumpVersion+` WHERE id = ?`, path, now, now, artistID)
		return err
	})
}

// TouchAlbums bumps updated_at of the given albums (cover cache busting); the new value is
// always strictly greater than the old one.
func (s *Store) TouchAlbums(ctx context.Context, ids []string) error {
	ids = dedupe(ids)
	if len(ids) == 0 {
		return nil
	}
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		for _, chunk := range chunks(ids) {
			args := append([]any{now, now}, anys(chunk)...)
			if _, err := tx.ExecContext(ctx, `UPDATE albums SET updated_at = `+bumpVersion+` WHERE id IN (`+placeholders(len(chunk))+`)`, args...); err != nil {
				return err
			}
		}
		return nil
	})
}
