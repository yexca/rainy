package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"rainy/internal/util"
)

const SkipKeep = 180 * 24 * time.Hour

type Skip struct {
	TrackID   string `db:"track_id"`
	SkippedAt int64  `db:"skipped_at"`
}

func (s *Store) RecordSkip(ctx context.Context, userID, trackID string, at int64) error {
	now := util.NowMs()
	if at <= 0 {
		at = now
	}
	program := s.programCond(ctx, "t.")
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var episode bool
		if err := tx.GetContext(ctx, &episode, `SELECT `+program+` FROM `+TracksFrom(ctx)+` t WHERE t.id = ?`, trackID); err != nil {
			return notFound(err)
		}
		if episode {
			return nil
		}
		return insertSkip(ctx, tx, userID, trackID, at, now)
	})
}

func insertSkip(ctx context.Context, tx *sqlx.Tx, userID, trackID string, at, now int64) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO track_skips (user_id, track_id, skipped_at) VALUES (?, ?, ?)`,
		userID, trackID, at); err != nil {
		return err
	}
	return pruneSkips(ctx, tx, now)
}

func (s *Store) PruneSkips(ctx context.Context) error {
	return pruneSkips(ctx, s.db.W, util.NowMs())
}

func pruneSkips(ctx context.Context, x sqlx.ExecerContext, now int64) error {
	before := now - SkipKeep.Milliseconds()
	if _, err := x.ExecContext(ctx, `DELETE FROM track_skips WHERE skipped_at < ?`, before); err != nil {
		return err
	}
	_, err := x.ExecContext(ctx, `DELETE FROM play_reports WHERE updated_at < ?`, before)
	return err
}

func (s *Store) SkipsSincePlayed(ctx context.Context, userID string, since int64) ([]Skip, error) {
	var out []Skip
	err := s.db.R.SelectContext(ctx, &out, `SELECT sk.track_id, sk.skipped_at FROM track_skips sk
		LEFT JOIN annotations an ON an.user_id = sk.user_id AND an.item_type = 'track' AND an.item_id = sk.track_id
		WHERE sk.user_id = ? AND sk.skipped_at >= ? AND sk.skipped_at > COALESCE(an.played_at, 0)`, userID, since)
	if err != nil {
		return nil, fmt.Errorf("skips: %w", err)
	}
	return out, nil
}
