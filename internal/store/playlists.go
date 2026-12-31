package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

func playlistSelect(ctx context.Context) string {
	return `SELECT p.id, p.name, p.comment, p.owner_id, COALESCE(u.username, '') AS owner_name, p.public,
	COALESCE(agg.song_count, 0) AS song_count, COALESCE(agg.duration, 0) AS duration, p.created_at, p.updated_at,
	COALESCE(agg.albums_updated_at, 0) AS albums_updated_at
	FROM playlists p
	LEFT JOIN users u ON u.id = p.owner_id
	LEFT JOIN (
		SELECT pt.playlist_id, COUNT(*) AS song_count, SUM(t.duration) AS duration,
			MAX(COALESCE(al.updated_at, 0)) AS albums_updated_at
		FROM ` + visibleEntriesFrom(ctx) + `
		LEFT JOIN albums al ON al.id = t.album_id
		GROUP BY pt.playlist_id
	) agg ON agg.playlist_id = p.id`
}

func visibleEntriesFrom(ctx context.Context) string {
	return `playlist_tracks pt JOIN ` + TracksFrom(ctx) + ` t ON t.id = pt.track_id AND t.missing = 0`
}

type visibleEntry struct {
	Position int    `db:"position"`
	TrackID  string `db:"track_id"`
}

func visibleEntries(ctx context.Context, q queryer, id string) ([]visibleEntry, error) {
	var out []visibleEntry
	err := q.SelectContext(ctx, &out, `SELECT pt.position, pt.track_id FROM `+visibleEntriesFrom(ctx)+`
		WHERE pt.playlist_id = ? ORDER BY pt.position`, id)
	return out, err
}

