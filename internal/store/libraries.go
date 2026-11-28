package store

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

const libraryCols = `id, name, path, program, created_at, updated_at, last_scan_at, removed_at`

// ListLibraries returns the active libraries ctx may read (all active ones for an unscoped
// context) ordered by id. Removed libraries are left out; ListLibrariesWithRemoved has them.
func (s *Store) ListLibraries(ctx context.Context) ([]model.Library, error) {
	libs := []model.Library{}
	err := s.db.R.SelectContext(ctx, &libs, `SELECT `+libraryCols+` FROM libraries WHERE removed_at = 0 AND `+
		libraryVisible(ctx, "id")+` ORDER BY id`)
	return libs, err
}

// ListLibrariesWithRemoved returns the libraries ctx may read, removed ones included,
// ordered by id.
func (s *Store) ListLibrariesWithRemoved(ctx context.Context) ([]model.Library, error) {
	libs := []model.Library{}
	err := s.db.R.SelectContext(ctx, &libs, `SELECT `+libraryCols+` FROM libraries WHERE `+libraryVisible(ctx, "id")+` ORDER BY id`)
	return libs, err
}

// GetLibrary returns an active library by id (ErrNotFound for a removed one and outside the
// context's library scope).
func (s *Store) GetLibrary(ctx context.Context, id int64) (*model.Library, error) {
	var l model.Library
	if err := s.db.R.GetContext(ctx, &l, `SELECT `+libraryCols+` FROM libraries WHERE id = ? AND removed_at = 0`+andLibrary(ctx, "id"), id); err != nil {
		return nil, notFound(err)
	}
	return &l, nil
}

// GetLibraryWithRemoved returns a library by id, active or removed (ErrNotFound outside the
// context's library scope).
func (s *Store) GetLibraryWithRemoved(ctx context.Context, id int64) (*model.Library, error) {
	var l model.Library
	if err := s.db.R.GetContext(ctx, &l, `SELECT `+libraryCols+` FROM libraries WHERE id = ?`+andLibrary(ctx, "id"), id); err != nil {
		return nil, notFound(err)
	}
	return &l, nil
}

// CreateLibrary inserts l as an active library and sets l.ID. A duplicate path (also of a
// removed library) yields ErrConflict.
func (s *Store) CreateLibrary(ctx context.Context, l *model.Library) error {
	now := util.NowMs()
	if l.CreatedAt == 0 {
		l.CreatedAt = now
	}
	l.UpdatedAt = now
	l.RemovedAt = 0
	defer s.programs.invalidate() // a program library adds programs
	res, err := s.db.W.ExecContext(ctx, `INSERT INTO libraries (name, path, program, created_at, updated_at, last_scan_at)
		VALUES (?, ?, ?, ?, ?, ?)`, l.Name, l.Path, l.Program, l.CreatedAt, l.UpdatedAt, l.LastScanAt)
	if err != nil {
		return fmt.Errorf("creating library: %w", constraint(err, "library path"))
	}
	l.ID, err = res.LastInsertId()
	return err
}

// UpdateLibrary saves name, path and program of an active library (ErrNotFound for a
// removed one).
func (s *Store) UpdateLibrary(ctx context.Context, l *model.Library) error {
	l.UpdatedAt = util.NowMs()
	defer s.programs.invalidate()
	res, err := s.db.W.ExecContext(ctx, `UPDATE libraries SET name = ?, path = ?, program = ?, updated_at = ? WHERE id = ? AND removed_at = 0`,
		l.Name, l.Path, l.Program, l.UpdatedAt, l.ID)
	if err != nil {
		return fmt.Errorf("updating library: %w", constraint(err, "library path"))
	}
	return requireAffected(res, nil)
}

// libraryRemovedAt returns the removed_at of a library (ErrNotFound when it does not exist).
func libraryRemovedAt(ctx context.Context, tx *sqlx.Tx, id int64) (int64, error) {
	var removedAt int64
	if err := tx.GetContext(ctx, &removedAt, `SELECT removed_at FROM libraries WHERE id = ?`, id); err != nil {
		return 0, notFound(err)
	}
	return removedAt, nil
}

