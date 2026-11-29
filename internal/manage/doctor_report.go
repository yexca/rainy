package manage

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"rainy/internal/store"
	"rainy/internal/util"
)

// The library doctor checks the library only when asked (CheckIssues) and keeps the result
// of the last check of every library scope in memory. The summary and the issue lists are
// read from that report, so opening the doctor costs nothing. Listing a page re-checks the
// issues on it against the library and drops the ones fixed since (by the doctor's actions
// or elsewhere), so lists and counts shrink as problems are fixed; problems that appear
// after a check wait for the next one. Reports do not survive a restart.

const (
	// doctorTimeout bounds one check.
	doctorTimeout = 15 * time.Minute
	// maxDoctorReports bounds the reports kept, one per library scope that ran a check.
	maxDoctorReports = 16
)

// IssueReport is the state of the library doctor in one library scope
// (GET /api/manage/issues/summary, POST /api/manage/issues/check).
type IssueReport struct {
	// CheckedAt is when the last check finished (unix ms); nil before the first check.
	CheckedAt *int64 `json:"checkedAt"`
	// Counts holds the open issues of every type; nil before the first check.
	Counts map[string]int `json:"counts"`
	// Running is true while a check runs.
	Running bool `json:"running"`
}

// doctorReport is the result of one check. Its lists are in display order; pages replace
// them with pruned copies (never changing one in place), so they are guarded by mu, which is
// only held to read or swap a list, never across a query or a file read (prunePage).
type doctorReport struct {
	mu           sync.Mutex
	checkedAt    int64
	missingTags  []string // track ids, path order
	noCover      []string // album ids, sort-name order
	missingFiles []string // track ids, path order
	dups         [][]string
	albumDups    []albumDupGroup
	encoding     []EncodingFix
}

func (r *doctorReport) counts() map[string]int {
	return map[string]int{
		IssueMissingTags:  len(r.missingTags),
		IssueNoCover:      len(r.noCover),
		IssueDuplicates:   len(r.dups),
		IssueAlbumDupes:   len(r.albumDups),
		IssueMissingFiles: len(r.missingFiles),
		IssueEncoding:     len(r.encoding),
	}
}

type doctorRun struct {
	done chan struct{}
	err  error // set before done is closed
}

// doctorState holds the reports and the running checks, keyed by library scope.
type doctorState struct {
	mu      sync.Mutex
	reports map[string]*doctorReport
	runs    map[string]*doctorRun
}

// doctorKey identifies ctx's library scope: the tracks it can read.
func doctorKey(ctx context.Context) string { return store.TracksFrom(ctx) }

// report returns the last report of ctx's library scope, or nil.
func (s *Service) report(ctx context.Context) *doctorReport {
	s.doctor.mu.Lock()
	defer s.doctor.mu.Unlock()
	return s.doctor.reports[doctorKey(ctx)]
}

// IssueReport returns the state of the doctor in ctx's library scope without checking.
func (s *Service) IssueReport(ctx context.Context) *IssueReport {
	key := doctorKey(ctx)
	s.doctor.mu.Lock()
	rep, running := s.doctor.reports[key], s.doctor.runs[key] != nil
	s.doctor.mu.Unlock()
	out := &IssueReport{Running: running}
	if rep != nil {
		rep.mu.Lock()
		at := rep.checkedAt
		out.CheckedAt, out.Counts = &at, rep.counts()
		rep.mu.Unlock()
	}
	return out
}

