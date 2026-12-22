// Package scanner walks the libraries, reads tags and keeps the database in sync
// (quick/full scans, scheduled scans, targeted rescans after file edits).
//
// Concurrency model:
//   - Run/Start execute one scan at a time (ErrScanInProgress otherwise) and hold the library
//     lock (LockLibrary) for their whole duration, so file mutations by the manage service
//     never interleave with a scan.
//   - RescanFiles and RescanDir never take the library lock (callers that mutate files hold
//     it around the mutation and the rescan); they serialise their database work with scans
//     through an internal mutex that is always acquired after the library lock, so there is
//     no lock-order inversion.
//   - Scans stop promptly when their context is cancelled; Schedule cancels a running scan
//     when its own context ends (process shutdown).
//
// Safety: a library whose root is missing, unreadable or empty while the database still has
// tracks for it is skipped with an error instead of marking everything missing (NAS share
// offline). Sub-directories that cannot be read are excluded from missing-marking too, and
// so are links that lead out of the library root or dangle: the walker follows a link
// (symlink, Windows junction) only while it resolves inside the root, the same rule
// util.EnsureWithinRoot applies to every read and write.
//
// docs/architecture/contract.md §5.8.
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

// ErrScanInProgress is returned by Start/Run while another scan runs.
var ErrScanInProgress = errors.New("scan already in progress")

// ErrLibraryUnavailable is returned (wrapped) when a library root is missing, unreadable or
// unexpectedly empty.
var ErrLibraryUnavailable = errors.New("library unavailable")

// ErrClosed is returned by Start/Run after the scheduler has shut down.
var ErrClosed = errors.New("scanner stopped")

// Phases reported in Status.Phase.
const (
	PhaseIdle       = "idle"
	PhaseWalking    = "walking"
	PhaseReading    = "reading"
	PhaseRefreshing = "refreshing"
	PhaseDone       = "done"
	PhaseError      = "error"
)

const (
	// batchSize is the maximum number of tracks per UpsertTracks transaction.
	batchSize = 200
	// publishInterval throttles "scan" events (≤ 2/s).
	publishInterval = 500 * time.Millisecond
	// maxFailures bounds Status.Failures; Status.Errors keeps counting past it.
	maxFailures = 50
	// A scan that touched more than 1/targetedShare of the albums and artists refreshes all of
	// them: loading every track once in table order is then no slower than looking each one up
	// and holds the writer no longer (docs/architecture/contract.md §5.8). Up to targetedMin the
	// lookups are short whatever the size of the library.
	targetedShare = 3
	targetedMin   = 200
)

// Reasons reported in Failure.Reason.
const (
	FailUnsupported = "unsupported" // not a format TagLib or ffprobe can read, or a corrupt file
	FailPermission  = "permission"  // the file cannot be opened for reading
	FailMissing     = "missing"     // the file disappeared during the scan
	FailUnreadable  = "unreadable"  // any other read error (the server log has it in full)
	// FailWrongExtension: the content is another audio format than the extension says
	// (Failure.Format names the extension that format uses).
	FailWrongExtension = "wrongExtension"
	FailSave           = "saveFailed" // the track could not be written to the database
	FailLibrary        = "library"    // the whole library was skipped (Status.LastError says why)
)

// Failure is a file, or a whole library, that a scan could not index. It carries no raw
// error: those can name host paths and are logged in full instead.
type Failure struct {
	LibraryID int64  `json:"libraryId"`
	Path      string `json:"path"` // library-relative; "" for FailLibrary
	Reason    string `json:"reason"`
	Format    string `json:"format"` // for FailWrongExtension: the extension the content needs, such as "flac"
}

// Options selects what to scan.
type Options struct {
	Full      bool  // re-read every file (otherwise only new/changed files)
	LibraryID int64 // 0 = all libraries
}

