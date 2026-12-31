// Package scanner keeps the database in sync with the files of the libraries: docs/architecture/contract.md §5.8.
package scanner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"rainy/internal/config"
	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

var ErrScanInProgress = errors.New("scan already in progress")

var ErrLibraryUnavailable = errors.New("library unavailable")

var ErrClosed = errors.New("scanner stopped")

const (
	PhaseIdle       = "idle"
	PhaseWalking    = "walking"
	PhaseReading    = "reading"
	PhaseRefreshing = "refreshing"
	PhaseDone       = "done"
	PhaseError      = "error"
)

const (
	batchSize       = 200
	publishInterval = 500 * time.Millisecond
	maxFailures     = 50
	targetedShare   = 3
	targetedMin     = 200
)

const (
	FailUnsupported    = "unsupported"
	FailPermission     = "permission"
	FailMissing        = "missing"
	FailUnreadable     = "unreadable"
	FailWrongExtension = "wrongExtension"
	FailSave           = "saveFailed"
	FailLibrary        = "library"
)

type Failure struct {
	LibraryID int64  `json:"libraryId"`
	Path      string `json:"path"`
	Reason    string `json:"reason"`
	Format    string `json:"format"`
}

type Options struct {
	Full      bool
	LibraryID int64
}

type Status struct {
	Scanning   bool      `json:"scanning"`
	Full       bool      `json:"full"`
	LibraryID  int64     `json:"libraryId"`
	Phase      string    `json:"phase"`
	FilesSeen  int       `json:"filesSeen"`
	Added      int       `json:"added"`
	Updated    int       `json:"updated"`
	Removed    int       `json:"removed"`
	Moved      int       `json:"moved"`
	Errors     int       `json:"errors"`
	StartedAt  int64     `json:"startedAt"`
	FinishedAt int64     `json:"finishedAt"`
	LastError  string    `json:"lastError"`
	Failures   []Failure `json:"failures"`
}

// Clip makes append copy: a published snapshot must not share an array that is still written to.
func (st *Status) fail(f Failure) {
	st.Errors++
	if len(st.Failures) < maxFailures {
		st.Failures = append(slices.Clip(st.Failures), f)
	}
}

type Scanner struct {
	st  *store.Store
	bus *events.Bus
	cfg *config.Config

	libLock chan struct{} // always taken before dbMu
	dbMu    sync.Mutex    // serialises the database work of scans and rescans

	running atomic.Bool
	workers int

	mu          sync.Mutex
	status      Status
	lastPublish time.Time
	cancelRun   context.CancelFunc
	closed      bool
	done        chan struct{}
}

func New(st *store.Store, bus *events.Bus, cfg *config.Config) *Scanner {
	return &Scanner{
		st:      st,
		bus:     bus,
		cfg:     cfg,
		libLock: make(chan struct{}, 1),
		workers: max(1, runtime.NumCPU()),
		status:  Status{Phase: PhaseIdle, Failures: []Failure{}},
	}
}

func (s *Scanner) settings(ctx context.Context) model.Settings {
	var interval time.Duration
	if s.cfg != nil {
		interval = s.cfg.ScanInterval
	}
	def := model.DefaultSettings(interval)
	set, err := s.st.GetSettings(ctx, def)
	if err != nil {
		slog.Warn("scanner: reading settings, using defaults", "err", err)
		return def
	}
	return set
}

func (s *Scanner) Start(ctx context.Context, opt Options) error {
	runCtx, err := s.begin(context.WithoutCancel(ctx), opt)
	if err != nil {
		return err
	}
	go func() {
		if err := s.run(runCtx, opt); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("scan failed", "err", err)
		}
	}()
	return nil
}

func (s *Scanner) Run(ctx context.Context, opt Options) error {
	runCtx, err := s.begin(ctx, opt)
	if err != nil {
		return err
	}
	return s.run(runCtx, opt)
}

func (s *Scanner) begin(ctx context.Context, opt Options) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	if !s.running.CompareAndSwap(false, true) {
		return nil, ErrScanInProgress
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancelRun = cancel
	s.done = make(chan struct{})
	s.status = Status{Scanning: true, Full: opt.Full, LibraryID: opt.LibraryID, Phase: PhaseWalking, StartedAt: util.NowMs(), Failures: []Failure{}}
	s.publishLocked(true)
	return runCtx, nil
}

