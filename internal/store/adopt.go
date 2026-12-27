package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// Adoption pairs a missing track that keeps its id (Keep) with the live track whose file it
// takes over (From).
type Adoption struct {
	Keep string
	From string
}

// Adopted lists what AdoptFiles changed: the old and new album and artist ids of the tracks.
type Adopted struct {
	Albums  []string
	Artists []string
}

// adoptBatch is the number of adoptions per transaction.
const adoptBatch = 200

// trashedCond holds for tracks rows referenced by a trash entry.
const trashedCond = `id IN (SELECT track_id FROM trash WHERE track_id != '')`

// AdoptFile makes the missing track keepID take over the file of the live track fromID
// (docs/architecture/contract.md §5.4): fromID's user data is merged into keepID, keepID
// gets fromID's library, path and tags, and fromID is deleted, so the song keeps the id that
// existed first. Album, artist and genre aggregates are refreshed (covers are the scanner's).
// An unknown id yields ErrNotFound; a keepID that is live or in the trash, a fromID that is
// missing, or the same id twice yields ErrConflict.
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

// AdoptFiles applies AdoptFile to every pair, a batch per transaction, without refreshing
// aggregates; it returns the album and artist ids to refresh. A failed pair stops at its
// batch (earlier batches stay applied).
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

// adopt merges one pair and returns the old and new album ids followed by the old and new
// artist and album-artist ids.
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

	// Per-user state. Annotations: the earliest star, keep's rating unless it has none, the
	// plays added up, the latest play.
	steps := []struct {
		q    string
		args []any
	}{
		{`INSERT INTO annotations (user_id, item_type, item_id, starred_at, rating, play_count, played_at)
			SELECT user_id, 'track', ?, starred_at, rating, play_count, played_at FROM annotations
			WHERE item_type = 'track' AND item_id = ?
			ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET
				starred_at = CASE WHEN annotations.starred_at IS NULL THEN excluded.starred_at
					WHEN excluded.starred_at IS NULL THEN annotations.starred_at
					ELSE min(annotations.starred_at, excluded.starred_at) END,
				rating = CASE WHEN annotations.rating = 0 THEN excluded.rating ELSE annotations.rating END,
				play_count = annotations.play_count + excluded.play_count,
				played_at = max(annotations.played_at, excluded.played_at)`, []any{keepID, fromID}},
		{`DELETE FROM annotations WHERE item_type = 'track' AND item_id = ?`, []any{fromID}},
		// Bookmarks: the one updated last wins.
		{`INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at)
			SELECT user_id, ?, position_ms, comment, created_at, updated_at FROM bookmarks WHERE track_id = ?
			ON CONFLICT (user_id, track_id) DO UPDATE SET
				position_ms = CASE WHEN excluded.updated_at > bookmarks.updated_at THEN excluded.position_ms ELSE bookmarks.position_ms END,
				comment = CASE WHEN excluded.updated_at > bookmarks.updated_at THEN excluded.comment ELSE bookmarks.comment END,
				created_at = min(bookmarks.created_at, excluded.created_at),
				updated_at = max(bookmarks.updated_at, excluded.updated_at)`, []any{keepID, fromID}},
		{`DELETE FROM bookmarks WHERE track_id = ?`, []any{fromID}},
		{`UPDATE play_history SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE track_skips SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE playlist_tracks SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE scrobble_queue SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE edit_log SET track_id = ? WHERE track_id = ?`, []any{keepID, fromID}},
		{`UPDATE play_queues SET current_id = ? WHERE current_id = ?`, []any{keepID, fromID}},
		// Genres and artists follow the file's tags, segments its cue sheet, loudness its audio (all
		// before fromID's row goes, whose delete would cascade them).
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

	// The file: delete fromID first so (library_id, path) stays unique, then give keepID its
	// columns (created_at stays keepID's: the id that existed first).
	if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, fromID); err != nil {
		return nil, err
	}
	t := from
	t.ID, t.CreatedAt, t.Missing, t.UpdatedAt = keepID, keep.CreatedAt, false, util.NowMs()
	if _, err := tx.NamedExecContext(ctx, trackUpsertSQL, &t); err != nil {
		return nil, fmt.Errorf("moving the file: %w", constraint(err, "track path"))
	}
	// The upsert leaves the segment columns alone; they describe the file too.
	if _, err := tx.ExecContext(ctx, `UPDATE tracks SET segment_count = ?, segments_sig = ? WHERE id = ?`,
		from.SegmentCount, from.SegmentsSig, keepID); err != nil {
		return nil, err
	}
	return touched, nil
}

// replaceInJSON replaces fromID by keepID in the JSON id arrays the selected rows hold
// (selected as k1, k2, track_ids; the update takes the new array then k1 and, when the
// query has a third placeholder, k2). With dedupe a repeated id keeps its first position.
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
