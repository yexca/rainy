package scanner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// discDirRe matches per-disc sub-folders ("CD1", "Disc 2", "disk-3", "DVD 1 - Live"), whose
// parent folder usually holds the album cover.
var discDirRe = regexp.MustCompile(`(?i)^(cd|disc|disk|dvd|vinyl)[\s._-]*\d{1,3}(\D.*)?$`)

type albumDirRow struct {
	AlbumID   string `db:"album_id"`
	LibraryID int64  `db:"library_id"`
	Dir       string `db:"dir"`
	N         int    `db:"n"`
	DiscLo    int    `db:"disc_lo"` // lowest and highest disc number of the tracks (0 → 1)
	DiscHi    int    `db:"disc_hi"`
}

// albumDirs returns the directories holding non-missing tracks of the given albums (nil =
// all albums), most populated first.
func (s *Scanner) albumDirs(ctx context.Context, albumIDs []string) ([]albumDirRow, error) {
	q := `SELECT album_id, library_id, dir, COUNT(*) AS n,
		MIN(MAX(disc_number, 1)) AS disc_lo, MAX(MAX(disc_number, 1)) AS disc_hi FROM tracks WHERE missing = 0`
	var rows []albumDirRow
	if albumIDs == nil {
		if err := s.st.DB().R.SelectContext(ctx, &rows, q+` GROUP BY album_id, library_id, dir`); err != nil {
			return nil, err
		}
	} else {
		for _, chunk := range chunkStrings(albumIDs, 400) {
			var part []albumDirRow
			args := make([]any, len(chunk))
			for i, id := range chunk {
				args[i] = id
			}
			if err := s.st.DB().R.SelectContext(ctx, &part, q+` AND album_id IN (`+placeholders(len(chunk))+`)
				GROUP BY album_id, library_id, dir`, args...); err != nil {
				return nil, err
			}
			rows = append(rows, part...)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].N != rows[j].N {
			return rows[i].N > rows[j].N
		}
		return rows[i].Dir < rows[j].Dir
	})
	return rows, nil
}

