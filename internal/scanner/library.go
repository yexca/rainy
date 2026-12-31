package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"golang.org/x/sync/errgroup"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

type trackState struct {
	ID            string  `db:"id"`
	Path          string  `db:"path"`
	Size          int64   `db:"size"`
	Mtime         int64   `db:"mtime"`
	Missing       bool    `db:"missing"`
	HasLrc        bool    `db:"has_lrc"`
	Title         string  `db:"title"`
	Duration      float64 `db:"duration"`
	AlbumID       string  `db:"album_id"`
	ArtistID      string  `db:"artist_id"`
	AlbumArtistID string  `db:"album_artist_id"`
	SegmentsSig   string  `db:"segments_sig"`
	HasCover      bool    `db:"has_cover"`
	CoverHash     string  `db:"cover_hash"`
	Codec         string  `db:"codec"`
	ArtistIDs     string  `db:"artist_ids"`
	Trashed       bool    `db:"trashed"`
}

func (st *trackState) unhashedCover() bool {
	return st.HasCover && st.CoverHash == ""
}

// Earlier versions stored "mp4" for a codec in MP4 that TagLib does not name.
func (st *trackState) unnamedCodec() bool { return st.Codec == "mp4" }

func (st *trackState) outdated() bool { return st.unhashedCover() || st.unnamedCodec() }

func (st *trackState) fileState() *trackState {
	if st != nil && st.Missing && st.Trashed {
		return nil
	}
	return st
}

const trackStateCols = `id, path, size, mtime, missing, has_lrc, title, duration, album_id, artist_id, album_artist_id, segments_sig,
	has_cover, cover_hash, codec,
	COALESCE((SELECT group_concat(artist_id) FROM track_artists WHERE track_id = tracks.id), '') AS artist_ids,
	EXISTS(SELECT 1 FROM trash WHERE track_id = tracks.id) AS trashed`

func (s *Scanner) loadStates(ctx context.Context, libraryID int64, dir string) (map[string]*trackState, error) {
	q := `SELECT ` + trackStateCols + ` FROM tracks WHERE library_id = ?`
	args := []any{libraryID}
	if dir = strings.Trim(dir, "/"); dir != "" {
		q += ` AND path LIKE ? ESCAPE '\'`
		args = append(args, util.EscapeLike(dir)+"/%")
	}
	var rows []*trackState
	if err := s.st.DB().R.SelectContext(ctx, &rows, q, args...); err != nil {
		return nil, fmt.Errorf("loading track states: %w", err)
	}
	out := make(map[string]*trackState, len(rows))
	for _, r := range rows {
		// LIKE ignores case for ASCII: "Rock/%" also matches "rock/…", another folder on
		// case-sensitive file systems whose tracks must not be marked missing.
		if dir != "" && !strings.HasPrefix(r.Path, dir+"/") {
			continue
		}
		out[r.Path] = r
	}
	return out, nil
}

type scanResult struct {
	added, updated, removed, moved, errors int
	albums, artists                        map[string]bool
	dirs                                   map[string]bool
	addedIDs, vanishedIDs                  []string
	coverHashes                            int
}

func newScanResult() scanResult {
	return scanResult{albums: map[string]bool{}, artists: map[string]bool{}, dirs: map[string]bool{}}
}

func (r *scanResult) touchDir(p string) {
	dir, _, _ := util.PathParts(p)
	r.dirs[dir] = true
}

func (r *scanResult) changed() bool {
	return r.added+r.updated+r.removed+r.moved > 0
}

func (r *scanResult) touch(albumID string, artistIDs ...string) {
	if albumID != "" {
		r.albums[albumID] = true
	}
	for _, id := range artistIDs {
		if id != "" {
			r.artists[id] = true
		}
	}
}

func (r *scanResult) merge(o *scanResult) {
	maps.Copy(r.albums, o.albums)
	maps.Copy(r.artists, o.artists)
}

func (r *scanResult) touchState(st *trackState) {
	r.touch(st.AlbumID, append([]string{st.ArtistID, st.AlbumArtistID}, strings.Split(st.ArtistIDs, ",")...)...)
	r.touchDir(st.Path)
}

func (r *scanResult) touchTrack(t *model.Track) {
	r.touch(t.AlbumID, t.ArtistID, t.AlbumArtistID)
	for _, a := range append(slices.Clone(t.Artists), t.AlbumArtists...) {
		r.touch("", a.ID)
	}
	r.touchDir(t.Path)
}

type libScan struct {
	s        *Scanner
	lib      model.Library
	full     bool
	set      model.Settings
	cache    *dirCache
	progress bool
	res      scanResult
}

