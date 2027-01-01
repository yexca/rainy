package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

type Adoption struct {
	Keep string
	From string
}

type Adopted struct {
	Albums  []string
	Artists []string
}

const adoptBatch = 200

const trashedCond = `id IN (SELECT track_id FROM trash WHERE track_id != '')`

func (s *Store) AdoptFile(ctx context.Context, keepID, fromID string) error {
	got, err := s.AdoptFiles(ctx, []Adoption{{Keep: keepID, From: fromID}})
	if err != nil {
		return err
	}
	if err := s.RefreshAlbums(ctx, got.Albums); err != nil {
		return err
	}
	if err := s.RefreshArtists(ctx, got.Artists); err != nil {
		return err
	}
	return s.RefreshGenres(ctx)
}

func (s *Store) AdoptFiles(ctx context.Context, pairs []Adoption) (Adopted, error) {
	albums, artists := map[string]bool{}, map[string]bool{}
	for start := 0; start < len(pairs); start += adoptBatch {
		batch := pairs[start:min(start+adoptBatch, len(pairs))]
		err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
			for _, p := range batch {
				ids, err := adopt(ctx, tx, p.Keep, p.From)
				if err != nil {
					return fmt.Errorf("adopting %s into %s: %w", p.From, p.Keep, err)
				}
				for _, id := range ids[:2] {
					albums[id] = true
				}
				for _, id := range ids[2:] {
					artists[id] = true
				}
			}
			return nil
		})
		if err != nil {
			return Adopted{}, err
		}
	}
	var out Adopted
	for id := range albums {
		if id != "" {
			out.Albums = append(out.Albums, id)
		}
	}
	for id := range artists {
		if id != "" {
			out.Artists = append(out.Artists, id)
		}
	}
	return out, nil
}

