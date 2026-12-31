package store

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"rainy/internal/model"
	"rainy/internal/util"
)

const (
	ProgramsAll     = ""
	ProgramsExclude = "exclude"
	ProgramsOnly    = "only"
)

type Programs struct {
	Libraries []int64               `json:"libraries"`
	Folders   []model.ProgramFolder `json:"folders"`
}

func (p Programs) clone() Programs {
	return Programs{Libraries: append([]int64{}, p.Libraries...), Folders: append([]model.ProgramFolder{}, p.Folders...)}
}

// gen counts the changes: a load that one overtook is not stored, so a slow reader never puts back an older list.
type programCache struct {
	mu     sync.RWMutex
	gen    uint64
	loaded bool
	p      Programs
}

func (c *programCache) get() (Programs, bool, uint64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.p, c.loaded, c.gen
}

func (c *programCache) set(p Programs, gen uint64) {
	c.mu.Lock()
	if c.gen == gen {
		c.p, c.loaded = p, true
	}
	c.mu.Unlock()
}

func (c *programCache) invalidate() {
	c.mu.Lock()
	c.gen++
	c.p, c.loaded = Programs{}, false
	c.mu.Unlock()
}

func (s *Store) ListPrograms(ctx context.Context) (Programs, error) {
	p, ok, gen := s.programs.get()
	if ok {
		return p.clone(), nil
	}
	p = Programs{Libraries: []int64{}, Folders: []model.ProgramFolder{}}
	if err := s.db.R.SelectContext(ctx, &p.Libraries, `SELECT id FROM libraries WHERE program = 1 ORDER BY id`); err != nil {
		return Programs{}, fmt.Errorf("listing program libraries: %w", err)
	}
	if err := s.db.R.SelectContext(ctx, &p.Folders, `SELECT library_id, path, created_at FROM program_folders
		ORDER BY library_id, path`); err != nil {
		return Programs{}, fmt.Errorf("listing program folders: %w", err)
	}
	s.programs.set(p, gen)
	return p.clone(), nil
}

