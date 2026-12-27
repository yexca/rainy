package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"rainy/internal/util"
)

// SkipKeep is how long skips are kept: RecordSkip and PruneSkips delete older ones.
const SkipKeep = 180 * 24 * time.Hour

// Skip is a song the user moved on from early (table track_skips).
type Skip struct {
	TrackID   string `db:"track_id"`
	SkippedAt int64  `db:"skipped_at"`
}

// RecordSkip registers that the user moved on early from a track at `at` (unix ms, 0 = now),
// and deletes the skips older than SkipKeep. A skip is no play: it changes no play count,
// history or report. Program episodes are not recorded, and unknown tracks yield ErrNotFound.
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO track_skips (user_id, track_id, skipped_at) VALUES (?, ?, ?)`,
			userID, trackID, at); err != nil {
			return err
		}
		return pruneSkips(ctx, tx, now)
	})
}

// PruneSkips deletes the skips older than SkipKeep, of every user.
func (s *Store) PruneSkips(ctx context.Context) error {
	return pruneSkips(ctx, s.db.W, util.NowMs())
}

func pruneSkips(ctx context.Context, x sqlx.ExecerContext, now int64) error {
	_, err := x.ExecContext(ctx, `DELETE FROM track_skips WHERE skipped_at < ?`, now-SkipKeep.Milliseconds())
	return err
}

// SkipsSincePlayed returns the user's skips since `since` (unix ms) that no later play of the
// same track makes up for, in no particular order.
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