func adopt(ctx context.Context, tx *sqlx.Tx, keepID, fromID string) ([]string, error) {
	if keepID == fromID {
		return nil, fmt.Errorf("%w: a track cannot adopt itself", ErrConflict)
	}
	var keep, from model.Track
	if err := tx.GetContext(ctx, &keep, `SELECT * FROM tracks WHERE id = ?`, keepID); err != nil {
		return nil, notFound(err)
	}
	if err := tx.GetContext(ctx, &from, `SELECT * FROM tracks WHERE id = ?`, fromID); err != nil {
		return nil, notFound(err)
	}
	var trashed bool
	if err := tx.GetContext(ctx, &trashed, `SELECT EXISTS (SELECT 1 FROM tracks WHERE id = ? AND `+trashedCond+`)`, keepID); err != nil {
		return nil, err
	}
	switch {
	case !keep.Missing:
		return nil, fmt.Errorf("%w: only a missing track can adopt a file", ErrConflict)
	case trashed:
		return nil, fmt.Errorf("%w: a track in the trash cannot adopt a file", ErrConflict)
	case from.Missing:
		return nil, fmt.Errorf("%w: the adopted track's file is missing", ErrConflict)
	}
	artists, err := trackArtistIDs(ctx, tx, []string{keepID, fromID})
	if err != nil {
		return nil, err
	}
	touched := append([]string{keep.AlbumID, from.AlbumID}, artists...)

	steps := []struct {
		q    string
		args []any
	}{
		{`INSERT INTO annotations (user_id, item_type, item_id, starred_at, star_changed_at, rating, rating_changed_at, play_count, played_at)
			SELECT user_id, 'track', ?, starred_at, star_changed_at, rating, rating_changed_at, play_count, played_at FROM annotations
			WHERE item_type = 'track' AND item_id = ?
			ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET
				starred_at = CASE WHEN annotations.starred_at IS NULL THEN excluded.starred_at
					WHEN excluded.starred_at IS NULL THEN annotations.starred_at
					ELSE min(annotations.starred_at, excluded.starred_at) END,
				star_changed_at = max(annotations.star_changed_at, excluded.star_changed_at),
				rating = CASE WHEN annotations.rating = 0 THEN excluded.rating ELSE annotations.rating END,
				rating_changed_at = max(annotations.rating_changed_at, excluded.rating_changed_at),
				play_count = annotations.play_count + excluded.play_count,
				played_at = max(annotations.played_at, excluded.played_at)`, []any{keepID, fromID}},
		{`DELETE FROM annotations WHERE item_type = 'track' AND item_id = ?`, []any{fromID}},
		{`INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at)
			SELECT user_id, ?, position_ms, comment, created_at, updated_at FROM bookmarks WHERE track_id = ?
			ON CONFLICT (user_id, track_id) DO UPDATE SET
				position_ms = CASE WHEN excluded.updated_at > bookmarks.updated_at THEN excluded.position_ms ELSE bookmarks.position_ms END,
				comment = CASE WHEN excluded.updated_at > bookmarks.updated_at THEN excluded.comment ELSE bookmarks.comment END,
				created_at = min(bookmarks.created_at, excluded.created_at),
				updated_at = max(bookmarks.updated_at, excluded.updated_at)`, []any{keepID, fromID}},
		{`DELETE FROM bookmarks WHERE track_id = ?`, []any{fromID}},
		{`INSERT INTO bookmark_deletions (user_id, track_id, deleted_at)
			SELECT user_id, ?, deleted_at FROM bookmark_deletions WHERE track_id = ?
			ON CONFLICT (user_id, track_id) DO UPDATE SET deleted_at = max(bookmark_deletions.deleted_at, excluded.deleted_at)`, []any{keepID, fromID}},
		{`DELETE FROM bookmarks WHERE track_id = ? AND updated_at < (SELECT d.deleted_at FROM bookmark_deletions d
			WHERE d.user_id = bookmarks.user_id AND d.track_id = bookmarks.track_id)`, []any{keepID}},
		{`DELETE FROM bookmark_deletions WHERE track_id = ? AND EXISTS (SELECT 1 FROM bookmarks b
			WHERE b.user_id = bookmark_deletions.user_id AND b.track_id = bookmark_deletions.track_id)`, []any{keepID}},
		{`UPDATE play_history SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE track_skips SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE play_reports SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE playlist_tracks SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE scrobble_queue SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE edit_log SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE play_queues SET current_id = ? WHERE current_id = ?`, []any{keepID, fromID}},
		// Before fromID's row goes: its delete would cascade these.
		{`DELETE FROM track_artists WHERE track_id = ?`, []any{keepID}},
		{`UPDATE track_artists SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`DELETE FROM track_genres WHERE track_id = ?`, []any{keepID}},
		{`UPDATE track_genres SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`DELETE FROM track_segments WHERE track_id = ?`, []any{keepID}},
		{`UPDATE track_segments SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`DELETE FROM track_loudness WHERE track_id = ?`, []any{keepID}},
		{`UPDATE track_loudness SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
	}
	for _, st := range steps {
		if _, err := tx.ExecContext(ctx, st.q, st.args...); err != nil {
			return nil, err
		}
	}
	if err := replaceInJSON(ctx, tx, `SELECT user_id AS k1, '' AS k2, track_ids FROM play_queues WHERE instr(track_ids, ?) > 0`,
		`UPDATE play_queues SET track_ids = ? WHERE user_id = ?`, keepID, fromID, false); err != nil {
		return nil, err
	}
	for _, tb := range []mixTable{dailyMixes, weeklyMixes} {
		if err := replaceInJSON(ctx, tx, `SELECT user_id AS k1, `+tb.period+` AS k2, track_ids FROM `+tb.name+` WHERE instr(track_ids, ?) > 0`,
			`UPDATE `+tb.name+` SET track_ids = ? WHERE user_id = ? AND `+tb.period+` = ?`, keepID, fromID, true); err != nil {
			return nil, err
		}
	}

	// fromID goes first, so that (library_id, path) stays unique.
	if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, fromID); err != nil {
		return nil, err
	}
	t := from
	t.ID, t.CreatedAt, t.Missing, t.UpdatedAt = keepID, keep.CreatedAt, false, util.NowMs()
	if _, err := tx.NamedExecContext(ctx, trackUpsertSQL, &t); err != nil {
		return nil, fmt.Errorf("moving the file: %w", constraint(err, "track path"))
	}
	// trackUpsertSQL leaves the segment columns alone.
	if _, err := tx.ExecContext(ctx, `UPDATE tracks SET segment_count = ?, segments_sig = ? WHERE id = ?`,
		from.SegmentCount, from.SegmentsSig, keepID); err != nil {
		return nil, err
	}
	return touched, nil
}

func replaceInJSON(ctx context.Context, tx *sqlx.Tx, sel, upd, keepID, fromID string, dedupe bool) error {
	var rows []struct {
		K1       string `db:"k1"`
		K2       string `db:"k2"`
		TrackIDs string `db:"track_ids"`
	}
	if err := tx.SelectContext(ctx, &rows, sel, `"`+fromID+`"`); err != nil {
		return err
	}
	for _, r := range rows {
		var ids []string
		if err := json.Unmarshal([]byte(r.TrackIDs), &ids); err != nil {
			continue // not an id array: leave it alone
		}
		seen := map[string]bool{}
		out := ids[:0]
		for _, id := range ids {
			if id == fromID {
				id = keepID
			}
			if dedupe {
				if seen[id] {
					continue
				}
				seen[id] = true
			}
			out = append(out, id)
		}
		b, err := json.Marshal(out)
		if err != nil {
			return err
		}
		args := []any{string(b), r.K1}
		if r.K2 != "" {
			args = append(args, r.K2)
		}
		if _, err := tx.ExecContext(ctx, upd, args...); err != nil {
			return err
		}
	}
	return nil
}