func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Scanner) update(force bool, fn func(*Status)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.status)
	s.publishLocked(force)
}

func (s *Scanner) publishLocked(force bool) {
	if s.bus == nil {
		return
	}
	now := time.Now()
	if !force && now.Sub(s.lastPublish) < publishInterval {
		return
	}
	s.lastPublish = now
	s.bus.Publish(events.Event{Type: events.TypeScan, Data: s.status})
}

func (s *Scanner) run(ctx context.Context, opt Options) (err error) {
	defer func() {
		s.mu.Lock()
		s.cancelRun()
		s.cancelRun = nil
		close(s.done)
		s.running.Store(false)
		s.mu.Unlock()
	}()

	unlock, err := s.lockLibraryCtx(ctx)
	if err != nil {
		s.finish(false, err)
		return err
	}
	defer unlock()
	s.dbMu.Lock()
	defer s.dbMu.Unlock()

	start := time.Now()
	changed, err := s.scanAll(ctx, opt)
	s.finish(changed, err)
	st := s.Status()
	attrs := []any{"full", opt.Full, "files", st.FilesSeen, "added", st.Added, "updated", st.Updated,
		"removed", st.Removed, "moved", st.Moved, "errors", st.Errors, "elapsed", time.Since(start).Round(time.Millisecond)}
	switch {
	case errors.Is(err, context.Canceled):
		slog.Info("scan cancelled", attrs...)
	case err != nil:
		slog.Error("scan finished with errors", append(attrs, "err", err)...)
	default:
		slog.Info("scan finished", attrs...)
	}
	return err
}

func (s *Scanner) finish(changed bool, err error) {
	s.update(true, func(st *Status) {
		st.Scanning = false
		st.FinishedAt = util.NowMs()
		st.Phase = PhaseDone
		if err != nil {
			st.Phase = PhaseError
			st.LastError = err.Error()
		}
	})
	if s.bus != nil && !errors.Is(err, context.Canceled) {
		reason := events.ReasonScanUnchanged
		if changed || err != nil {
			reason = events.ReasonScan
		}
		s.bus.Publish(events.Library(reason))
	}
}

func (s *Scanner) scanAll(ctx context.Context, opt Options) (indexChanged bool, err error) {
	libs, err := s.st.ListLibraries(ctx)
	if err != nil {
		return indexChanged, fmt.Errorf("listing libraries: %w", err)
	}
	if opt.LibraryID != 0 {
		var sel []model.Library
		for _, l := range libs {
			if l.ID == opt.LibraryID {
				sel = append(sel, l)
			}
		}
		if len(sel) == 0 {
			return indexChanged, fmt.Errorf("library %d: %w", opt.LibraryID, store.ErrNotFound)
		}
		libs = sel
	}
	set := s.settings(ctx)
	cache := newDirCache()
	var errs []error
	changed := false
	touched := newScanResult()
	refreshed := false
	defer s.staleUnless(&refreshed)
	var scanned []int64
	var added, vanished []string
	failed := map[int64]bool{}
	for _, lib := range libs {
		if err := ctx.Err(); err != nil {
			return indexChanged, err
		}
		ls := &libScan{s: s, lib: lib, full: opt.Full, set: set, cache: cache, progress: true}
		res, err := ls.scan(ctx, "")
		if err != nil {
			if ctx.Err() != nil {
				return indexChanged, ctx.Err()
			}
			slog.Error("scanning library", "library", lib.Name, "path", lib.Path, "err", err)
			s.update(true, func(st *Status) {
				st.fail(Failure{LibraryID: lib.ID, Reason: FailLibrary})
				st.LastError = err.Error()
			})
			failed[lib.ID] = true
			errs = append(errs, fmt.Errorf("library %q: %w", lib.Name, err))
			continue
		}
		changed = changed || res.changed()
		touched.merge(res)
		indexChanged = indexChanged || res.coverHashes > 0
		scanned = append(scanned, lib.ID)
		added = append(added, res.addedIDs...)
		vanished = append(vanished, res.vanishedIDs...)
	}

	s.update(true, func(st *Status) { st.Phase = PhaseRefreshing })
	rec, err := s.reconcile(ctx, added, vanished)
	if err != nil {
		if ctx.Err() != nil {
			return indexChanged, ctx.Err()
		}
		s.st.MarkAggregatesStale()
		errs = append(errs, fmt.Errorf("reconciling moved files: %w", err))
	}
	rec.apply(&touched)
	if rec.moved() > 0 {
		changed = true
		s.update(true, rec.count)
	}
	all := opt.Full || s.st.AggregatesStale(ctx)
	needRefresh := changed || all
	indexChanged = indexChanged || needRefresh
	if needRefresh {
		refresh := s.st.RefreshAll
		if !all && s.fewTouched(ctx, &touched) {
			refresh = func(ctx context.Context) error { return s.refreshAggregates(ctx, &touched) }
		}
		if err := refresh(ctx); err != nil {
			return indexChanged, errors.Join(append(errs, fmt.Errorf("refreshing aggregates: %w", err))...)
		}
		if err := s.st.DB().Optimize(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("optimizing database after scan", "err", err)
		}
	}
	refreshed = true
	if err := ctx.Err(); err != nil {
		return indexChanged, err
	}
	covers, err := s.updateCovers(ctx, nil, set, cache, failed)
	indexChanged = indexChanged || covers
	if err != nil {
		errs = append(errs, fmt.Errorf("updating covers: %w", err))
	}
	now := util.NowMs()
	for _, id := range scanned {
		if err := s.st.SetLibraryScanned(ctx, id, now); err != nil && !errors.Is(err, store.ErrNotFound) {
			errs = append(errs, err)
		}
	}
	return indexChanged, errors.Join(errs...)
}

