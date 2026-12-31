package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

const BookmarkDeletionKeep = 180 * 24 * time.Hour

// changedAt is when a change made ageMs ago happened. 0 stays free for "never".
func changedAt(now, ageMs int64) int64 {
	return max(now-max(ageMs, 0), 1)
}

func (s *Store) ListBookmarks(ctx context.Context, userID string) ([]model.Bookmark, error) {
	bms := []model.Bookmark{}
	err := s.db.R.SelectContext(ctx, &bms, `SELECT track_id, position_ms, comment, created_at, updated_at
		FROM bookmarks WHERE user_id = ? ORDER BY updated_at DESC, track_id`, userID)
	return bms, err
}

// ReadableBookmarks are those of tracks within the caller's library scope, the latest first.
func (s *Store) ReadableBookmarks(ctx context.Context, userID string) ([]model.Bookmark, error) {
	bms := []model.Bookmark{}
	err := s.db.R.SelectContext(ctx, &bms, `SELECT b.track_id, b.position_ms, b.comment, b.created_at, b.updated_at
		FROM bookmarks b JOIN `+TracksFrom(ctx)+` t ON t.id = b.track_id
		WHERE b.user_id = ? ORDER BY b.updated_at DESC, b.track_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing bookmarks: %w", err)
	}
	return bms, nil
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

func (s *Store) UpsertBookmark(ctx context.Context, userID string, b *model.Bookmark) error {
	now := util.NowMs()
	if b.CreatedAt == 0 {
		b.CreatedAt = now
	}
	b.UpdatedAt = now
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id, track_id) DO UPDATE SET position_ms = excluded.position_ms, comment = excluded.comment,
				updated_at = excluded.updated_at`, userID, b.TrackID, b.PositionMs, b.Comment, b.CreatedAt, b.UpdatedAt); err != nil {
			return err
		}
		return forgetBookmarkDeletion(ctx, tx, userID, b.TrackID)
	})
}

func (s *Store) SetBookmarkPosition(ctx context.Context, userID, trackID string, positionMs, ageMs int64) (*model.Bookmark, error) {
	now := util.NowMs()
	at := changedAt(now, ageMs)
	var b model.Bookmark
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		if err := bookmarkOutdated(ctx, tx, userID, trackID, at, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at)
			VALUES (?, ?, ?, '', ?, ?)
			ON CONFLICT (user_id, track_id) DO UPDATE SET position_ms = excluded.position_ms, updated_at = excluded.updated_at`,
			userID, trackID, positionMs, at, at); err != nil {
			return err
		}
		if err := forgetBookmarkDeletion(ctx, tx, userID, trackID); err != nil {
			return err
		}
		return tx.GetContext(ctx, &b, `SELECT track_id, position_ms, comment, created_at, updated_at
			FROM bookmarks WHERE user_id = ? AND track_id = ?`, userID, trackID)
	})
	if err != nil {
		return nil, fmt.Errorf("saving bookmark: %w", err)
	}
	return &b, nil
}

func (s *Store) DeleteBookmark(ctx context.Context, userID, trackID string, ageMs int64) error {
	now := util.NowMs()
	at := changedAt(now, ageMs)
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		if err := bookmarkOutdated(ctx, tx, userID, trackID, at, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM bookmarks WHERE user_id = ? AND track_id = ?`, userID, trackID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bookmark_deletions (user_id, track_id, deleted_at)
			SELECT ?, id, ? FROM tracks WHERE id = ?
			ON CONFLICT (user_id, track_id) DO UPDATE SET deleted_at = excluded.deleted_at`, userID, at, trackID); err != nil {
			return err
		}
		return pruneBookmarkDeletions(ctx, tx, now)
	})
	if err != nil {
		return fmt.Errorf("deleting bookmark: %w", err)
	}
	return nil
}

// A stored time in the future (the clock was set back since) counts as now, so it cannot refuse every later change.
func bookmarkOutdated(ctx context.Context, tx *sqlx.Tx, userID, trackID string, at, now int64) error {
	var last int64
	err := tx.GetContext(ctx, &last, `SELECT updated_at FROM bookmarks WHERE user_id = ? AND track_id = ?
		UNION ALL SELECT deleted_at FROM bookmark_deletions WHERE user_id = ? AND track_id = ?
		ORDER BY 1 DESC LIMIT 1`, userID, trackID, userID, trackID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if at < min(last, now) {
		return ErrOutdated
	}
	return nil
}

func forgetBookmarkDeletion(ctx context.Context, tx *sqlx.Tx, userID, trackID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM bookmark_deletions WHERE user_id = ? AND track_id = ?`, userID, trackID)
	return err
}

func (s *Store) PruneBookmarkDeletions(ctx context.Context) error {
	return pruneBookmarkDeletions(ctx, s.db.W, util.NowMs())
}

func pruneBookmarkDeletions(ctx context.Context, x sqlx.ExecerContext, now int64) error {
	_, err := x.ExecContext(ctx, `DELETE FROM bookmark_deletions WHERE deleted_at < ?`, now-BookmarkDeletionKeep.Milliseconds())
	return err
}
