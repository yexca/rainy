package manage

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"rainy/internal/cue"
	"rainy/internal/lyrics"
	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
)

const (
	minSegmentMs      = 1000
	maxSegmentText    = 500
	segmentEndSlackMs = 1000
)

const utf8BOM = "\xef\xbb\xbf"

func (s *Service) SetSegments(ctx context.Context, u *model.User, id string, segs []model.Segment) (*model.Track, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx)
	t, err := s.st.GetTrack(ctx, id, "")
	if err != nil {
		return nil, err
	}
	durMs := int64(math.Round(t.Duration * 1000))
	clean, err := validateSegments(segs, durMs)
	if err != nil {
		return nil, err
	}
	libs := s.libs()
	_, abs, err := s.trackFile(ctx, libs, t)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.Mode().IsRegular() {
		// No sidecar without its audio file.
		return nil, fmt.Errorf("%w: the file of this track is missing (%s)", store.ErrConflict, t.Path)
	}
	sheet := findSidecarExt(abs, ".cue")
	var oldText string
	if sheet != "" {
		if !isRegularFile(sheet) {
			return nil, fmt.Errorf("%w: the cue sheet %s is not a regular file (symlink?)", store.ErrConflict, filepath.Base(sheet))
		}
		if oldText, err = scanner.ReadCue(sheet); err != nil {
			return nil, fsErr(t.Path, err)
		}
		if cue.Parse(oldText).Files > 1 {
			return nil, fmt.Errorf("%w: the cue sheet %s describes several files", store.ErrConflict, filepath.Base(sheet))
		}
	}

	var newText string
	switch {
	case len(clean) == 0 && sheet == "":
		return s.st.GetTrack(ctx, id, u.ID)
	case len(clean) == 0:
		err = os.Remove(sheet)
	default:
		cs := make([]cue.Segment, len(clean))
		for i, sg := range clean {
			cs[i] = cue.Segment{StartMs: sg.StartMs, EndMs: sg.EndMs, Title: sg.Title, Performer: sg.Artist}
		}
		newText = cue.Update(oldText, filepath.Base(abs), cs, durMs)
		if strings.TrimPrefix(oldText, utf8BOM) == newText {
			return s.st.GetTrack(ctx, id, u.ID)
		}
		if sheet == "" {
			sheet = strings.TrimSuffix(abs, filepath.Ext(abs)) + ".cue"
		}
		err = writeFileAtomic(sheet, []byte(utf8BOM+newText))
	}
	if err != nil {
		return nil, fsErr(t.Path, err)
	}
	s.rescan(ctx, t.LibraryID, []string{t.Path})
	s.logEdit(ctx, u, "segments", t.ID, t.Path, map[string]any{
		"segments": len(clean),
		"changes":  map[string]Change{"CUE": {Old: textValues(clip(oldText)), New: textValues(clip(newText))}},
	})
	s.publish("segments")
	return s.st.GetTrack(ctx, id, u.ID)
}

func retargetCue(p, oldName, newName string) {
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > scanner.MaxCueSize {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		slog.Warn("manage: reading moved cue sheet", "path", p, "err", err)
		return
	}
	text, prefix := string(b), ""
	if !utf8.Valid(b) {
		text, prefix = lyrics.DecodeText(b), utf8BOM
	}
	out, ok := cue.Retarget(text, oldName, newName)
	if !ok {
		return
	}
	if err := writeFileAtomic(p, []byte(prefix+out)); err != nil {
		slog.Warn("manage: updating the FILE entry of a moved cue sheet", "path", p, "err", err)
	}
}

func validateSegments(segs []model.Segment, durMs int64) ([]model.Segment, error) {
	if len(segs) > cue.MaxTracks {
		return nil, fmt.Errorf("%w: a track holds at most %d segments", store.ErrInvalid, cue.MaxTracks)
	}
	if len(segs) > 0 && durMs <= 0 {
		return nil, fmt.Errorf("%w: the length of this track is unknown", store.ErrInvalid)
	}
	out := make([]model.Segment, len(segs))
	for i, sg := range segs {
		sg.Title, sg.Artist = strings.TrimSpace(sg.Title), strings.TrimSpace(sg.Artist)
		for key, v := range map[string]string{"title": sg.Title, "artist": sg.Artist} {
			if len(v) > maxSegmentText || strings.ContainsAny(v, "\n\r") {
				return nil, fmt.Errorf("%w: segment %d: invalid %s", store.ErrInvalid, i+1, key)
			}
			if err := validateTagValue(key, v); err != nil {
				return nil, fmt.Errorf("segment %d: %w", i+1, err)
			}
		}
		if sg.EndMs > durMs && sg.EndMs <= durMs+segmentEndSlackMs {
			sg.EndMs = durMs
		}
		switch {
		case sg.StartMs < 0 || sg.EndMs > durMs:
			return nil, fmt.Errorf("%w: segment %d lies outside the track", store.ErrInvalid, i+1)
		case sg.EndMs-sg.StartMs < minSegmentMs:
			return nil, fmt.Errorf("%w: segment %d is shorter than a second", store.ErrInvalid, i+1)
		case i > 0 && sg.StartMs < out[i-1].EndMs:
			return nil, fmt.Errorf("%w: segment %d starts before the previous one ends", store.ErrInvalid, i+1)
		}
		sg.Position = i + 1
		out[i] = sg
	}
	return out, nil
}
