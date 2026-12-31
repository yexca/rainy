package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

type play struct {
	trackID        string
	at             int64
	client, origin string
	listened       float64
	key            string
}

func (s *Store) RecordPlay(ctx context.Context, userID, trackID string, at int64, client, origin string) error {
	if at <= 0 {
		at = util.NowMs()
	}
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		_, err := s.insertPlay(ctx, tx, userID, play{trackID: trackID, at: at, client: client, origin: origin})
		return err
	})
}

// reported is the start time as the player sent it, which stays the same when at is cut to the present.
func (s *Store) RecordPlayOnce(ctx context.Context, userID, trackID string, at, reported int64, client, origin string) (bool, error) {
	recorded := false
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var err error
		recorded, err = s.insertPlay(ctx, tx, userID, play{trackID: trackID, at: at, client: client, origin: origin,
			key: "at:" + trackID + ":" + strconv.FormatInt(reported, 10)})
		return err
	})
	return recorded, err
}

type ReportedPlay struct {
	Result   string
	TrackID  string
	PlayedAt int64
	New      bool
}

// The transaction holds the write lock from its start (db.Open), so a report sent twice at once
// is judged one after the other; the unique keys back this up.
func (s *Store) ReportPlay(ctx context.Context, userID, client string, p model.PlayReport) (ReportedPlay, error) {
	var out ReportedPlay
	program := s.programCond(ctx, "t.")
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		key := "id:" + p.ID
		res, err := tx.ExecContext(ctx, `UPDATE play_history SET listened = MAX(listened, ?)
			WHERE user_id = ? AND report_key = ? AND report_key != ''`, p.Listened, userID, key)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n > 0 {
			out.Result = model.PlayResultPlayed
			return err
		}

		now := util.NowMs()
		var r struct {
			TrackID   string  `db:"track_id"`
			StartedAt int64   `db:"started_at"`
			Listened  float64 `db:"listened"`
			Result    string  `db:"result"`
		}
		var t struct {
			Duration float64 `db:"duration"`
			Program  bool    `db:"program"`
		}
		track := func(id string) error {
			return notFound(tx.GetContext(ctx, &t, `SELECT t.duration, `+program+` AS program FROM `+TracksFrom(ctx)+` t WHERE t.id = ?`, id))
		}
		err = notFound(tx.GetContext(ctx, &r, `UPDATE play_reports SET listened = MAX(listened, ?), updated_at = ?
			WHERE user_id = ? AND id = ? RETURNING track_id, started_at, listened, result`, p.Listened, now, userID, p.ID))
		if errors.Is(err, ErrNotFound) {
			if err := track(p.TrackID); err != nil {
				return err
			}
			r.TrackID, r.StartedAt, r.Listened, r.Result = p.TrackID, p.StartedAt, p.Listened, model.PlayResultNone
			_, err = tx.ExecContext(ctx, `INSERT INTO play_reports (user_id, id, track_id, started_at, listened, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, userID, p.ID, r.TrackID, r.StartedAt, r.Listened, now)
		} else if err == nil && r.Result == model.PlayResultNone {
			err = track(r.TrackID)
		}
		if err != nil {
			return err
		}
		out.Result = r.Result
		if r.Result != model.PlayResultNone {
			return nil
		}

		out.Result = model.PlayResult(t.Duration, r.Listened, p.End, t.Program)
		switch out.Result {
		case model.PlayResultPlayed:
			if _, err := s.insertPlay(ctx, tx, userID, play{trackID: r.TrackID, at: r.StartedAt, client: client,
				origin: p.Origin, listened: r.Listened, key: key}); err != nil {
				return err
			}
			out.TrackID, out.PlayedAt, out.New = r.TrackID, r.StartedAt, true
			_, err = tx.ExecContext(ctx, `DELETE FROM play_reports WHERE user_id = ? AND id = ?`, userID, p.ID)
		case model.PlayResultSkipped:
			if _, err := tx.ExecContext(ctx, `UPDATE play_reports SET result = 'skipped' WHERE user_id = ? AND id = ?`, userID, p.ID); err != nil {
				return err
			}
			err = insertSkip(ctx, tx, userID, r.TrackID, r.StartedAt, now)
		}
		return err
	})
	if err != nil {
		return ReportedPlay{}, err
	}
	return out, nil
}

// False when a play with the same key is there already.
func (s *Store) insertPlay(ctx context.Context, tx *sqlx.Tx, userID string, p play) (bool, error) {
	var t struct {
		Title         string  `db:"title"`
		Artist        string  `db:"artist"`
		Album         string  `db:"album"`
		AlbumArtist   string  `db:"album_artist"`
		AlbumID       string  `db:"album_id"`
		ArtistID      string  `db:"artist_id"`
		AlbumArtistID string  `db:"album_artist_id"`
		Duration      float64 `db:"duration"`
	}
	if err := tx.GetContext(ctx, &t, `SELECT title, artist, album, album_artist, album_id, artist_id, album_artist_id, duration
		FROM `+TracksFrom(ctx)+` WHERE id = ?`, p.trackID); err != nil {
		return false, notFound(err)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO play_history (user_id, track_id, played_at, client, origin, listened, report_key,
			title, artist, album, album_artist, artist_id, album_id, duration)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, report_key) WHERE report_key != '' DO NOTHING`,
		userID, p.trackID, p.at, p.client, p.origin, p.listened, p.key, t.Title, t.Artist, t.Album, t.AlbumArtist, t.ArtistID, t.AlbumID, t.Duration)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	artists, err := trackArtistIDs(ctx, tx, []string{p.trackID})
	if err != nil {
		return false, err
	}
	items := [][2]string{{"track", p.trackID}, {"album", t.AlbumID}}
	for _, id := range artists {
		items = append(items, [2]string{"artist", id})
	}
	for _, it := range items {
		if it[1] == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO annotations (user_id, item_type, item_id, play_count, played_at)
			VALUES (?, ?, ?, 1, ?)
			ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET play_count = annotations.play_count + 1,
				played_at = MAX(annotations.played_at, excluded.played_at)`, userID, it[0], it[1], p.at); err != nil {
			return false, err
		}
	}
	return true, nil
}
