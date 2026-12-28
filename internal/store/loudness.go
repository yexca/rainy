package store

import (
	"context"

	"rainy/internal/model"
)

// TrackLoudness returns the stored loudness of a track's file version (ErrNotFound when that
// version was not measured). Its Sound is zero in a row of a version of Rainy that did not
// measure it. It does not check the library scope: callers read the track first.
func (s *Store) TrackLoudness(ctx context.Context, trackID string, size, mtime int64) (model.Loudness, error) {
	var l model.Loudness
	err := s.db.R.GetContext(ctx, &l, `SELECT gain, peak, sound_start AS "sound.start", sound_rise AS "sound.rise",
		sound_fall AS "sound.fall", sound_end AS "sound.end" FROM track_loudness WHERE track_id = ? AND size = ? AND mtime = ?`,
		trackID, size, mtime)
	return l, notFound(err)
}

// SetTrackLoudness stores the loudness of a track's file version, replacing that of another
// version. Unknown tracks are ignored.
func (s *Store) SetTrackLoudness(ctx context.Context, trackID string, size, mtime int64, l model.Loudness) error {
	_, err := s.db.W.ExecContext(ctx, `INSERT INTO track_loudness (track_id, size, mtime, gain, peak, sound_start, sound_rise, sound_fall, sound_end)
		SELECT id, ?, ?, ?, ?, ?, ?, ?, ? FROM tracks WHERE id = ?
		ON CONFLICT (track_id) DO UPDATE SET size = excluded.size, mtime = excluded.mtime,
			gain = excluded.gain, peak = excluded.peak, sound_start = excluded.sound_start, sound_rise = excluded.sound_rise,
			sound_fall = excluded.sound_fall, sound_end = excluded.sound_end`,
		size, mtime, l.Gain, l.Peak, l.Sound.Start, l.Sound.Rise, l.Sound.Fall, l.Sound.End, trackID)
	return err
}