// CheckIssues checks ctx's library scope, keeps the result and returns it. A check already
// running in that scope is joined rather than started twice. The check goes on when ctx
// ends (leaving the page does not waste it) and stops with the service.
func (s *Service) CheckIssues(ctx context.Context) (*IssueReport, error) {
	key := doctorKey(ctx)
	s.doctor.mu.Lock()
	run := s.doctor.runs[key]
	if run == nil {
		run = &doctorRun{done: make(chan struct{})}
		if s.doctor.runs == nil {
			s.doctor.runs = map[string]*doctorRun{}
		}
		s.doctor.runs[key] = run
		go s.runCheck(context.WithoutCancel(ctx), key, run)
	}
	s.doctor.mu.Unlock()
	select {
	case <-run.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if run.err != nil {
		return nil, run.err
	}
	return s.IssueReport(ctx), nil
}

func (s *Service) runCheck(ctx context.Context, key string, run *doctorRun) {
	ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
	defer cancel()
	stop := context.AfterFunc(s.rescanCtx, cancel) // service shutdown
	defer stop()
	start := time.Now()
	rep, err := s.checkAll(ctx)
	s.doctor.mu.Lock()
	delete(s.doctor.runs, key)
	if err == nil {
		rep.checkedAt = util.NowMs()
		if s.doctor.reports == nil {
			s.doctor.reports = map[string]*doctorReport{}
		}
		s.doctor.reports[key] = rep
		for len(s.doctor.reports) > maxDoctorReports {
			oldest, at := "", int64(0)
			for k, r := range s.doctor.reports {
				if oldest == "" || r.checkedAt < at {
					oldest, at = k, r.checkedAt
				}
			}
			delete(s.doctor.reports, oldest)
		}
	}
	run.err = err
	s.doctor.mu.Unlock()
	close(run.done)
	if err != nil {
		slog.Warn("manage: library doctor check failed", "err", err)
		return
	}
	slog.Debug("manage: library doctor check", "took", time.Since(start).Round(time.Millisecond))
}

// checkAll runs every check, the independent ones in parallel.
func (s *Service) checkAll(ctx context.Context) (*doctorReport, error) {
	rep := &doctorReport{}
	tracks, albums := store.TracksFrom(ctx)+" tracks", store.AlbumsFrom(ctx)+" albums"
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		rep.missingTags, err = s.selectIDs(ctx, tracks, missingTagsWhere, "path, id", nil)
		return wrapCheck(IssueMissingTags, err)
	})
	g.Go(func() (err error) {
		rep.noCover, err = s.selectIDs(ctx, albums, noCoverWhere, "sort_name, id", nil)
		return wrapCheck(IssueNoCover, err)
	})
	g.Go(func() (err error) {
		rep.missingFiles, err = s.selectIDs(ctx, tracks, missingFilesWhere, "path, id", nil)
		return wrapCheck(IssueMissingFiles, err)
	})
	g.Go(func() error {
		rows, err := s.dupRows(ctx, nil)
		if err != nil {
			return wrapCheck(IssueDuplicates, err)
		}
		rep.dups = duplicateClusters(rows)
		rep.albumDups = albumDuplicates(rows, dupIndex(rep.dups))
		return nil
	})
	g.Go(func() (err error) {
		rep.encoding, err = s.encodingIssues(ctx)
		return wrapCheck(IssueEncoding, err)
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return rep, nil
}

func wrapCheck(typ string, err error) error {
	if err != nil {
		return fmt.Errorf("checking %s: %w", typ, err)
	}
	return nil
}

// selectIDs returns the ids of the rows of from (a table expression with an id column)
// matching where: every such row in order, or with ids != nil those of ids.
func (s *Service) selectIDs(ctx context.Context, from, where, order string, ids []string) ([]string, error) {
	r := s.st.DB().R
	if ids == nil {
		var out []string
		err := r.SelectContext(ctx, &out, `SELECT id FROM `+from+` WHERE `+where+` ORDER BY `+order)
		return out, err
	}
	var out []string
	for chunk := range slices.Chunk(ids, idChunk) {
		var part []string
		if err := r.SelectContext(ctx, &part, `SELECT id FROM `+from+` WHERE (`+where+`) AND id IN (`+marks(len(chunk))+`)`,
			anyOf(chunk)...); err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	return out, nil
}

// idChunk bounds the ids bound in one query.
const idChunk = 500

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func anyOf(v []string) []any {
	out := make([]any, len(v))
	for i, s := range v {
		out[i] = s
	}
	return out
}

// keepIDs returns, for each id of batch, itself when it is in still and nothing otherwise.
func keepIDs(batch, still []string) [][]string {
	ok := make(map[string]bool, len(still))
	for _, id := range still {
		ok[id] = true
	}
	out := make([][]string, len(batch))
	for i, id := range batch {
		if ok[id] {
			out[i] = []string{id}
		}
	}
	return out
}

// prunePage pages *list, one of rep's lists, with pruned and keeps the pruned list. It
// verifies without holding rep.mu, so the summary and other pages are not held up by a slow
// page; when another page replaced *list meanwhile, that list is kept and this page is
// returned as verified. It returns the page and the number of entries now listed.
func prunePage[T any](rep *doctorReport, list *[]T, offset, limit int, verify func([]T) ([][]T, error)) ([]T, int, error) {
	rep.mu.Lock()
	snap := *list
	rep.mu.Unlock()
	next, page, err := pruned(snap, offset, limit, verify)
	if err != nil {
		return nil, 0, err
	}
	rep.mu.Lock()
	defer rep.mu.Unlock()
	if sameSlice(*list, snap) {
		*list = next
	}
	return page, len(*list), nil
}

// sameSlice reports whether a and b are the same slice (same backing array and length).
func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// pruned returns a page of list starting at offset. It re-checks the entries from offset on
// in batches with verify, which returns what each entry is now (nothing once fixed; it may
// also shrink or split), until limit entries are found or the list ends, and returns the
// list with the checked entries replaced. Entries before offset are left alone: they were
// on the pages already shown.
func pruned[T any](list []T, offset, limit int, verify func([]T) ([][]T, error)) ([]T, []T, error) {
	if offset >= len(list) {
		return list, nil, nil
	}
	if limit <= 0 {
		limit = len(list)
	}
	var page []T
	i := offset
	for i < len(list) && len(page) < limit {
		batch := list[i:min(len(list), i+limit-len(page))]
		now, err := verify(batch)
		if err != nil {
			return list, nil, err
		}
		for _, e := range now {
			page = append(page, e...)
		}
		i += len(batch)
	}
	out := slices.Concat(list[:offset], page, list[i:])
	return out, page[:min(limit, len(page))], nil
}
