package scanner

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"rainy/internal/cue"
	"rainy/internal/lyrics"
	"rainy/internal/model"
)

// MaxCueSize bounds the cue sheets the scanner reads.
const MaxCueSize = 256 << 10

// cueFile is the sidecar cue sheet of an audio file.
type cueFile struct {
	abs string // "" = none
	sig string // "<size>:<mtime ms>"; changes when the sheet changes
}

// segmentsSig identifies the segments indexed from sheet c for a file of durationSec
// (tracks.segments_sig): "<size>:<mtime ms>:<duration ms>", "" without a sheet. Segments are
// cut at the file's end, so a new duration re-indexes them too.
func segmentsSig(c cueFile, durationSec float64) string {
	if c.abs == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", c.sig, int64(math.Round(durationSec*1000)))
}

func statCue(p string) cueFile {
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return cueFile{}
	}
	return cueFile{abs: p, sig: fmt.Sprintf("%d:%d", fi.Size(), fi.ModTime().UnixMilli())}
}

// cueName picks the sidecar sheet of the audio file with base name base among names (the
// directory's *.cue entries in name order): "<base>.cue", else the first whose name matches it
// case-insensitively ("Song.Cue", "SONG.CUE"), as manage finds the sheet it writes. "" = none.
func cueName(base string, names []string) string {
	want := base + ".cue"
	if slices.Contains(names, want) {
		return want
	}
	for _, n := range names {
		if strings.EqualFold(n, want) {
			return n
		}
	}
	return ""
}

// dirCue returns the sidecar of the audio file with base name base in dirAbs, whose entries
// named *.cue (in any case) are names, in name order.
func dirCue(dirAbs, base string, names []string) cueFile {
	if n := cueName(base, names); n != "" {
		return statCue(filepath.Join(dirAbs, n))
	}
	return cueFile{}
}

// CuePath returns the sidecar cue sheet of an audio file (<basename>.cue, else one whose name
// matches it case-insensitively), or "" when there is none.
func CuePath(audioAbs string) string {
	return cueOf(audioAbs).abs
}

func cueOf(audioAbs string) cueFile {
	dir, name := filepath.Split(audioAbs)
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if c := statCue(filepath.Join(dir, base+".cue")); c.abs != "" {
		return c
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return cueFile{}
	}
	var names []string
	for _, e := range entries {
		if strings.EqualFold(filepath.Ext(e.Name()), ".cue") {
			names = append(names, e.Name())
		}
	}
	return dirCue(dir, base, names)
}

// ReadCue reads and decodes a cue sheet (at most MaxCueSize bytes).
func ReadCue(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, MaxCueSize+1))
	if err != nil {
		return "", err
	}
	if len(b) > MaxCueSize {
		return "", fmt.Errorf("cue sheet larger than %d KiB", MaxCueSize>>10)
	}
	return strings.ReplaceAll(lyrics.DecodeText(b), "\r\n", "\n"), nil
}

// SheetSegments turns a parsed sheet into the segments of a file of durationSec seconds: an
// open end becomes the end of the file, ends past it are cut there, and segments left empty
// are dropped. A sheet that does not describe exactly one file has no segments, and neither
// does a file of unknown length: its last song would have no end (segments_sig holds the
// duration, so the sheet is read again once the length is known).
func SheetSegments(sh cue.Sheet, durationSec float64) []model.Segment {
	segs := []model.Segment{}
	dur := int64(math.Round(durationSec * 1000))
	if sh.Files != 1 || dur <= 0 {
		return segs
	}
	for _, s := range sh.Segments {
		end := s.EndMs
		if end < 0 || end > dur {
			end = dur
		}
		if end <= s.StartMs {
			continue
		}
		segs = append(segs, model.Segment{StartMs: s.StartMs, EndMs: end, Title: s.Title, Artist: s.Performer})
	}
	return segs
}