// Status is the scanner progress (the "scan" event payload and GET /api/admin/scan).
type Status struct {
	Scanning   bool   `json:"scanning"`
	Full       bool   `json:"full"`
	LibraryID  int64  `json:"libraryId"`
	Phase      string `json:"phase"` // idle|walking|reading|refreshing|done|error
	FilesSeen  int    `json:"filesSeen"`
	Added      int    `json:"added"`
	Updated    int    `json:"updated"`
	Removed    int    `json:"removed"`
	Moved      int    `json:"moved"`
	Errors     int    `json:"errors"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
	LastError  string `json:"lastError"`
	// Failures lists the first maxFailures errors of the scan (never nil); Errors counts all.
	Failures []Failure `json:"failures"`
}

// fail counts an error and lists it while the list has room. Appending copies the list, so
// a published snapshot never shares an array that is still written to.
func (st *Status) fail(f Failure) {
	st.Errors++
	if len(st.Failures) < maxFailures {
		st.Failures = append(slices.Clip(st.Failures), f)
	}
}

// Scanner scans libraries.
type Scanner struct {
	st  *store.Store
	bus *events.Bus
	cfg *config.Config

	libLock chan struct{} // library lock (semaphore of 1): file mutations (manage) and scans
	dbMu    sync.Mutex    // serialises the DB work of scans and targeted rescans

	running atomic.Bool
	workers int

	mu          sync.Mutex
	status      Status
	lastPublish time.Time
	cancelRun   context.CancelFunc // cancels the running scan
	closed      bool
	done        chan struct{}
}

// New creates a scanner.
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

// settings returns the runtime settings (defaults on error).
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

// Start begins a scan in the background (detached from ctx's cancellation; it is stopped by
// the shutdown of Schedule) and returns immediately; ErrScanInProgress if one is running.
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

// Run scans synchronously.
func (s *Scanner) Run(ctx context.Context, opt Options) error {
	runCtx, err := s.begin(ctx, opt)
	if err != nil {
		return err
	}
	return s.run(runCtx, opt)
}

// begin claims the scanner and resets the status; the returned context is cancelled by
// shutdown.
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

// Status returns a snapshot of the current/last scan.
func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// update mutates the status and publishes it (throttled unless force).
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

// run performs a claimed scan.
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

// finish records the final status and publishes the "scan" and "library" events. A scan that
// left the index alone still publishes a "library" event, with a reason of its own: clients
// also show what the server reads from disk on request, which no scan tracks (the text of an
// .lrc file, the other files of a folder), and the library's scan time.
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
		if changed || err != nil { // a failed scan may have stored part of its changes
			reason = events.ReasonScan
		}
		s.bus.Publish(events.Library(reason))
	}
}

// scanAll scans the selected libraries, refreshes aggregates and covers. It reports whether
// it may have changed anything in the index besides the libraries' scan times: tracks and
// what hangs on them (counted by scanResult), picture hashes, aggregates, or the paths of
// covers, disc art and artist images.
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
	touched := newScanResult() // albums and artists of the changed tracks of every library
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

	// Songs that moved to another library (or reappeared after their library was removed)
	// keep their ids, whichever library was scanned first.
	s.update(true, func(st *Status) { st.Phase = PhaseRefreshing })
	rec, err := s.reconcile(ctx, added, vanished)
	if err != nil {
		if ctx.Err() != nil {
			return indexChanged, ctx.Err()
		}
		s.st.MarkAggregatesStale() // it may have stored part of its changes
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
		// Keep the planner statistics in step with the library (stale ones only cost speed).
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

// fewTouched reports whether refreshing only the albums and artists in res is cheaper than
// refreshing all of them.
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

// Schedule runs periodic quick scans (interval from settings.ScanInterval, re-read every
// cycle) until ctx is done; then it cancels a running scan and refuses new ones.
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

// Shutdown cancels any running scan, waits briefly for it to finish, and refuses new scans.
func (s *Scanner) Shutdown() { s.shutdown() }

// shutdown cancels a running scan, waits briefly for it and refuses new scans.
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

// LockLibrary takes the exclusive library lock (held around file mutations and scans) and
// returns the unlock function (idempotent). Do not call RescanDir/RescanFiles expecting
// them to take it: they never do.
func (s *Scanner) LockLibrary() func() {
	s.libLock <- struct{}{}
	return s.unlocker()
}

// TryLockLibrary is LockLibrary that gives up when ctx is done (e.g. while a long full scan
// holds the lock); it returns ctx.Err() then.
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
