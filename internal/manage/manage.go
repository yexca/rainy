// Package manage changes the files of the libraries: docs/architecture/contract.md §5.11.
package manage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"rainy/internal/artwork"
	"rainy/internal/config"
	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
	"rainy/internal/util"
)

type fileScanner interface {
	LockLibrary() func()
	RescanFiles(ctx context.Context, libraryID int64, relPaths []string) ([]model.Track, error)
	RescanDir(ctx context.Context, libraryID int64, relDir string) error
}

var lockTimeout = 90 * time.Second

type Service struct {
	st  *store.Store
	sc  fileScanner
	art *artwork.Service
	bus *events.Bus
	cfg *config.Config

	encMu    sync.Mutex
	encCache map[string]encCacheEntry

	doctor doctorState

	downloader Downloader
	online     OnlineSource
	dls        *downloads

	rescanMu     sync.Mutex
	rescanClosed bool
	rescanCtx    context.Context
	rescanCancel context.CancelFunc
	rescanWG     sync.WaitGroup

	stageMu sync.Mutex // guards the staging directory
}

func New(st *store.Store, sc *scanner.Scanner, art *artwork.Service, bus *events.Bus, cfg *config.Config) *Service {
	removeStaleWork(cfg.TmpDir())
	removeStaleStaging(cfg.StagingDir())
	return newService(st, sc, art, bus, cfg)
}

// The names upload.go and online.go use in TmpDir. ytdlp.New removes "ytdlp-*", link
// download jobs included.
var staleWorkPatterns = []string{"upload-*", "online-job-*"}

func removeStaleWork(tmpDir string) {
	for _, pattern := range staleWorkPatterns {
		stale, _ := filepath.Glob(filepath.Join(tmpDir, pattern))
		for _, p := range stale {
			if err := os.RemoveAll(p); err != nil {
				slog.Warn("manage: removing leftover staging data", "name", filepath.Base(p), "err", err)
			}
		}
	}
}

func newService(st *store.Store, sc fileScanner, art *artwork.Service, bus *events.Bus, cfg *config.Config) *Service {
	rctx, rcancel := context.WithCancel(context.Background())
	return &Service{
		st: st, sc: sc, art: art, bus: bus, cfg: cfg,
		encCache: map[string]encCacheEntry{}, dls: newDownloads(),
		rescanCtx: rctx, rescanCancel: rcancel,
	}
}

func (s *Service) CloseRescans() {
	s.rescanMu.Lock()
	s.rescanClosed = true
	cancel := s.rescanCancel
	s.rescanMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.rescanWG.Wait()
}

type TagMap = map[string][]string

type ItemError struct {
	TrackID string `json:"trackId"`
	Path    string `json:"path"`
	Error   string `json:"error"`
}

type BatchResult struct {
	Updated  []model.Track `json:"updated"`
	Errors   []ItemError   `json:"errors"`
	Untagged []string      `json:"untagged,omitempty"`

	errs []error
}

func newBatch() *BatchResult { return &BatchResult{Updated: []model.Track{}, Errors: []ItemError{}} }

func (b *BatchResult) fail(trackID, path string, err error) {
	b.Errors = append(b.Errors, ItemError{TrackID: trackID, Path: path, Error: errorText(err)})
	b.errs = append(b.errs, err)
}

func (b *BatchResult) failure() error {
	if len(b.Updated) > 0 || len(b.errs) == 0 {
		return nil
	}
	for _, err := range b.errs {
		if !IsReadonly(err) {
			return nil
		}
	}
	var re *ReadonlyError
	if errors.As(b.errs[0], &re) {
		return re
	}
	return &ReadonlyError{Err: b.errs[0]}
}

type Change struct {
	Old []string `json:"old"`
	New []string `json:"new"`
}

func (s *Service) settings(ctx context.Context) model.Settings {
	def := model.DefaultSettings(s.cfg.ScanInterval)
	set, err := s.st.GetSettings(ctx, def)
	if err != nil {
		slog.Error("manage: reading settings, using defaults", "err", err)
		return def
	}
	return set
}

func (s *Service) organize(ctx context.Context, requested *bool) bool {
	if requested != nil {
		return *requested
	}
	return s.settings(ctx).OrganizeByTags
}