func versionOf(n int, trackID func(int) string) string {
	h := sha256.New()
	for i := range n {
		_, _ = h.Write([]byte(trackID(i) + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func PlaylistVersion(visible []model.Track) string {
	return versionOf(len(visible), func(i int) string { return visible[i].ID })
}

func entriesVersion(visible []visibleEntry) string {
	return versionOf(len(visible), func(i int) string { return visible[i].TrackID })
}

func (s *Store) ListPlaylists(ctx context.Context, userID string) ([]model.Playlist, error) {
	pls := []model.Playlist{}
	err := s.db.R.SelectContext(ctx, &pls, playlistSelect(ctx)+` WHERE p.owner_id = ? OR p.public = 1
		ORDER BY p.name COLLATE NOCASE, p.id`, userID)
	if err != nil {
		return nil, err
	}
	for i := range pls {
		fillPlaylist(&pls[i])
	}
	return pls, nil
}

func (s *Store) GetPlaylist(ctx context.Context, id string) (*model.Playlist, error) {
	return getPlaylist(ctx, s.db.R, id)
}

func getPlaylist(ctx context.Context, q queryer, id string) (*model.Playlist, error) {
	var p model.Playlist
	if err := q.GetContext(ctx, &p, playlistSelect(ctx)+` WHERE p.id = ?`, id); err != nil {
		return nil, notFound(err)
	}
	fillPlaylist(&p)
	return &p, nil
}

// savePlaylist answers with the playlist as this change left it: read after the transaction, the version could already
// be of another change that the caller has not seen.
func (s *Store) savePlaylist(ctx context.Context, id string, change func(tx *sqlx.Tx) error) (*model.Playlist, error) {
	var p *model.Playlist
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		if err := change(tx); err != nil {
			return err
		}
		visible, err := visibleEntries(ctx, tx, id)
		if err != nil {
			return err
		}
		if p, err = getPlaylist(ctx, tx, id); err != nil {
			return err
		}
		p.Version = entriesVersion(visible)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Store) PlaylistTracks(ctx context.Context, id, userID string) ([]model.Track, error) {
	var tracks []model.Track
	q := s.trackSelect(ctx, visibleEntriesFrom(ctx), false) +
		` WHERE pt.playlist_id = ? ORDER BY pt.position`
	if err := s.db.R.SelectContext(ctx, &tracks, q, userID, id); err != nil {
		return nil, err
	}
	return fillTracks(tracks), nil
}

func existingTrackIDs(ctx context.Context, tx *sqlx.Tx, ids []string) ([]string, error) {
	known := map[string]bool{}
	for _, chunk := range chunks(dedupe(ids)) {
		var got []string
		if err := tx.SelectContext(ctx, &got, `SELECT id FROM `+TracksFrom(ctx)+` WHERE id IN (`+placeholders(len(chunk))+`)`, anys(chunk)...); err != nil {
			return nil, err
		}
		for _, id := range got {
			known[id] = true
		}
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if known[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func insertPlaylistTracks(ctx context.Context, tx *sqlx.Tx, playlistID string, start int, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	stmt, err := tx.PreparexContext(ctx, `INSERT INTO playlist_tracks (playlist_id, position, track_id) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()
	for i, id := range ids {
		if _, err := stmt.ExecContext(ctx, playlistID, start+i, id); err != nil {
			return err
		}
	}
	return nil
}

func touchPlaylist(ctx context.Context, tx *sqlx.Tx, id string) error {
	now := util.NowMs()
	return requireAffected(tx.ExecContext(ctx, `UPDATE playlists SET updated_at = `+bumpVersion+` WHERE id = ?`, now, now, id))
}

// CreatePlaylist fills p with what was stored.
func (s *Store) CreatePlaylist(ctx context.Context, p *model.Playlist, trackIDs []string) error {
	if p.ID == "" {
		p.ID = util.NewID()
	}
	now := util.NowMs()
	if p.CreatedAt == 0 {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	saved, err := s.savePlaylist(ctx, p.ID, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO playlists (id, name, comment, owner_id, public, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, p.ID, p.Name, p.Comment, p.OwnerID, p.Public, p.CreatedAt, p.UpdatedAt); err != nil {
			return constraint(err, "playlist")
		}
		ids, err := existingTrackIDs(ctx, tx, trackIDs)
		if err != nil {
			return err
		}
		if err := checkPlaylistSize(len(ids), 0); err != nil {
			return err
		}
		return insertPlaylistTracks(ctx, tx, p.ID, 0, ids)
	})
	if err != nil {
		return fmt.Errorf("creating playlist: %w", err)
	}
	*p = *saved
	return nil
}

// PlaylistChanges holds the fields to write; nil leaves one as it is.
type PlaylistChanges struct {
	Name    *string
	Comment *string
	Public  *bool
}

func (s *Store) UpdatePlaylist(ctx context.Context, id string, c PlaylistChanges) (*model.Playlist, error) {
	now := util.NowMs()
	return s.savePlaylist(ctx, id, func(tx *sqlx.Tx) error {
		return requireAffected(tx.ExecContext(ctx, `UPDATE playlists SET name = COALESCE(?, name), comment = COALESCE(?, comment),
			public = COALESCE(?, public), updated_at = `+bumpVersion+` WHERE id = ?`, c.Name, c.Comment, c.Public, now, now, id))
	})
}

func (s *Store) DeletePlaylist(ctx context.Context, id string) error {
	return requireAffected(s.db.W.ExecContext(ctx, `DELETE FROM playlists WHERE id = ?`, id))
}

func entriesAt(ctx context.Context, tx *sqlx.Tx, id string, ifVersion *string) ([]visibleEntry, error) {
	visible, err := visibleEntries(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if ifVersion != nil && entriesVersion(visible) != *ifVersion {
		return nil, ErrOutdated
	}
	return visible, nil
}

func (s *Store) SetPlaylistTracks(ctx context.Context, id string, trackIDs []string, ifVersion *string) (*model.Playlist, error) {
	return s.savePlaylist(ctx, id, func(tx *sqlx.Tx) error {
		if err := touchPlaylist(ctx, tx, id); err != nil {
			return err
		}
		if _, err := entriesAt(ctx, tx, id, ifVersion); err != nil {
			return err
		}
		var old []playlistEntry
		if err := tx.SelectContext(ctx, &old, `SELECT pt.track_id, (t.missing = 1 OR NOT `+trackVisible(ctx, "t.")+`) AS hidden
			FROM playlist_tracks pt JOIN tracks t ON t.id = pt.track_id
			WHERE pt.playlist_id = ? ORDER BY pt.position`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM playlist_tracks WHERE playlist_id = ?`, id); err != nil {
			return err
		}
		ids, err := existingTrackIDs(ctx, tx, trackIDs)
		if err != nil {
			return err
		}
		merged := mergeHiddenEntries(old, ids)
		if err := checkPlaylistSize(len(merged), len(old)); err != nil {
			return err
		}
		return insertPlaylistTracks(ctx, tx, id, 0, merged)
	})
}

type playlistEntry struct {
	TrackID string `db:"track_id"`
	Hidden  bool   `db:"hidden"`
}

func mergeHiddenEntries(old []playlistEntry, visible []string) []string {
	type anchor struct {
		id  string
		occ int
	}
	var lead []string
	after := map[anchor][]string{}
	var order []anchor
	seen := map[string]int{}
	var cur *anchor
	for _, e := range old {
		if !e.Hidden {
			seen[e.TrackID]++
			cur = &anchor{e.TrackID, seen[e.TrackID]}
			continue
		}
		if cur == nil {
			lead = append(lead, e.TrackID)
			continue
		}
		if _, ok := after[*cur]; !ok {
			order = append(order, *cur)
		}
		after[*cur] = append(after[*cur], e.TrackID)
	}
	out := make([]string, 0, len(visible)+len(old))
	out = append(out, lead...)
	seen = map[string]int{}
	for _, id := range visible {
		out = append(out, id)
		seen[id]++
		k := anchor{id, seen[id]}
		if h, ok := after[k]; ok {
			out = append(out, h...)
			delete(after, k)
		}
	}
	for _, k := range order {
		out = append(out, after[k]...)
	}
	return out
}

const MaxPlaylistTracks = 10000

func checkPlaylistSize(total, before int) error {
	if total > MaxPlaylistTracks && total > before {
		return fmt.Errorf("%w: a playlist may have at most %d tracks", ErrInvalid, MaxPlaylistTracks)
	}
	return nil
}

func (s *Store) AppendPlaylistTracks(ctx context.Context, id string, trackIDs []string) (*model.Playlist, error) {
	return s.savePlaylist(ctx, id, func(tx *sqlx.Tx) error {
		if err := touchPlaylist(ctx, tx, id); err != nil {
			return err
		}
		var count, next int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*), COALESCE(MAX(position) + 1, 0) FROM playlist_tracks WHERE playlist_id = ?`, id,
		).Scan(&count, &next); err != nil {
			return err
		}
		ids, err := existingTrackIDs(ctx, tx, trackIDs)
		if err != nil {
			return err
		}
		if err := checkPlaylistSize(count+len(ids), count); err != nil {
			return err
		}
		return insertPlaylistTracks(ctx, tx, id, next, ids)
	})
}

// RemovePlaylistPositions skips positions that the visible list does not have, or refuses them when exact is set.
func (s *Store) RemovePlaylistPositions(ctx context.Context, id string, positions []int, ifVersion *string, exact bool) (*model.Playlist, error) {
	return s.savePlaylist(ctx, id, func(tx *sqlx.Tx) error {
		if err := touchPlaylist(ctx, tx, id); err != nil {
			return err
		}
		visible, err := entriesAt(ctx, tx, id, ifVersion)
		if err != nil {
			return err
		}
		remove := map[int]bool{}
		for _, idx := range positions {
			if idx >= 0 && idx < len(visible) {
				remove[visible[idx].Position] = true
			} else if exact {
				return fmt.Errorf("%w: positions must be from 0 to %d, the last song", ErrInvalid, len(visible)-1)
			}
		}
		if len(remove) == 0 {
			return nil
		}
		var all []struct {
			Position int    `db:"position"`
			TrackID  string `db:"track_id"`
		}
		if err := tx.SelectContext(ctx, &all, `SELECT position, track_id FROM playlist_tracks WHERE playlist_id = ? ORDER BY position`, id); err != nil {
			return err
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].Position < all[j].Position })
		keep := make([]string, 0, len(all))
		for _, e := range all {
			if !remove[e.Position] {
				keep = append(keep, e.TrackID)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM playlist_tracks WHERE playlist_id = ?`, id); err != nil {
			return err
		}
		return insertPlaylistTracks(ctx, tx, id, 0, keep)
	})
}