type readJob struct {
	f     fileInfo
	state *trackState
}

type readResult struct {
	track     model.Track
	state     *trackState
	err       error
	reason    string
	format    string
	path      string
	unchanged bool
	hashOnly  bool
}

func (ls *libScan) scan(ctx context.Context, sub string) (*scanResult, error) {
	s := ls.s
	ls.res = newScanResult()
	res := &ls.res
	sub = strings.Trim(sub, "/")
	if err := checkRoot(ls.lib.Path); err != nil {
		return nil, err
	}
	stored, err := s.loadStates(ctx, ls.lib.ID, sub)
	if err != nil {
		return nil, err
	}

	w := &walker{root: ls.lib.Path, cache: ls.cache}
	if ls.progress {
		w.onDir = func(n int) {
			if n > 0 {
				s.update(false, func(st *Status) { st.FilesSeen += n })
			}
		}
	}
	if err := w.walk(ctx, sub); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if sub == "" || !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: reading %s: %v", ErrLibraryUnavailable, ls.lib.Path, err)
		}
		// The sub-directory is gone: its tracks vanished.
	}
	walked := &w.res
	if sub == "" && len(walked.files) == 0 {
		live := 0
		for _, st := range stored {
			if !st.Missing {
				live++
			}
		}
		if live > 0 {
			return nil, fmt.Errorf("%w: %s contains no audio files but the library has %d tracks; refusing to mark them missing (is the share mounted?)",
				ErrLibraryUnavailable, ls.lib.Path, live)
		}
	}

	guardEmptyDirs(walked, stored)
	seen := make(map[string]bool, len(walked.files))
	var jobs []readJob
	var lrcChanged []*trackState
	for _, f := range walked.files {
		seen[f.rel] = true
		st := stored[f.rel].fileState()
		switch {
		case st == nil, ls.full, st.Missing, st.Size != f.size, st.Mtime != f.mtime, st.outdated():
			jobs = append(jobs, readJob{f: f, state: st})
		case st.HasLrc != f.hasLrc:
			st.HasLrc = f.hasLrc
			lrcChanged = append(lrcChanged, st)
		}
	}
	candidates := map[int64][]*trackState{}
	var vanished []*trackState
	for p, st := range stored {
		if seen[p] || walked.underFailed(p) {
			continue
		}
		if !st.Trashed {
			candidates[st.Size] = append(candidates[st.Size], st)
		}
		if !st.Missing {
			vanished = append(vanished, st)
		}
	}
	if ls.progress {
		s.update(true, func(st *Status) { st.Phase = PhaseReading })
	}

	// From here on rows change, and an error drops the record of which albums and artists did.
	complete := false
	defer s.staleUnless(&complete)

	used := map[string]bool{}
	if err := ls.readAndWrite(ctx, jobs, candidates, used); err != nil {
		return nil, err
	}

	if err := ls.updateLrc(ctx, lrcChanged); err != nil {
		return nil, err
	}
	if err := ls.updateSegments(ctx, sub, walked, stored); err != nil {
		return nil, err
	}

	var missing []string
	for _, st := range vanished {
		if !used[st.ID] {
			missing = append(missing, st.ID)
			res.touchState(st)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.st.MarkTracksMissing(ctx, missing, true); err != nil {
		return nil, fmt.Errorf("marking tracks missing: %w", err)
	}
	res.removed = len(missing)
	res.vanishedIDs = missing
	if ls.progress && len(missing) > 0 {
		s.update(false, func(st *Status) { st.Removed += len(missing) })
	}

	if err := s.inferAlbums(ctx, ls.lib.ID, res, sub == ""); err != nil {
		return nil, err
	}
	complete = true
	return res, nil
}

func guardEmptyDirs(walked *walkResult, stored map[string]*trackState) {
	if len(walked.empty) == 0 {
		return
	}
	empty := make(map[string]bool, len(walked.empty))
	for _, d := range walked.empty {
		empty[d] = true
	}
	count := map[string]int{}
	for p, st := range stored {
		if st.Missing {
			continue
		}
		for d := path.Dir(p); d != "." && d != "/" && d != ""; d = path.Dir(d) {
			if empty[d] {
				count[d]++
				break
			}
		}
	}
	for _, d := range walked.empty {
		if n := count[d]; n >= offlineDirMinTracks {
			slog.Warn("scanner: directory is empty but held tracks; assuming an offline mount and leaving them unchanged (delete the directory to remove them)",
				"dir", d, "tracks", n)
			walked.failed = append(walked.failed, d)
		}
	}
}

func (ls *libScan) readAndWrite(ctx context.Context, jobs []readJob, candidates map[int64][]*trackState, used map[string]bool) error {
	if len(jobs) == 0 {
		return nil
	}
	s := ls.s
	g, gctx := errgroup.WithContext(ctx)
	in := make(chan readJob)
	out := make(chan readResult, 64)

	g.Go(func() error {
		defer close(in)
		for _, j := range jobs {
			select {
			case in <- j:
			case <-gctx.Done():
				return gctx.Err()
			}
		}
		return nil
	})
	workers := min(s.workers, len(jobs))
	var wg errgroup.Group
	for range workers {
		wg.Go(func() error {
			for j := range in {
				r := ls.read(gctx, j)
				select {
				case out <- r:
				case <-gctx.Done():
					return gctx.Err()
				}
			}
			return nil
		})
	}
	g.Go(func() error {
		err := wg.Wait()
		close(out)
		return err
	})

	var batch []model.Track
	var pending []readResult
	hashes := map[string]string{}
	flush := func(ctx context.Context) error {
		if len(batch) == 0 {
			return nil
		}
		err := ls.upsert(ctx, batch)
		batch = batch[:0]
		return err
	}
	g.Go(func() error {
		for r := range out {
			if r.err != nil {
				ls.fail(r.path, r.reason, r.format)
				slog.Warn("scanner: cannot read tags", "path", r.path, "err", r.err)
				continue
			}
			if r.unchanged {
				continue
			}
			if r.hashOnly {
				hashes[r.track.ID] = r.track.CoverHash
				continue
			}
			if (r.state == nil || (r.state.Missing && !r.state.Trashed)) && len(candidates[r.track.Size]) > 0 {
				pending = append(pending, r)
				continue
			}
			ls.count(r, false)
			batch = append(batch, r.track)
			if len(batch) >= batchSize {
				if err := flush(gctx); err != nil {
					return err
				}
			}
		}
		return flush(gctx)
	})
	if err := g.Wait(); err != nil {
		return err
	}
	if err := s.st.SetCoverHashes(ctx, hashes); err != nil {
		return err
	}
	ls.res.coverHashes += len(hashes)

	sort.Slice(pending, func(i, j int) bool { return pending[i].path < pending[j].path })
	matched := make([]*trackState, len(pending))
	for _, sameName := range []bool{true, false} {
		for i := range pending {
			if matched[i] == nil {
				liveOnly := pending[i].state != nil
				if c := pickMove(candidates[pending[i].track.Size], used, &pending[i].track, sameName, liveOnly); c != nil {
					used[c.ID] = true
					matched[i] = c
				}
			}
		}
	}
	// Purged first, as (library_id, path) is unique.
	var stale []string
	for i, r := range pending {
		if matched[i] != nil && r.state != nil {
			stale = append(stale, r.state.ID)
			ls.res.touchState(r.state)
		}
	}
	if len(stale) > 0 {
		if err := flush(ctx); err != nil {
			return err
		}
		if err := s.st.DeleteTracks(ctx, stale); err != nil {
			return fmt.Errorf("purging stale rows of moved paths: %w", err)
		}
		slog.Info("scanner: moved tracks replaced missing rows at their new paths", "count", len(stale))
	}
	for i, r := range pending {
		c := matched[i]
		if c != nil {
			r.track.ID = c.ID
			r.state = c
			ls.res.touchState(c)
		}
		ls.count(r, c != nil)
		batch = append(batch, r.track)
		if len(batch) >= batchSize {
			if err := flush(ctx); err != nil {
				return err
			}
		}
	}
	return flush(ctx)
}

func pickMove(cands []*trackState, used map[string]bool, t *model.Track, sameName, liveOnly bool) *trackState {
	dir, name, _ := util.PathParts(t.Path)
	var best *trackState
	rank := func(c *trackState, sameDir bool) int {
		r := 0
		if !c.Missing {
			r += 2
		}
		if sameDir {
			r++
		}
		return r
	}
	bestRank := -1
	for _, c := range cands {
		if c.Trashed || used[c.ID] || (liveOnly && c.Missing) || c.Size != t.Size || math.Abs(c.Duration-t.Duration) > 1 ||
			!strings.EqualFold(strings.TrimSpace(c.Title), strings.TrimSpace(t.Title)) {
			continue
		}
		cdir, cname, _ := util.PathParts(c.Path)
		if sameName && cname != name {
			continue
		}
		r := rank(c, cdir == dir)
		if best == nil || r > bestRank || (r == bestRank && c.Path < best.Path) {
			best, bestRank = c, r
		}
	}
	return best
}

func (ls *libScan) count(r readResult, moved bool) {
	s := ls.s
	ls.res.touchTrack(&r.track)
	switch {
	case moved:
		ls.res.moved++
	case r.state == nil:
		ls.res.added++
		ls.res.addedIDs = append(ls.res.addedIDs, r.track.ID)
	default:
		ls.res.updated++
		ls.res.touchState(r.state)
	}
	if ls.progress {
		s.update(false, func(st *Status) {
			switch {
			case moved:
				st.Moved++
			case r.state == nil:
				st.Added++
			default:
				st.Updated++
			}
		})
	}
}

func (ls *libScan) fail(rel, reason, format string) {
	ls.res.errors++
	if ls.progress {
		ls.s.update(false, func(st *Status) {
			st.fail(Failure{LibraryID: ls.lib.ID, Path: rel, Reason: reason, Format: format})
		})
	}
}

func readFailure(abs string, err error) (reason, format string) {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return FailPermission, ""
	case errors.Is(err, fs.ErrNotExist):
		return FailMissing, ""
	}
	if f := tags.SniffFormat(abs); f != "" && !tags.ExtensionFits(filepath.Ext(abs), f) {
		return FailWrongExtension, f
	}
	if errors.Is(err, tags.ErrUnsupported) {
		return FailUnsupported, ""
	}
	return FailUnreadable, ""
}

