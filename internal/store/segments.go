package store

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

func (s *Store) ListSegments(ctx context.Context, trackID string) ([]model.Segment, error) {
	segs := []model.Segment{}
	if err := s.db.R.SelectContext(ctx, &segs, `SELECT position, start_ms, end_ms, title, artist
		FROM track_segments WHERE track_id = ? ORDER BY position`, trackID); err != nil {
		return nil, err
	}
	for i := range segs {
		segs[i].Instrumental = util.IsInstrumentalTitle(segs[i].Title)
	}
	return segs, nil
}

func (s *Store) SetSegments(ctx context.Context, trackID, sig string, segs []model.Segment) error {
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var old []model.Segment
		if err := tx.SelectContext(ctx, &old, `SELECT position, start_ms, end_ms, title, artist
			FROM track_segments WHERE track_id = ? ORDER BY position`, trackID); err != nil {
			return err
		}
		changed := len(old) != len(segs)
		for i := range segs {
			segs[i].Position = i + 1
			if !changed && old[i] != segs[i] {
				changed = true
			}
		}
		if !changed {
			_, err := tx.ExecContext(ctx, `UPDATE tracks SET segments_sig = ? WHERE id = ?`, sig, trackID)
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM track_segments WHERE track_id = ?`, trackID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE tracks SET segments_sig = ?, segment_count = ?, updated_at = ? WHERE id = ?`,
			sig, len(segs), util.NowMs(), trackID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		for _, sg := range segs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO track_segments (track_id, position, start_ms, end_ms, title, artist)
				VALUES (?, ?, ?, ?, ?, ?)`, trackID, sg.Position, sg.StartMs, sg.EndMs, sg.Title, sg.Artist); err != nil {
				return fmt.Errorf("saving segment %d: %w", sg.Position, err)
			}
		}
		return nil
	})
}