// RemoveLibrary removes an active library without losing anything: the row stays with
// removed_at set, its tracks are marked missing, and their annotations, bookmarks, playlist
// entries and play history, the library's program folders and the users' grants are kept.
// It returns the ids of the tracks it marked missing, by path. Aggregates are NOT
// refreshed. A removed library yields ErrConflict, an unknown one ErrNotFound.
func (s *Store) RemoveLibrary(ctx context.Context, id int64) ([]string, error) {
	marked := []string{}
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		removedAt, err := libraryRemovedAt(ctx, tx, id)
		if err != nil {
			return err
		}
		if removedAt != 0 {
			return fmt.Errorf("%w: the library is already removed", ErrConflict)
		}
		now := util.NowMs()
		if _, err := tx.ExecContext(ctx, `UPDATE libraries SET removed_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
			return err
		}
		if err := tx.SelectContext(ctx, &marked, `SELECT id FROM tracks WHERE library_id = ? AND missing = 0 ORDER BY path, id`, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE tracks SET missing = 1, updated_at = ? WHERE library_id = ? AND missing = 0`, now, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return marked, nil
}

// RestoreLibrary makes a removed library active again with l's name and program flag (same
// id and path; its tracks stay missing until a scan finds their files) and fills l with the
// stored row. An active library yields ErrConflict, an unknown one ErrNotFound.
func (s *Store) RestoreLibrary(ctx context.Context, l *model.Library) error {
	defer s.programs.invalidate()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		removedAt, err := libraryRemovedAt(ctx, tx, l.ID)
		if err != nil {
			return err
		}
		if removedAt == 0 {
			return fmt.Errorf("%w: the library is not removed", ErrConflict)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE libraries SET name = ?, program = ?, removed_at = 0, updated_at = ? WHERE id = ?`,
			l.Name, l.Program, util.NowMs(), l.ID); err != nil {
			return err
		}
		return tx.GetContext(ctx, l, `SELECT `+libraryCols+` FROM libraries WHERE id = ?`, l.ID)
	})
}

// PurgeLibrary deletes a removed library and all its track rows (never files), including
// the tracks' annotations and bookmarks, its program folders and the users' grants, then
// refreshes every aggregate. An active library yields ErrConflict (remove it first), an
// unknown one ErrNotFound.
func (s *Store) PurgeLibrary(ctx context.Context, id int64) error {
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		removedAt, err := libraryRemovedAt(ctx, tx, id)
		if err != nil {
			return err
		}
		if removedAt == 0 {
			return fmt.Errorf("%w: only a removed library can be purged", ErrConflict)
		}
		const trackIDs = `SELECT id FROM tracks WHERE library_id = ?`
		if _, err := tx.ExecContext(ctx, `DELETE FROM annotations WHERE item_type = 'track' AND item_id IN (`+trackIDs+`)`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM bookmarks WHERE track_id IN (`+trackIDs+`)`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE library_id = ?`, id); err != nil {
			return err
		}
		return requireAffected(tx.ExecContext(ctx, `DELETE FROM libraries WHERE id = ?`, id))
	})
	s.programs.invalidate() // its program folders went with it (ON DELETE CASCADE), and its program flag
	if err != nil {
		return err
	}
	return s.RefreshAll(ctx)
}

// DeleteEmptyRemovedLibraries deletes the removed libraries that have no track row left
// (every song was adopted by another library) and returns their ids.
func (s *Store) DeleteEmptyRemovedLibraries(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		const empty = `removed_at != 0 AND NOT EXISTS (SELECT 1 FROM tracks t WHERE t.library_id = libraries.id)`
		if err := tx.SelectContext(ctx, &ids, `SELECT id FROM libraries WHERE `+empty+` ORDER BY id`); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM libraries WHERE `+empty)
		return err
	})
	if len(ids) > 0 {
		s.programs.invalidate()
	}
	return ids, err
}

// SetLibraryScanned records the completion time of a scan.
func (s *Store) SetLibraryScanned(ctx context.Context, id int64, at int64) error {
	return requireAffected(s.db.W.ExecContext(ctx, `UPDATE libraries SET last_scan_at = ? WHERE id = ?`, at, id))
}

// LibraryTrackCounts returns the number of non-missing tracks per library id.
func (s *Store) LibraryTrackCounts(ctx context.Context) (map[int64]int, error) {
	return s.libraryCounts(ctx, `SELECT library_id, COUNT(*) AS n FROM tracks WHERE missing = 0 GROUP BY library_id`)
}

// LibraryKeptCounts returns the number of track rows per removed library id: the songs
// whose user data the library keeps.
func (s *Store) LibraryKeptCounts(ctx context.Context) (map[int64]int, error) {
	return s.libraryCounts(ctx, `SELECT library_id, COUNT(*) AS n FROM tracks
		WHERE library_id IN (SELECT id FROM libraries WHERE removed_at != 0) GROUP BY library_id`)
}

func (s *Store) libraryCounts(ctx context.Context, q string) (map[int64]int, error) {
	var rows []struct {
		LibraryID int64 `db:"library_id"`
		N         int   `db:"n"`
	}
	if err := s.db.R.SelectContext(ctx, &rows, q); err != nil {
		return nil, err
	}
	out := make(map[int64]int, len(rows))
	for _, r := range rows {
		out[r.LibraryID] = r.N
	}
	return out, nil
}
