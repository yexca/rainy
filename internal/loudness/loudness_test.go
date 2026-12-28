package loudness

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rainy/internal/db/dbtest"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/transcode"
)

// span is a measured sound span: rows without one are measured again.
var span = model.SoundSpan{Start: 0.5, Rise: 1, Fall: 170, End: 175}

type env struct {
	*Service
	track *model.Track
	abs   string
	calls int
	// result of the fake measurement
	loudness transcode.Loudness
	err      error
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, dir := store.New(dbtest.New(t)), t.TempDir()
	lib := &model.Library{Name: "Music", Path: dir}
	if err := st.CreateLibrary(context.Background(), lib); err != nil {
		t.Fatal(err)
	}
	tracks := []model.Track{{ID: "track", LibraryID: lib.ID, Path: "a.flac", Title: "A"}}
	if err := st.UpsertTracks(context.Background(), tracks); err != nil {
		t.Fatal(err)
	}
	e := &env{track: &tracks[0], abs: filepath.Join(dir, "a.flac"), loudness: transcode.Loudness{Integrated: -10.5, Peak: 0.9, Sound: span}}
	e.write(t, "one", 1000)
	e.Service = New(Options{Store: st, Transcoder: transcode.New("")})
	e.measure = func(context.Context, string) (transcode.Loudness, error) {
		e.calls++
		return e.loudness, e.err
	}
	return e
}

func (e *env) write(t *testing.T, data string, mtime int64) {
	t.Helper()
	if err := os.WriteFile(e.abs, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(e.abs, time.UnixMilli(mtime), time.UnixMilli(mtime)); err != nil {
		t.Fatal(err)
	}
}

func (e *env) ask() (model.Loudness, error) {
	return e.Track(context.Background(), e.track, e.abs, true)
}

func TestMeasuresAFileVersionOnce(t *testing.T) {
	e := newEnv(t)
	for range 2 {
		if l, err := e.ask(); err != nil || l != (model.Loudness{Gain: -7.5, Peak: 0.9, Sound: span}) || e.calls != 1 {
			t.Fatalf("%+v, %v after %d measurements", l, err, e.calls)
		}
	}
	e.write(t, "two!", 2000)
	e.loudness = transcode.Loudness{Integrated: transcode.SilenceLUFS}
	if l, err := e.ask(); err != nil || l != (model.Loudness{}) || e.calls != 2 {
		t.Fatalf("changed, silent file: %+v, %v after %d measurements", l, err, e.calls)
	}
	if err := os.Remove(e.abs); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ask(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}

// A row of an earlier version has no sound span: the file is measured again, and keeps its
// loudness while that is not possible.
func TestMeasuresFilesWithoutASoundSpanAgain(t *testing.T) {
	e := newEnv(t)
	old := model.Loudness{Gain: -2, Peak: 1}
	if err := e.st.SetTrackLoudness(context.Background(), "track", 3, 1000, old); err != nil {
		t.Fatal(err)
	}
	e.err = transcode.ErrUnavailable
	if l, err := e.ask(); err != nil || l != old || e.calls != 1 {
		t.Fatalf("without ffmpeg: %+v, %v after %d measurements", l, err, e.calls)
	}
	e.err = errors.New("broken")
	for range 2 {
		if l, err := e.ask(); err != nil || l != old || e.calls != 2 {
			t.Fatalf("failed: %+v, %v after %d measurements", l, err, e.calls)
		}
	}
	e.failed, e.err = map[fileVersion]time.Time{}, nil
	for range 2 {
		if l, err := e.ask(); err != nil || l != (model.Loudness{Gain: -7.5, Peak: 0.9, Sound: span}) || e.calls != 3 {
			t.Fatalf("measured again: %+v, %v after %d measurements", l, err, e.calls)
		}
	}
}

func TestAnswersAStoredLoudnessWithoutMeasuring(t *testing.T) {
	defer func(d time.Duration) { slotWait = d }(slotWait)
	slotWait = 10 * time.Millisecond
	e := newEnv(t)
	old := model.Loudness{Gain: -2, Peak: 1}
	if err := e.st.SetTrackLoudness(context.Background(), "track", 3, 1000, old); err != nil {
		t.Fatal(err)
	}
	e.slot <- struct{}{} // another file is being measured
	if l, err := e.Track(context.Background(), e.track, e.abs, false); err != nil || l != old || e.calls != 0 {
		t.Fatalf("%+v, %v after %d measurements", l, err, e.calls)
	}
	if _, err := e.ask(); !errors.Is(err, ErrBusy) {
		t.Fatalf("with the sound span: %v", err)
	}
}

func TestRemembersFailures(t *testing.T) {
	e := newEnv(t)
	e.err = errors.New("broken")
	for range 2 {
		if _, err := e.ask(); !errors.Is(err, ErrUnavailable) || e.calls != 1 {
			t.Fatalf("%v after %d measurements", err, e.calls)
		}
	}
	e.write(t, "fixed", 2000)
	e.err = nil
	if _, err := e.ask(); err != nil {
		t.Fatal(err)
	}

	// A missing ffmpeg says nothing about the file.
	e.write(t, "again", 3000)
	e.err = transcode.ErrUnavailable
	_, _ = e.ask()
	e.err = nil
	if _, err := e.ask(); err != nil {
		t.Fatal(err)
	}
}

func TestDoesNotKeepAMeasurementOfAChangingFile(t *testing.T) {
	e := newEnv(t)
	e.measure = func(context.Context, string) (transcode.Loudness, error) {
		e.write(t, "replaced", 2000)
		return e.loudness, nil
	}
	if _, err := e.ask(); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := e.st.TrackLoudness(context.Background(), "track", 8, 2000); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("stored: %v", err)
	}
}

func TestOneMeasurementAtATime(t *testing.T) {
	defer func(d time.Duration) { slotWait = d }(slotWait)
	slotWait = 10 * time.Millisecond
	e := newEnv(t)
	e.slot <- struct{}{}
	if _, err := e.ask(); !errors.Is(err, ErrBusy) || e.calls != 0 {
		t.Fatalf("%v after %d measurements", err, e.calls)
	}
	<-e.slot
	if _, err := e.ask(); err != nil {
		t.Fatal(err)
	}
}

func TestReadOnlyAnswersStoredMeasurements(t *testing.T) {
	e := newEnv(t)
	e.readOnly = true
	if _, err := e.ask(); !errors.Is(err, ErrUnavailable) || e.calls != 0 {
		t.Fatalf("%v after %d measurements", err, e.calls)
	}
	if err := e.st.SetTrackLoudness(context.Background(), "track", 3, 1000, model.Loudness{Gain: -2, Peak: 1}); err != nil {
		t.Fatal(err)
	}
	if l, err := e.ask(); err != nil || l.Gain != -2 {
		t.Fatalf("%+v, %v", l, err)
	}
}
