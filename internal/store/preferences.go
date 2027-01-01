package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// PreferencesPatch changes the preferences that are not nil.
type PreferencesPatch struct {
	SkipLongTracks    *bool
	LongTrackMinutes  *int
	SkipInstrumentals *bool
}

func (s *Store) GetPreferences(ctx context.Context, userID string) (model.Preferences, error) {
	return getPreferences(ctx, s.db.R, userID)
}

func getPreferences(ctx context.Context, q sqlx.QueryerContext, userID string) (model.Preferences, error) {
	var p model.Preferences
	err := sqlx.GetContext(ctx, q, &p, `SELECT skip_long_tracks, long_track_minutes, skip_instrumentals, updated_at
		FROM user_preferences WHERE user_id = ?`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return model.DefaultPreferences(), nil
	}
	if err != nil {
		return p, fmt.Errorf("getting preferences: %w", err)
	}
	return p, nil
}

func (s *Store) UpdatePreferences(ctx context.Context, userID string, patch PreferencesPatch) (model.Preferences, error) {
	var p model.Preferences
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var err error
		if p, err = getPreferences(ctx, tx, userID); err != nil {
			return err
		}
		if patch.SkipLongTracks != nil {
			p.SkipLongTracks = *patch.SkipLongTracks
		}
		if patch.LongTrackMinutes != nil {
			p.LongTrackMinutes = *patch.LongTrackMinutes
		}
		if patch.SkipInstrumentals != nil {
			p.SkipInstrumentals = *patch.SkipInstrumentals
		}
		p.UpdatedAt = util.NowMs()
		_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO user_preferences
			(user_id, skip_long_tracks, long_track_minutes, skip_instrumentals, updated_at) VALUES (?, ?, ?, ?, ?)`,
			userID, p.SkipLongTracks, p.LongTrackMinutes, p.SkipInstrumentals, p.UpdatedAt)
		return err
	})
	if err != nil {
		return p, fmt.Errorf("updating preferences: %w", err)
	}
	return p, nil
}