// segmentJob is a track whose segments may be out of date.
type segmentJob struct {
	id       string
	sig      string // stored segments_sig
	cue      cueFile
	duration float64
}

// syncSegments re-indexes the segments of the jobs whose cue sheet or duration changed. It
// returns the ids it changed. An unreadable sheet keeps the indexed segments.
func (s *Scanner) syncSegments(ctx context.Context, jobs []segmentJob) ([]string, error) {
	var changed []string
	for _, j := range jobs {
		sig := segmentsSig(j.cue, j.duration)
		if j.sig == sig {
			continue
		}
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		segs := []model.Segment{}
		if j.cue.abs != "" {
			text, err := ReadCue(j.cue.abs)
			if err != nil {
				slog.Warn("scanner: cannot read cue sheet; its segments are left unchanged", "path", j.cue.abs, "err", err)
				continue
			}
			segs = SheetSegments(cue.Parse(text), j.duration)
		}
		if err := s.st.SetSegments(ctx, j.id, sig, segs); err != nil {
			return changed, fmt.Errorf("saving segments: %w", err)
		}
		changed = append(changed, j.id)
	}
	return changed, nil
}

// rescanSegments re-indexes the segments of the jobs (whose stored signature it loads).
func (s *Scanner) rescanSegments(ctx context.Context, jobs []segmentJob) error {
	if len(jobs) == 0 {
		return nil
	}
	ids := make([]string, len(jobs))
	for i, j := range jobs {
		ids[i] = j.id
	}
	sigs := map[string]string{}
	for _, chunk := range chunkStrings(ids, 400) {
		var rows []struct {
			ID  string `db:"id"`
			Sig string `db:"segments_sig"`
		}
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if err := s.st.DB().R.SelectContext(ctx, &rows,
			`SELECT id, segments_sig FROM tracks WHERE id IN (`+placeholders(len(chunk))+`)`, args...); err != nil {
			return fmt.Errorf("loading segment signatures: %w", err)
		}
		for _, r := range rows {
			sigs[r.ID] = r.Sig
		}
	}
	for i := range jobs {
		jobs[i].sig = sigs[jobs[i].id]
	}
	_, err := s.syncSegments(ctx, jobs)
	return err
}

// updateSegments re-indexes the segments of the walked files whose cue sheet or duration
// changed (after their tracks were written, so new and moved files have their rows and re-read
// ones their new duration).
func (ls *libScan) updateSegments(ctx context.Context, sub string, walked *walkResult, stored map[string]*trackState) error {
	states := stored
	for _, f := range walked.files {
		if old := stored[f.rel]; ls.full || old == nil || old.Missing || old.Size != f.size || old.Mtime != f.mtime {
			var err error
			if states, err = ls.s.loadStates(ctx, ls.lib.ID, sub); err != nil {
				return err
			}
			break
		}
	}
	var jobs []segmentJob
	byID := map[string]*trackState{}
	// Only a sheet change of a track the scan left alone is an update of its own; added,
	// moved and re-read tracks are already counted.
	own := map[string]bool{}
	for _, f := range walked.files {
		st := states[f.rel].fileState()
		if st == nil || st.SegmentsSig == segmentsSig(f.cue, st.Duration) {
			continue
		}
		jobs = append(jobs, segmentJob{id: st.ID, sig: st.SegmentsSig, cue: f.cue, duration: st.Duration})
		byID[st.ID] = st
		if old := stored[f.rel]; old != nil && old.ID == st.ID && !old.Missing && old.Size == f.size && old.Mtime == f.mtime {
			own[st.ID] = true
		}
	}
	changed, err := ls.s.syncSegments(ctx, jobs)
	n := 0
	for _, id := range changed {
		ls.res.touchState(byID[id])
		if own[id] {
			n++
		}
	}
	ls.res.updated += n
	if ls.progress && n > 0 {
		ls.s.update(false, func(st *Status) { st.Updated += n })
	}
	return err
}