func (ls *libScan) read(ctx context.Context, j readJob) readResult {
	meta, err := tags.Read(j.f.abs, tags.ReadOptions{FixEncoding: ls.set.FixEncodingOnScan, HashPicture: true})
	if err != nil {
		r := readResult{err: err, path: j.f.rel, state: j.state}
		r.reason, r.format = readFailure(j.f.abs, err)
		return r
	}
	t := buildTrack(ls.lib.ID, j.f, meta, ls.set)
	r := readResult{track: t, state: j.state, path: j.f.rel}
	if j.state == nil {
		r.track.ID = util.NewID() // known before the upsert, for reconcile
	}
	if j.state != nil {
		r.track.ID = j.state.ID
		if (ls.full || j.state.outdated()) && !j.state.Missing {
			old, err := ls.s.st.GetTrack(ctx, j.state.ID, "")
			if err == nil && sameContent(old, &r.track) {
				r.unchanged = old.CoverHash == r.track.CoverHash
				r.hashOnly = !r.unchanged
			}
		}
	}
	return r
}

// A path conflict means the database changed behind the scanner's back: it retries track by track
// and adopts the id of the row that owns the path.
func (ls *libScan) upsert(ctx context.Context, batch []model.Track) error {
	return upsertResilient(ctx, ls.s.st, ls.lib.ID, batch, func(t *model.Track, err error) {
		ls.fail(t.Path, FailSave, "")
		slog.Warn("scanner: cannot save track", "path", t.Path, "err", err)
	})
}

