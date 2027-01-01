package store

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

type annotationQuerier interface {
	SelectContext(context.Context, any, string, ...any) error
}

func annotationTable(ctx context.Context, itemType string) string {
	switch itemType {
	case "track":
		return TracksFrom(ctx)
	case "album":
		return AlbumsFrom(ctx)
	case "artist":
		return ArtistsFrom(ctx)
	default:
		return ""
	}
}

func existingAnnotationIDs(ctx context.Context, q annotationQuerier, itemType string, ids []string) (map[string]struct{}, error) {
	table := annotationTable(ctx, itemType)
	if table == "" || len(ids) == 0 {
		return map[string]struct{}{}, nil
	}
	valid := make(map[string]struct{}, len(ids))
	for _, chunk := range chunks(ids) {
		var got []string
		if err := q.SelectContext(ctx, &got, `SELECT id FROM `+table+` WHERE id IN (`+placeholders(len(chunk))+`)`, anys(chunk)...); err != nil {
			return nil, err
		}
		for _, id := range got {
			valid[id] = struct{}{}
		}
	}
	return valid, nil
}

func annotationOutdated(ctx context.Context, tx *sqlx.Tx, changedColumn, userID, itemType string, ids []string, at, now int64) error {
	for _, chunk := range chunks(ids) {
		var later bool
		if err := tx.GetContext(ctx, &later, `SELECT EXISTS (SELECT 1 FROM annotations WHERE MIN(`+changedColumn+`, ?) > ?
			AND user_id = ? AND item_type = ? AND item_id IN (`+placeholders(len(chunk))+`))`,
			append([]any{now, at, userID, itemType}, anys(chunk)...)...); err != nil {
			return err
		}
		if later {
			return ErrOutdated
		}
	}
	return nil
}

func (s *Store) SetStarred(ctx context.Context, userID, itemType string, ids []string, starred bool) error {
	return s.SetStarredAgo(ctx, userID, itemType, ids, starred, 0)
}

func (s *Store) SetStarredAgo(ctx context.Context, userID, itemType string, ids []string, starred bool, ageMs int64) error {
	if err := validItemType(itemType); err != nil {
		return err
	}
	ids = dedupe(ids)
	if len(ids) == 0 {
		return nil
	}
	now := util.NowMs()
	at := changedAt(now, ageMs)
	var starredAt *int64
	if starred {
		starredAt = &at
	}
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		valid, err := existingAnnotationIDs(ctx, tx, itemType, ids)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, ok := valid[id]; !ok {
				return fmt.Errorf("%w: %s %s", ErrNotFound, itemType, id)
			}
		}
		if err := annotationOutdated(ctx, tx, "star_changed_at", userID, itemType, ids, at, now); err != nil {
			return err
		}
		stmt, err := tx.PreparexContext(ctx, `INSERT INTO annotations (user_id, item_type, item_id, starred_at, star_changed_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET starred_at =
				CASE WHEN excluded.starred_at IS NULL THEN NULL ELSE COALESCE(annotations.starred_at, excluded.starred_at) END,
				star_changed_at = excluded.star_changed_at`)
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Close() }()
		for _, id := range ids {
			if _, err := stmt.ExecContext(ctx, userID, itemType, id, starredAt, at); err != nil {
				return fmt.Errorf("starring %s %s: %w", itemType, id, err)
			}
		}
		return nil
	})
}

func (s *Store) SetRating(ctx context.Context, userID, itemType, id string, rating int) error {
	return s.SetRatingAgo(ctx, userID, itemType, id, rating, 0)
}

func (s *Store) SetRatingAgo(ctx context.Context, userID, itemType, id string, rating int, ageMs int64) error {
	if err := validItemType(itemType); err != nil {
		return err
	}
	if rating < 0 || rating > 5 {
		return fmt.Errorf("%w: rating %d (want 0-5)", ErrInvalid, rating)
	}
	now := util.NowMs()
	at := changedAt(now, ageMs)
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		valid, err := existingAnnotationIDs(ctx, tx, itemType, []string{id})
		if err != nil {
			return err
		}
		if _, ok := valid[id]; !ok {
			return fmt.Errorf("%w: %s %s", ErrNotFound, itemType, id)
		}
		if err := annotationOutdated(ctx, tx, "rating_changed_at", userID, itemType, []string{id}, at, now); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO annotations (user_id, item_type, item_id, rating, rating_changed_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET rating = excluded.rating, rating_changed_at = excluded.rating_changed_at`,
			userID, itemType, id, rating, at)
		return err
	})
}

func (s *Store) RecentlyPlayedTracks(ctx context.Context, userID string, limit int) ([]model.Track, error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []string
	err := s.db.R.SelectContext(ctx, &ids, `SELECT ph.track_id FROM play_history ph
		JOIN `+TracksFrom(ctx)+` t ON t.id = ph.track_id AND t.missing = 0
		WHERE ph.user_id = ?
		GROUP BY ph.track_id
		ORDER BY MAX(ph.played_at) DESC, MAX(ph.id) DESC
		LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	return s.GetTracks(ctx, ids, userID)
}
