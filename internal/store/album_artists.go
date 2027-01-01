package store

import (
	"context"
	"fmt"
	"sort"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

type AlbumArtistChange struct {
	TrackID, AlbumArtist, AlbumArtistID, AlbumID string
	AlbumArtists                                 []model.ArtistRef
}

func (s *Store) SetAlbumArtists(ctx context.Context, changes []AlbumArtistChange) error {
	if len(changes) == 0 {
		return nil
	}
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		aliases, err := loadAliasMap(ctx, tx)
		if err != nil {
			return err
		}
		targets := map[string]map[string]bool{}
		for _, c := range changes {
			var t model.Track
			if err := tx.GetContext(ctx, &t, `SELECT album_id, `+trackSearchCols+` FROM tracks WHERE id = ?`, c.TrackID); err != nil {
				return notFound(err)
			}
			t.AlbumArtist = c.AlbumArtist
			text, readings := trackSearch(&t)
			if _, err := tx.ExecContext(ctx, `UPDATE tracks SET album_artist = ?, album_artist_id = ?, album_id = ?, search_text = ?, search_readings = ?,
				updated_at = `+bumpVersion+` WHERE id = ?`, c.AlbumArtist, c.AlbumArtistID, c.AlbumID, text, readings, now, now, c.TrackID); err != nil {
				return fmt.Errorf("setting album artist of %s: %w", c.TrackID, err)
			}
			if err := writeTrackArtists(ctx, tx, c.TrackID, RoleAlbumArtist, normalizeArtists(c.AlbumArtists, c.AlbumArtistID, c.AlbumArtist, aliases)); err != nil {
				return err
			}
			if t.AlbumID != c.AlbumID {
				if targets[t.AlbumID] == nil {
					targets[t.AlbumID] = map[string]bool{}
				}
				targets[t.AlbumID][c.AlbumID] = true
			}
		}

		sources := map[string][]string{}
		for old, news := range targets {
			var live bool
			if err := tx.GetContext(ctx, &live, `SELECT EXISTS (SELECT 1 FROM tracks WHERE album_id = ? AND missing = 0)`, old); err != nil {
				return err
			}
			if live {
				continue
			}
			for n := range news {
				sources[n] = append(sources[n], old)
			}
		}
		var gone []string
		for _, n := range sortedKeys(sources) {
			olds := sources[n]
			sort.Strings(olds)
			gone = append(gone, olds...)
			for _, chunk := range chunks(olds) {
				args := append([]any{n}, anys(chunk)...)
				if _, err := tx.ExecContext(ctx, `INSERT INTO annotations (user_id, item_type, item_id, starred_at, star_changed_at, rating, rating_changed_at, play_count, played_at)
				SELECT user_id, 'album', ?, MIN(starred_at), MAX(star_changed_at), MAX(rating), MAX(rating_changed_at), SUM(play_count), MAX(played_at)
				FROM annotations WHERE item_type = 'album' AND item_id IN (`+placeholders(len(chunk))+`) GROUP BY user_id
				ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET
					starred_at = CASE WHEN annotations.starred_at IS NULL THEN excluded.starred_at
						WHEN excluded.starred_at IS NULL THEN annotations.starred_at
						ELSE MIN(annotations.starred_at, excluded.starred_at) END,
					star_changed_at = MAX(annotations.star_changed_at, excluded.star_changed_at),
					rating = MAX(annotations.rating, excluded.rating),
					rating_changed_at = MAX(annotations.rating_changed_at, excluded.rating_changed_at),
					play_count = annotations.play_count + excluded.play_count,
					played_at = MAX(annotations.played_at, excluded.played_at)`, args...); err != nil {
					return fmt.Errorf("carrying album annotations: %w", err)
				}
			}
		}
		for _, chunk := range chunks(dedupe(gone)) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM annotations WHERE item_type = 'album' AND item_id IN (`+placeholders(len(chunk))+`)`,
				anys(chunk)...); err != nil {
				return err
			}
		}
		return nil
	})
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
