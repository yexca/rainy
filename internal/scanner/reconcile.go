package scanner

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"

	"rainy/internal/events"
	"rainy/internal/store"
	"rainy/internal/util"
)

type fileRow struct {
	ID        string  `db:"id"`
	LibraryID int64   `db:"library_id"`
	Path      string  `db:"path"`
	Size      int64   `db:"size"`
	Duration  float64 `db:"duration"`
	Title     string  `db:"title"`
	Missing   bool    `db:"missing"`
}

const fileRowCols = `id, library_id, path, size, duration, title, missing`

const notTrashed = `id NOT IN (SELECT track_id FROM trash WHERE track_id != '')`

type reconciled struct {
	fromAdded         int
	fromAddedVanished int // of fromAdded, those a track that vanished in this run took over
	fromLive          int
	albums            []string
	artists           []string
	deletedLibs       []int64
	keptFor           map[string]string
}

func (r reconciled) moved() int { return r.fromAdded + r.fromLive }

func (r reconciled) count(st *Status) {
	st.Added -= r.fromAdded
	st.Removed -= r.fromAddedVanished + r.fromLive
	st.Moved += r.moved()
}

func (r reconciled) apply(res *scanResult) {
	res.added -= r.fromAdded
	res.removed -= r.fromAddedVanished + r.fromLive
	res.moved += r.moved()
	res.touch("", r.artists...)
	for _, id := range r.albums {
		res.albums[id] = true
	}
}

// The caller holds dbMu.
func (s *Scanner) reconcile(ctx context.Context, added, vanished []string) (reconciled, error) {
	out := reconciled{keptFor: map[string]string{}}
	if len(added) == 0 && len(vanished) == 0 {
		return out, nil
	}
	wasVanished := make(map[string]bool, len(vanished))
	for _, id := range vanished {
		wasVanished[id] = true
	}
	var pairs []store.Adoption
	used := map[string]bool{}

	news, err := s.fileRows(ctx, `missing = 0 AND id IN (%s)`, added)
	if err != nil {
		return out, err
	}
	if len(news) > 0 {
		missing, err := s.rowsOfSizes(ctx, `missing = 1 AND `+notTrashed, news)
		if err != nil {
			return out, err
		}
		matched := matchRows(news, missing, used, func(_, _ *fileRow) bool { return true }, func(c *fileRow) int {
			if wasVanished[c.ID] {
				return 1
			}
			return 0
		})
		for i, c := range matched {
			if c != nil {
				pairs = append(pairs, store.Adoption{Keep: c.ID, From: news[i].ID})
				out.keptFor[news[i].ID] = c.ID
				out.fromAdded++
				if wasVanished[c.ID] {
					out.fromAddedVanished++
				}
			}
		}
	}
	addedOrUsed := idSet(added, used)

	rows, err := s.fileRows(ctx, `missing = 1 AND `+notTrashed+` AND id IN (%s)`, vanished)
	if err != nil {
		return out, err
	}
	var gone []*fileRow
	for _, r := range rows {
		if !used[r.ID] {
			gone = append(gone, r)
		}
	}
	if len(gone) > 0 {
		live, err := s.rowsOfSizes(ctx, `missing = 0`, gone)
		if err != nil {
			return out, err
		}
		var ids []string
		for _, l := range live {
			if !addedOrUsed[l.ID] {
				ids = append(ids, l.ID)
			}
		}
		claimed, err := s.st.TracksWithUserData(ctx, ids)
		if err != nil {
			return out, err
		}
		free := live[:0]
		for _, l := range live {
			if !addedOrUsed[l.ID] && !claimed[l.ID] {
				free = append(free, l)
			}
		}
		matched := matchRows(gone, free, used, func(r, c *fileRow) bool { return c.LibraryID != r.LibraryID },
			func(*fileRow) int { return 0 })
		for i, c := range matched {
			if c != nil {
				pairs = append(pairs, store.Adoption{Keep: gone[i].ID, From: c.ID})
				out.fromLive++
			}
		}
	}
	if len(pairs) == 0 {
		return out, nil
	}
	got, err := s.st.AdoptFiles(ctx, pairs)
	if err != nil {
		return out, fmt.Errorf("adopting moved files: %w", err)
	}
	out.albums, out.artists = got.Albums, got.Artists
	slog.Info("scanner: songs found again in another place keep their ids", "count", len(pairs))
	if out.deletedLibs, err = s.st.DeleteEmptyRemovedLibraries(ctx); err != nil {
		return out, fmt.Errorf("deleting empty removed libraries: %w", err)
	}
	if len(out.deletedLibs) > 0 && s.bus != nil {
		s.bus.Publish(events.Library("libraries"))
	}
	return out, nil
}