// updateCovers sets albums.cover_path (folder image in the album's directories, or in the
// parent of per-disc folders), the album's disc art (findDiscArt, same folders) and
// artists.image_path (updateArtistImages) for the given albums (nil = all) and their album
// artists. Libraries in skipLibs (whose scan failed) and libraries whose root is
// unavailable are left untouched. It reports whether any of them changed.
func (s *Scanner) updateCovers(ctx context.Context, albumIDs []string, set model.Settings, cache *dirCache, skipLibs map[int64]bool) (changed bool, err error) {
	if albumIDs != nil && len(albumIDs) == 0 {
		return false, nil
	}
	libs, err := s.st.ListLibraries(ctx)
	if err != nil {
		return false, err
	}
	// Libraries whose root is unavailable (share offline) are left alone: their albums keep
	// their current cover paths instead of being cleared.
	roots := make(map[int64]string, len(libs))
	for _, l := range libs {
		if !skipLibs[l.ID] && checkRoot(l.Path) == nil {
			roots[l.ID] = l.Path
		}
	}
	// Linked images count only when they resolve inside their library.
	cache.setRoots(slices.Collect(maps.Values(roots)))
	unavailable := func(libID int64) bool { _, ok := roots[libID]; return !ok }
	abs := func(libID int64, rel string) string {
		root, ok := roots[libID]
		if !ok {
			return ""
		}
		p, err := util.SafeJoin(root, rel)
		if err != nil {
			return ""
		}
		return p
	}
	patterns := set.CoverArtPatterns()
	curCovers, err := s.pathColumn(ctx, `SELECT id, cover_path AS p FROM albums`)
	if err != nil {
		return false, err
	}
	curDiscs, err := s.st.ListDiscArt(ctx)
	if err != nil {
		return false, err
	}

	rows, err := s.albumDirs(ctx, albumIDs)
	if err != nil {
		return false, fmt.Errorf("listing album folders: %w", err)
	}
	type albumInfo struct {
		cands []string // absolute directories in priority order
		seen  map[string]int
		discs []discDir // cands with the disc of their numberless disc art
		// lowest and highest disc number of the album's tracks
		loDisc, hiDisc int
		skip           bool // some tracks live in an unavailable library
	}
	albums := map[string]*albumInfo{}
	var order []string
	for _, r := range rows {
		a := albums[r.AlbumID]
		if a == nil {
			a = &albumInfo{seen: map[string]int{}, loDisc: r.DiscLo}
			albums[r.AlbumID] = a
			order = append(order, r.AlbumID)
		}
		a.loDisc, a.hiDisc = min(a.loDisc, r.DiscLo), max(a.hiDisc, r.DiscHi)
		if unavailable(r.LibraryID) {
			a.skip = true
			continue
		}
		add := func(rel string, disc int) {
			p := abs(r.LibraryID, rel)
			if p == "" {
				return
			}
			if i, ok := a.seen[p]; ok {
				// A parent folder that also holds tracks takes their disc.
				if a.discs[i].disc == 0 {
					a.discs[i].disc = disc
				}
				return
			}
			a.seen[p] = len(a.cands)
			a.cands = append(a.cands, p)
			a.discs = append(a.discs, discDir{abs: p, disc: disc})
		}
		add(r.Dir, r.DiscLo)
		if r.Dir != "" && discDirRe.MatchString(path.Base(r.Dir)) {
			if parent := path.Dir(r.Dir); parent != "." {
				add(parent, 0)
			}
		}
	}
	// Albums explicitly requested but without tracks any more have been deleted by the
	// refresh; nothing to do for them.
	var errs []error
	for _, id := range order {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		a := albums[id]
		cur, exists := curCovers[id]
		if a.skip || !exists {
			continue
		}
		if cover, known := findFirst(cache, a.cands, patterns); known && cur != cover {
			changed = true
			if err := s.st.SetAlbumCoverPath(ctx, id, cover); err != nil && !errors.Is(err, store.ErrNotFound) {
				errs = append(errs, err)
			}
		}
		if art, known := findDiscArt(cache, a.discs, a.loDisc, a.hiDisc); known && !maps.Equal(curDiscs[id], art) {
			changed = true
			if err := s.st.SetAlbumDiscArt(ctx, id, art); err != nil && !errors.Is(err, store.ErrNotFound) {
				errs = append(errs, err)
			}
		}
	}

	images, err := s.updateArtistImages(ctx, albumIDs, set, cache, unavailable, abs)
	if err != nil {
		errs = append(errs, err)
	}
	return changed || images, errors.Join(errs...)
}

// findFirst returns the first image matching patterns in dirs (in priority order). known
// is false when no image was found and a directory that could have held one was
// unreadable (share offline): the current value must then be kept, not cleared — nor
// replaced by a lower-priority match.
func findFirst(cache *dirCache, dirs, patterns []string) (img string, known bool) {
	for _, dir := range dirs {
		m, ok := cache.find(dir, patterns)
		if !ok {
			return "", false
		}
		if m != "" {
			return m, true
		}
	}
	return "", true
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, 0, n*3)
	for i := 0; i < n; i++ {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = append(b, '?')
	}
	return string(b)
}

func chunkStrings(v []string, n int) [][]string {
	var out [][]string
	for len(v) > n {
		out = append(out, v[:n])
		v = v[n:]
	}
	if len(v) > 0 {
		out = append(out, v)
	}
	return out
}

// pathColumn loads an id → path map (query must select columns id and p).
func (s *Scanner) pathColumn(ctx context.Context, query string) (map[string]string, error) {
	var rows []struct {
		ID string `db:"id"`
		P  string `db:"p"`
	}
	if err := s.st.DB().R.SelectContext(ctx, &rows, query); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.P
	}
	return out, nil
}