func (s *Store) AddProgramFolder(ctx context.Context, libraryID int64, path string) error {
	p, ok := model.CleanFolderPath(path)
	if !ok {
		return fmt.Errorf("%w: folder path", ErrInvalid)
	}
	defer s.programs.invalidate()
	res, err := s.db.W.ExecContext(ctx, `INSERT INTO program_folders (library_id, path, created_at)
		SELECT id, ?, ? FROM libraries WHERE id = ?
		ON CONFLICT (library_id, path) DO NOTHING`, p, util.NowMs(), libraryID)
	if err != nil {
		return fmt.Errorf("adding program folder: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var exists bool
		if err := s.db.R.GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM libraries WHERE id = ?)`, libraryID); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
	}
	return nil
}

func (s *Store) RemoveProgramFolder(ctx context.Context, libraryID int64, path string) error {
	p, ok := model.CleanFolderPath(path)
	if !ok {
		return fmt.Errorf("%w: folder path", ErrInvalid)
	}
	defer s.programs.invalidate()
	return requireAffected(s.db.W.ExecContext(ctx, `DELETE FROM program_folders WHERE library_id = ? AND path = ?`, libraryID, p))
}

func (s *Store) programCond(ctx context.Context, prefix string) string {
	p, err := s.ListPrograms(ctx)
	lib, dir := prefix+"library_id", prefix+"dir"
	if err != nil {
		slog.Warn("loading programs", "err", err)
		return `(` + lib + ` IN (SELECT id FROM libraries WHERE program = 1)
			OR EXISTS (SELECT 1 FROM program_folders pf WHERE pf.library_id = ` + lib + ` AND (` + dir + ` = pf.path
			OR (` + dir + ` >= pf.path || '/' AND ` + dir + ` < pf.path || '0'))))`
	}
	return programsCond(prefix, p)
}

func (s *Store) andNotProgram(ctx context.Context, prefix string) string {
	c := s.programCond(ctx, prefix)
	if c == "0" {
		return ""
	}
	return " AND NOT (" + c + ")"
}

func (s *Store) AndNotProgram(ctx context.Context, prefix string) string {
	return s.andNotProgram(ctx, prefix)
}

// A present track outside the folders settles it first, so most albums cost one probe.
func (s *Store) albumProgram(ctx context.Context, alias string) string {
	c := s.programCond(ctx, "pt.")
	if c == "0" {
		return "0"
	}
	return `(CASE WHEN EXISTS (SELECT 1 FROM tracks pt WHERE pt.album_id = ` + alias + `.id AND pt.missing = 0 AND NOT (` + c + `)) THEN 0
		ELSE EXISTS (SELECT 1 FROM tracks pt WHERE pt.album_id = ` + alias + `.id AND pt.missing = 0) END)`
}

func (s *Store) AndNotProgramAlbum(ctx context.Context, alias string) string {
	c := s.albumProgram(ctx, alias)
	if c == "0" {
		return ""
	}
	return " AND NOT " + c
}

func (s *Store) ArtistMusicCounts(ctx context.Context, artistID string) (albums, songs int, err error) {
	var n struct {
		Albums int `db:"albums"`
		Songs  int `db:"songs"`
	}
	err = s.db.R.GetContext(ctx, &n, `SELECT COUNT(DISTINCT CASE WHEN ta.role = 'album_artist' THEN t.album_id END) AS albums,
			COUNT(DISTINCT t.id) AS songs
		FROM track_artists ta JOIN `+TracksFrom(ctx)+` t ON t.id = ta.track_id
		WHERE ta.artist_id = ? AND t.missing = 0`+s.andNotProgram(ctx, "t."),
		artistID)
	if err != nil {
		return 0, 0, fmt.Errorf("counting artist music: %w", err)
	}
	return n.Albums, n.Songs, nil
}

func programsFilter(w *where, mode, isProgram string) {
	switch mode {
	case ProgramsExclude:
		if isProgram != "0" {
			w.add("NOT (" + isProgram + ")")
		}
	case ProgramsOnly:
		w.add("(" + isProgram + ")")
	}
}

type ProgramShow struct {
	model.Album
	Episodes      int   `db:"episodes" json:"episodes"`
	Played        int   `db:"played_episodes" json:"played"`
	InProgress    int   `db:"in_progress_episodes" json:"inProgress"`
	LatestEpisode int64 `db:"latest_episode" json:"latestEpisodeAt"`
	ActivityAt    int64 `db:"activity_at" json:"activityAt"`
}

func (s *Store) ListProgramShows(ctx context.Context, userID string) ([]ProgramShow, error) {
	shows := []ProgramShow{}
	isProgram := s.albumProgram(ctx, "al")
	if isProgram == "0" {
		return shows, nil
	}
	err := s.db.R.SelectContext(ctx, &shows, `SELECT `+albumCols+`, 1 AS program,
			COUNT(t.id) AS episodes,
			SUM(COALESCE(tan.play_count, 0) > 0 AND b.track_id IS NULL) AS played_episodes,
			SUM(b.track_id IS NOT NULL) AS in_progress_episodes,
			MAX(t.created_at) AS latest_episode,
			MAX(MAX(t.created_at), MAX(COALESCE(tan.played_at, 0)), MAX(COALESCE(b.updated_at, 0))) AS activity_at
		FROM `+AlbumsFrom(ctx)+` al`+annotationJoin("album", "al.id")+`
		JOIN `+TracksFrom(ctx)+` t ON t.album_id = al.id AND t.missing = 0
		LEFT JOIN annotations tan ON tan.user_id = ? AND tan.item_type = 'track' AND tan.item_id = t.id
		LEFT JOIN bookmarks b ON b.user_id = ? AND b.track_id = t.id
		WHERE `+isProgram+`
		GROUP BY al.id
		ORDER BY activity_at DESC, al.sort_name, al.id`, userID, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("listing program shows: %w", err)
	}
	for i := range shows {
		fillAlbum(&shows[i].Album)
	}
	return shows, nil
}

func OrderEpisodes(tracks []model.Track) (byDate bool) {
	if !slices.ContainsFunc(tracks, func(t model.Track) bool { return len(t.ReleaseDate) > len("YYYY") }) {
		return false
	}
	slices.SortStableFunc(tracks, func(a, b model.Track) int {
		switch {
		case a.ReleaseDate == b.ReleaseDate:
			return 0
		case a.ReleaseDate == "":
			return 1
		case b.ReleaseDate == "":
			return -1
		}
		return strings.Compare(a.ReleaseDate, b.ReleaseDate) // a year or month alone is a prefix of the days in it
	})
	return true
}

func (s *Store) TrackBookmarks(ctx context.Context, userID string, trackIDs []string) ([]model.Bookmark, error) {
	out := []model.Bookmark{}
	for _, chunk := range chunks(dedupe(trackIDs)) {
		var got []model.Bookmark
		err := s.db.R.SelectContext(ctx, &got, `SELECT b.track_id, b.position_ms, b.comment, b.created_at, b.updated_at
			FROM bookmarks b JOIN `+TracksFrom(ctx)+` t ON t.id = b.track_id
			WHERE b.user_id = ? AND b.track_id IN (`+placeholders(len(chunk))+`)`, append([]any{userID}, anys(chunk)...)...)
		if err != nil {
			return nil, fmt.Errorf("listing bookmarks: %w", err)
		}
		out = append(out, got...)
	}
	return out, nil
}

func (s *Store) SetBookmarkPosition(ctx context.Context, userID, trackID string, positionMs int64) (*model.Bookmark, error) {
	now := util.NowMs()
	if _, err := s.db.W.ExecContext(ctx, `INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at)
		VALUES (?, ?, ?, '', ?, ?)
		ON CONFLICT (user_id, track_id) DO UPDATE SET position_ms = excluded.position_ms, updated_at = excluded.updated_at`,
		userID, trackID, positionMs, now, now); err != nil {
		return nil, fmt.Errorf("saving bookmark: %w", err)
	}
	var b model.Bookmark
	err := s.db.R.GetContext(ctx, &b, `SELECT track_id, position_ms, comment, created_at, updated_at
		FROM bookmarks WHERE user_id = ? AND track_id = ?`, userID, trackID)
	return &b, notFound(err)
}