func (s *Scanner) fewTouched(ctx context.Context, res *scanResult) bool {
	n := len(res.albums) + len(res.artists)
	if n <= targetedMin {
		return true
	}
	var stored int
	if err := s.st.DB().R.GetContext(ctx, &stored,
		`SELECT (SELECT COUNT(*) FROM albums) + (SELECT COUNT(*) FROM artists)`); err != nil {
		slog.Warn("scanner: counting albums and artists", "err", err)
		return false
	}
	return n*targetedShare <= stored
}

func (s *Scanner) Schedule(ctx context.Context) {
	last := time.Now()
	for {
		interval := s.settings(ctx).ScanIntervalDuration()
		check := time.Minute
		if interval > 0 {
			check = min(max(interval/4, time.Second), time.Minute)
		}
		timer := time.NewTimer(check)
		select {
		case <-ctx.Done():
			timer.Stop()
			s.shutdown()
			return
		case <-timer.C:
		}
		interval = s.settings(ctx).ScanIntervalDuration()
		if interval <= 0 {
			continue
		}
		ref := last
		if fin := s.Status().FinishedAt; fin > 0 && time.UnixMilli(fin).After(ref) {
			ref = time.UnixMilli(fin)
		}
		if time.Since(ref) < interval {
			continue
		}
		last = time.Now()
		switch err := s.Run(ctx, Options{}); {
		case err == nil, errors.Is(err, ErrScanInProgress), errors.Is(err, context.Canceled):
		default:
			slog.Warn("scheduled scan", "err", err)
		}
	}
}

func (s *Scanner) Shutdown() { s.shutdown() }

func (s *Scanner) shutdown() {
	s.mu.Lock()
	s.closed = true
	cancel, done := s.cancelRun, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			slog.Warn("scanner: scan did not stop within 10s")
		}
	}
}

func (s *Scanner) LockLibrary() func() {
	s.libLock <- struct{}{}
	return s.unlocker()
}

func (s *Scanner) TryLockLibrary(ctx context.Context) (func(), error) {
	return s.lockLibraryCtx(ctx)
}

func (s *Scanner) lockLibraryCtx(ctx context.Context) (func(), error) {
	select {
	case s.libLock <- struct{}{}:
		return s.unlocker(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Scanner) unlocker() func() {
	var once sync.Once
	return func() { once.Do(func() { <-s.libLock }) }
}
