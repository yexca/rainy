package store

import (
	"context"
	"fmt"
	"maps"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// AlbumDiscArt returns the disc art of an album, by disc number (never nil).
func (s *Store) AlbumDiscArt(ctx context.Context, albumID string) ([]model.DiscArt, error) {
	out := []model.DiscArt{}
	if err := s.db.R.SelectContext(ctx, &out, `SELECT disc, path FROM album_discs WHERE album_id = ? ORDER BY disc`, albumID); err != nil {
		return nil, fmt.Errorf("loading disc art: %w", err)
	}
	return out, nil
}

// ListDiscArt returns the disc art of every album: album id → disc number → absolute path.
func (s *Store) ListDiscArt(ctx context.Context) (map[string]map[int]string, error) {
	var rows []struct {
		AlbumID string `db:"album_id"`
		model.DiscArt
	}
	if err := s.db.R.SelectContext(ctx, &rows, `SELECT album_id, disc, path FROM album_discs`); err != nil {
		return nil, fmt.Errorf("loading disc art: %w", err)
	}
	out := map[string]map[int]string{}
	for _, r := range rows {
		if out[r.AlbumID] == nil {
			out[r.AlbumID] = map[int]string{}
		}
		out[r.AlbumID][r.Disc] = r.Path
	}
	return out, nil
}

// SetAlbumDiscArt replaces an album's disc art (disc number → absolute path; empty for none)
// and bumps updated_at (and the album artist's) when it changed, like SetAlbumCoverPath.
func (s *Store) SetAlbumDiscArt(ctx context.Context, albumID string, art map[int]string) error {
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var artistID string
		if err := tx.GetContext(ctx, &artistID, `SELECT album_artist_id FROM albums WHERE id = ?`, albumID); err != nil {
			return notFound(err)
		}
		var rows []model.DiscArt
		if err := tx.SelectContext(ctx, &rows, `SELECT disc, path FROM album_discs WHERE album_id = ?`, albumID); err != nil {
			return err
		}
		cur := make(map[int]string, len(rows))
		for _, r := range rows {
			cur[r.Disc] = r.Path
		}
		if maps.Equal(cur, art) {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM album_discs WHERE album_id = ?`, albumID); err != nil {
			return err
		}
		for disc, p := range art {
			if _, err := tx.ExecContext(ctx, `INSERT INTO album_discs (album_id, disc, path) VALUES (?, ?, ?)`, albumID, disc, p); err != nil {
				return fmt.Errorf("saving disc art: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE albums SET updated_at = `+bumpVersion+` WHERE id = ?`, now, now, albumID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE artists SET updated_at = `+bumpVersion+` WHERE id = ?`, now, now, artistID)
		return err
	})
}
