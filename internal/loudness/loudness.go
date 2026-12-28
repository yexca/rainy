// Package loudness measures how loud a track's file is and where its sound starts, fades and
// ends, for players that even out the loudness of files without ReplayGain tags or let one song
// pass into the next (docs/architecture/contract.md §5.22). A file is
// measured when it is first asked for and the result is kept until the file changes.
package loudness

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"sync"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/transcode"
)

// ReferenceLUFS is the ReplayGain 2.0 loudness that a gain brings a track to.
const ReferenceLUFS = -18

var (
	// ErrUnavailable means the file's loudness is unknown and is not measured: ffmpeg is
	// missing, the measurement failed, or the service only reads.
	ErrUnavailable = errors.New("loudness: unavailable")
	// ErrBusy means another measurement held the only slot for slotWait.
	ErrBusy = errors.New("loudness: another file is being measured")
)

// failureTTL is how long a failed measurement is not repeated.
const failureTTL = time.Hour

// maxFailures bounds the remembered failures.
const maxFailures = 256

var (
	// measureTimeout bounds one measurement.
	measureTimeout = 5 * time.Minute
	// slotWait is how long Track waits for the slot.
	slotWait = 30 * time.Second
)

// Options configure a Service.
type Options struct {
	Store      *store.Store
	Transcoder *transcode.Service
	ReadOnly   bool // only answer stored measurements (demo mode)
}

// Service measures one file at a time. It is safe for concurrent use.
type Service struct {
	st       *store.Store
	measure  func(ctx context.Context, path string) (transcode.Loudness, error)
	readOnly bool
	slot     chan struct{}

	mu     sync.Mutex
	failed map[fileVersion]time.Time
}

type fileVersion struct {
	trackID     string
	size, mtime int64
}

// New creates the service.
func New(o Options) *Service {
	return &Service{
		st: o.Store, measure: o.Transcoder.Loudness, readOnly: o.ReadOnly,
		slot: make(chan struct{}, 1), failed: map[fileVersion]time.Time{},
	}
}

// Track returns the loudness of t's file at abs, measuring and storing it when the version on
// disk was not measured yet. Earlier versions of Rainy did not measure the sound span: with
// sound, a file without one is measured again, and without, its stored loudness is the answer.
// A missing file yields fs.ErrNotExist.
func (s *Service) Track(ctx context.Context, t *model.Track, abs string, sound bool) (model.Loudness, error) {
	v, err := version(t.ID, abs)
	if err != nil {
		return model.Loudness{}, err
	}
	if l, err := s.known(ctx, v, sound); !errors.Is(err, errUnmeasured) {
		return l, err
	}
	wait := time.NewTimer(slotWait)
	defer wait.Stop()
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-wait.C:
		return model.Loudness{}, ErrBusy
	case <-ctx.Done():
		return model.Loudness{}, ctx.Err()
	}
	// Whoever held the slot may have measured this file.
	l, err := s.known(ctx, v, sound)
	if !errors.Is(err, errUnmeasured) {
		return l, err
	}
	l, err = s.measureFile(ctx, v, abs)
	if errors.Is(err, ErrUnavailable) {
		// Known by its loudness alone, the file still is.
		if old, oldErr := s.st.TrackLoudness(ctx, v.trackID, v.size, v.mtime); oldErr == nil {
			return old, nil
		}
	}
	return l, err
}

// measureFile measures and stores version v of the file at abs.
func (s *Service) measureFile(ctx context.Context, v fileVersion, abs string) (model.Loudness, error) {
	mctx, cancel := context.WithTimeout(ctx, measureTimeout)
	defer cancel()
	m, err := s.measure(mctx, abs)
	switch {
	case ctx.Err() != nil:
		return model.Loudness{}, ctx.Err()
	case errors.Is(err, transcode.ErrUnavailable):
		return model.Loudness{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	case err != nil:
		s.remember(v)
		slog.Warn("loudness: measurement failed", "track", v.trackID, "err", err)
		return model.Loudness{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if after, err := version(v.trackID, abs); err != nil || after != v {
		return model.Loudness{}, fmt.Errorf("%w: the file changed during the measurement", ErrUnavailable)
	}
	l := model.Loudness{Peak: m.Peak, Sound: m.Sound}
	if m.Integrated > transcode.SilenceLUFS {
		l.Gain = math.Round((ReferenceLUFS-m.Integrated)*100) / 100
	}
	if err := s.st.SetTrackLoudness(ctx, v.trackID, v.size, v.mtime, l); err != nil {
		return model.Loudness{}, fmt.Errorf("saving the loudness of %s: %w", v.trackID, err)
	}
	return l, nil
}

// errUnmeasured means a file can be measured and was not yet, or not as completely as asked for.
var errUnmeasured = errors.New("loudness: not measured")

// known returns the stored loudness of v, ErrUnavailable when it is not to be measured, or
// errUnmeasured when it is. With sound, a row without the sound span counts only where the file
// is not measured again.
func (s *Service) known(ctx context.Context, v fileVersion, sound bool) (model.Loudness, error) {
	l, err := s.st.TrackLoudness(ctx, v.trackID, v.size, v.mtime)
	final := s.readOnly || s.failedRecently(v)
	switch {
	case err == nil && (final || !sound || l.Sound.End > 0):
		return l, nil
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return model.Loudness{}, err
	case final:
		return model.Loudness{}, ErrUnavailable
	}
	return model.Loudness{}, errUnmeasured
}

func (s *Service) failedRecently(v fileVersion) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.failed[v]
	return ok && time.Since(at) < failureTTL
}

func (s *Service) remember(v fileVersion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.failed) >= maxFailures {
		clear(s.failed)
	}
	s.failed[v] = time.Now()
}

func version(trackID, abs string) (fileVersion, error) {
	fi, err := os.Stat(abs)
	if err != nil {
		return fileVersion{}, err
	}
	if !fi.Mode().IsRegular() {
		return fileVersion{}, fs.ErrNotExist
	}
	return fileVersion{trackID: trackID, size: fi.Size(), mtime: fi.ModTime().UnixMilli()}, nil
}
