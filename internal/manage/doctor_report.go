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

const (
	doctorTimeout    = 15 * time.Minute
	maxDoctorReports = 16
)

type IssueReport struct {
	CheckedAt *int64         `json:"checkedAt"`
	Counts    map[string]int `json:"counts"`
	Running   bool           `json:"running"`
}

// mu is held only to read or swap a list, never across a query or a file read. A list is never
// changed in place: prunePage swaps in a copy.
type doctorReport struct {
	mu           sync.Mutex
	checkedAt    int64
	missingTags  []string // track ids
	noCover      []string // album ids
	missingFiles []string // track ids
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

type doctorState struct {
	mu      sync.Mutex
	reports map[string]*doctorReport
	runs    map[string]*doctorRun
}

// The SQL of a library scope serves as its key.
func doctorKey(ctx context.Context) string { return store.TracksFrom(ctx) }

func (s *Service) report(ctx context.Context) *doctorReport {
	s.doctor.mu.Lock()
	defer s.doctor.mu.Unlock()
	return s.doctor.reports[doctorKey(ctx)]
}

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

const idChunk = 500

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func anyOf(v []string) []any {
	out := make([]any, len(v))
	for i, s := range v {
		out[i] = s
	}
	return out
}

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

// The same backing array means that no other page swapped the list meanwhile.
func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// Entries before offset are left alone: they were on the pages already shown.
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
