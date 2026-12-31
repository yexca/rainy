package store

import (
	"context"
	"database/sql/driver"
	"fmt"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"
	"modernc.org/sqlite"

	"rainy/internal/model"
	"rainy/internal/util"
)

// Only for queries, never an index or a trigger: other SQLite tools lack the function.
const readingsFunc = "rainy_reads"

func init() {
	sqlite.MustRegisterDeterministicScalarFunction(readingsFunc, 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		readings, okReadings := args[0].(string)
		token, okToken := args[1].(string)
		if !okReadings || !okToken {
			return nil, fmt.Errorf("%s: want (text, text)", readingsFunc)
		}
		if util.MatchReadings(readings, token) {
			return int64(1), nil
		}
		return int64(0), nil
	})
}

func searchColumns(names []string, sorts ...string) (text, readings string) {
	for _, s := range sorts {
		if !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	return util.NormalizeSearch(names...), util.Readings(names...)
}

func trackSearch(t *model.Track) (text, readings string) {
	return searchColumns([]string{t.Title, t.Artist, t.Album, t.AlbumArtist, t.Composer, t.Filename},
		t.SortTitle, t.SortArtist, t.SortAlbum, t.SortAlbumArtist)
}

const trackSearchCols = `title, artist, album, album_artist, composer, filename, sort_title, sort_artist, sort_album, sort_album_artist`

func likeToken(token string) string { return "%" + util.EscapeLike(token) + "%" }

func (w *where) tokens(alias, q string) {
	for _, tok := range util.SearchTokens(q) {
		like := alias + `.search_text LIKE ? ESCAPE '\'`
		if !util.IsReadingToken(tok) {
			w.add(like, likeToken(tok))
			continue
		}
		w.add(`(`+like+` OR (`+alias+`.search_readings != '' AND `+readingsFunc+`(`+alias+`.search_readings, ?)))`, likeToken(tok), tok)
	}
}

func textFirst(alias, q string) (string, []any) {
	var conds []string
	var args []any
	for _, tok := range util.SearchTokens(q) {
		if util.IsReadingToken(tok) {
			conds = append(conds, alias+`.search_text LIKE ? ESCAPE '\'`)
			args = append(args, likeToken(tok))
		}
	}
	if len(conds) == 0 {
		return "", nil
	}
	return "(" + strings.Join(conds, " AND ") + ") DESC, ", args
}

// Raise it when search_text or search_readings are built differently, also by util or its pinyin library.
const searchVersion = "1"

func (s *Store) RefreshSearch(ctx context.Context) error {
	version, err := s.GetValue(ctx, valueSearchVersion)
	if err != nil || version == searchVersion {
		return err
	}
	const batch = 1000
	for last, done := int64(0), false; !done; {
		err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
			var tracks []struct {
				model.Track
				RowID int64 `db:"rowid"`
			}
			// In storage order: a batch in the order of the random ids writes pages all over the table.
			if err := tx.SelectContext(ctx, &tracks, `SELECT rowid, id, search_text, search_readings, `+trackSearchCols+`
				FROM tracks WHERE rowid > ? ORDER BY rowid LIMIT ?`, last, batch); err != nil {
				return err
			}
			for i := range tracks {
				t := &tracks[i].Track
				last = tracks[i].RowID
				text, readings := trackSearch(t)
				if text == t.SearchText && readings == t.SearchReadings {
					continue
				}
				if _, err := tx.ExecContext(ctx, `UPDATE tracks SET search_text = ?, search_readings = ? WHERE id = ?`, text, readings, t.ID); err != nil {
					return err
				}
			}
			done = len(tracks) < batch
			return nil
		})
		if err != nil {
			return fmt.Errorf("refreshing the search columns of tracks: %w", err)
		}
	}
	if err := s.RefreshAll(ctx); err != nil {
		return err
	}
	return s.SetValue(ctx, valueSearchVersion, searchVersion)
}