type libraries struct {
	st *store.Store
	m  map[int64]*model.Library
}

func (s *Service) libs() *libraries { return &libraries{st: s.st, m: map[int64]*model.Library{}} }

func (l *libraries) get(ctx context.Context, id int64) (*model.Library, error) {
	if lib, ok := l.m[id]; ok {
		return lib, nil
	}
	lib, err := l.st.GetLibrary(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("%w: library %d does not exist", store.ErrInvalid, id)
	}
	if err != nil {
		return nil, err
	}
	l.m[id] = lib
	return lib, nil
}

func libPath(root, rel string) (string, error) {
	abs, err := util.SafeJoin(root, rel)
	if err != nil {
		return "", err
	}
	if err := util.EnsureWithinRoot(root, abs); err != nil {
		if errors.Is(err, util.ErrUnsafePath) {
			return "", err
		}
		return "", fmt.Errorf("%w: the library folder is not accessible", store.ErrConflict)
	}
	return abs, nil
}

func (s *Service) lock(ctx context.Context) (func(), error) {
	ch := make(chan func(), 1)
	go func() { ch <- s.sc.LockLibrary() }()
	timer := time.NewTimer(lockTimeout)
	defer timer.Stop()
	abandon := func() {
		go func() { (<-ch)() }() // the goroutine above still gets the lock: release it then
	}
	select {
	case unlock := <-ch:
		return unlock, nil
	case <-ctx.Done():
		abandon()
		return nil, ctx.Err()
	case <-timer.C:
		abandon()
		return nil, fmt.Errorf("%w: the library is busy (a scan is running); try again when it has finished", store.ErrConflict)
	}
}

func (s *Service) rescan(ctx context.Context, libraryID int64, paths []string) {
	if len(paths) == 0 {
		return
	}
	if _, err := s.sc.RescanFiles(ctx, libraryID, paths); err != nil {
		slog.Warn("manage: rescanning changed files", "library", libraryID, "files", len(paths), "err", err)
	}
}

func (s *Service) tracksByID(ctx context.Context, ids []string, userID string) []model.Track {
	if len(ids) == 0 {
		return []model.Track{}
	}
	ts, err := s.st.GetTracks(ctx, ids, userID)
	if err != nil {
		slog.Warn("manage: loading tracks", "err", err)
		return []model.Track{}
	}
	return ts
}

func (s *Service) logEdit(ctx context.Context, u *model.User, action, trackID, path string, details any) {
	e := &model.EditLogEntry{Action: action, TrackID: trackID, Path: path}
	if u != nil {
		e.UserID, e.Username = u.ID, u.Username
	}
	if details != nil {
		b, err := json.Marshal(details)
		if err == nil {
			e.Details = b
		}
	}
	if err := s.st.AddEditLog(ctx, e); err != nil {
		slog.Error("manage: writing edit log", "action", action, "err", err)
	}
}

func (s *Service) publish(reason string) {
	if s.bus != nil {
		s.bus.Publish(events.Library(reason))
	}
}

func (s *Service) refreshAggregates(ctx context.Context, albumIDs, artistIDs []string) {
	if len(albumIDs) > 0 {
		if err := s.st.RefreshAlbums(ctx, albumIDs); err != nil {
			slog.Warn("manage: refreshing albums", "err", err)
		}
	}
	if len(artistIDs) > 0 {
		if err := s.st.RefreshArtists(ctx, artistIDs); err != nil {
			slog.Warn("manage: refreshing artists", "err", err)
		}
	}
	if err := s.st.RefreshGenres(ctx); err != nil {
		slog.Warn("manage: refreshing genres", "err", err)
	}
}

func dedupe(v []string) []string {
	seen := make(map[string]bool, len(v))
	out := make([]string, 0, len(v))
	for _, s := range v {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

const maxBatch = 5000

func checkBatch(n int, what string) error {
	if n == 0 {
		return fmt.Errorf("%w: no %s given", store.ErrInvalid, what)
	}
	if n > maxBatch {
		return fmt.Errorf("%w: too many %s (max %d per request)", store.ErrInvalid, what, maxBatch)
	}
	return nil
}