func upsertResilient(ctx context.Context, st *store.Store, libraryID int64, batch []model.Track, onErr func(*model.Track, error)) error {
	tracks := append([]model.Track(nil), batch...)
	err := st.UpsertTracks(ctx, tracks)
	if err == nil || !errors.Is(err, store.ErrConflict) {
		return err
	}
	for i := range batch {
		t := batch[i]
		err := st.UpsertTracks(ctx, []model.Track{t})
		if errors.Is(err, store.ErrConflict) {
			var ownerID string
			gerr := st.DB().R.GetContext(ctx, &ownerID, `SELECT id FROM tracks WHERE library_id = ? AND path = ?
				AND (missing = 0 OR `+notTrashed+`)`, libraryID, t.Path)
			if gerr == nil && ownerID != t.ID {
				t.ID = ownerID
				err = st.UpsertTracks(ctx, []model.Track{t})
				st.MarkAggregatesStale() // the scan does not know the album and artists the owner had
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			onErr(&t, err)
		}
	}
	return nil
}

func (ls *libScan) updateLrc(ctx context.Context, states []*trackState) error {
	if len(states) == 0 {
		return nil
	}
	now := util.NowMs()
	tx, err := ls.s.st.DB().W.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, st := range states {
		if _, err := tx.ExecContext(ctx, `UPDATE tracks SET has_lrc = ?, updated_at = ? WHERE id = ?`, st.HasLrc, now, st.ID); err != nil {
			return fmt.Errorf("updating lyrics flag: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	ls.res.updated += len(states)
	for _, st := range states {
		ls.res.touchState(st)
	}
	if ls.progress {
		ls.s.update(false, func(st *Status) { st.Updated += len(states) })
	}
	return nil
}