func idSet(ids []string, used map[string]bool) map[string]bool {
	out := make(map[string]bool, len(ids)+len(used))
	for _, id := range ids {
		out[id] = true
	}
	for id := range used {
		out[id] = true
	}
	return out
}

func matchRows(rows, cands []*fileRow, used map[string]bool, allowed func(r, c *fileRow) bool, rank func(*fileRow) int) []*fileRow {
	sortRows(rows)
	sortRows(cands)
	bySize := map[int64][]*fileRow{}
	for _, c := range cands {
		bySize[c.Size] = append(bySize[c.Size], c)
	}
	matched := make([]*fileRow, len(rows))
	for _, sameName := range []bool{true, false} {
		for i, r := range rows {
			if matched[i] != nil || used[r.ID] {
				continue
			}
			_, name, _ := util.PathParts(r.Path)
			var best *fileRow
			bestRank := -1
			for _, c := range bySize[r.Size] { // sorted: the first of a rank is the smallest
				if used[c.ID] || c.ID == r.ID || !allowed(r, c) || math.Abs(c.Duration-r.Duration) > 1 ||
					!strings.EqualFold(strings.TrimSpace(c.Title), strings.TrimSpace(r.Title)) {
					continue
				}
				if _, cname, _ := util.PathParts(c.Path); sameName && cname != name {
					continue
				}
				if rk := rank(c); rk > bestRank {
					best, bestRank = c, rk
				}
			}
			if best != nil {
				used[best.ID], used[r.ID] = true, true
				matched[i] = best
			}
		}
	}
	return matched
}

func sortRows(rows []*fileRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.LibraryID != b.LibraryID {
			return a.LibraryID < b.LibraryID
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.ID < b.ID
	})
}

func (s *Scanner) fileRows(ctx context.Context, cond string, ids []string) ([]*fileRow, error) {
	var out []*fileRow
	for _, chunk := range chunkStrings(ids, 400) {
		var rows []*fileRow
		if err := s.st.DB().R.SelectContext(ctx, &rows, `SELECT `+fileRowCols+` FROM tracks WHERE `+
			fmt.Sprintf(cond, placeholders(len(chunk))), anyStrings(chunk)...); err != nil {
			return nil, fmt.Errorf("loading tracks: %w", err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Scanner) rowsOfSizes(ctx context.Context, cond string, rows []*fileRow) ([]*fileRow, error) {
	seen := map[int64]bool{}
	var sizes []any
	for _, r := range rows {
		if !seen[r.Size] {
			seen[r.Size] = true
			sizes = append(sizes, r.Size)
		}
	}
	var out []*fileRow
	for start := 0; start < len(sizes); start += 400 {
		chunk := sizes[start:min(start+400, len(sizes))]
		var got []*fileRow
		if err := s.st.DB().R.SelectContext(ctx, &got, `SELECT `+fileRowCols+` FROM tracks WHERE `+cond+
			` AND size IN (`+placeholders(len(chunk))+`)`, chunk...); err != nil {
			return nil, fmt.Errorf("loading moved-file candidates: %w", err)
		}
		out = append(out, got...)
	}
	return out, nil
}

func anyStrings(v []string) []any {
	out := make([]any, len(v))
	for i := range v {
		out[i] = v[i]
	}
	return out
}

func keptID(r reconciled, id string) string {
	if keep, ok := r.keptFor[id]; ok {
		return keep
	}
	return id
}

func (s *Scanner) RemoveLibrary(ctx context.Context, id int64) error {
	s.dbMu.Lock()
	defer s.dbMu.Unlock()
	marked, err := s.st.RemoveLibrary(ctx, id)
	if err != nil {
		return err
	}
	rec, err := s.reconcile(ctx, nil, marked)
	if err != nil {
		// The library is removed; its songs come back when their files are found again.
		slog.Warn("scanner: reconciling the songs of a removed library", "library", id, "err", err)
	}
	if _, err := s.st.DeleteEmptyRemovedLibraries(ctx); err != nil {
		s.st.MarkAggregatesStale()
		return fmt.Errorf("deleting empty removed libraries: %w", err)
	}
	if err := s.st.RefreshAll(ctx); err != nil {
		return fmt.Errorf("refreshing aggregates: %w", err)
	}
	if len(rec.albums) > 0 {
		if _, err := s.updateCovers(ctx, rec.albums, s.settings(ctx), newDirCache(), nil); err != nil {
			return fmt.Errorf("updating covers: %w", err)
		}
	}
	return nil
}
