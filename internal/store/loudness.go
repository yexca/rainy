package store

import (
	"context"

	"rainy/internal/model"
)

// TrackLoudness returns the stored loudness of a track's file version (ErrNotFound when that
// version was not measured). It does not check the library scope: callers read the track first.
func (s *Store) TrackLoudness(ctx context.Context, trackID string, size, mtime int64) (model.Loudness, error) {
	var l model.Loudness
	err := s.db.R.GetContext(ctx, &l, `SELECT gain, peak FROM track_loudness WHERE track_id = ? AND size = ? AND mtime = ?`,
		trackID, size, mtime)
	return l, notFound(err)
}

// SetTrackLoudness stores the loudness of a track's file version, replacing that of another
// version. Unknown tracks are ignored.
func (s *Store) SetTrackLoudness(ctx context.Context, trackID string, size, mtime int64, l model.Loudness) error {
	_, err := s.db.W.ExecContext(ctx, `INSERT INTO track_loudness (track_id, size, mtime, gain, peak)
		SELECT id, ?, ?, ?, ? FROM tracks WHERE id = ?
		ON CONFLICT (track_id) DO UPDATE SET size = excluded.size, mtime = excluded.mtime,
			gain = excluded.gain, peak = excluded.peak`, size, mtime, l.Gain, l.Peak, trackID)
	return err
}
