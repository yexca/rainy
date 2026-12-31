package manage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	_ "image/gif" // decoders registered for image.Decode
	_ "image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"rainy/internal/artwork"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

const (
	coverMaxDim    = 1600
	coverMaxBytes  = 3 << 20
	coverTargetDim = 1400
	coverQuality   = 90
	MaxCoverUpload = 32 << 20
	// Checked before decoding, against decompression bombs.
	maxCoverPixels = 100_000_000
)

type CoverRequest struct {
	TrackIDs     []string
	AlbumID      string
	Embed        bool
	SaveToFolder bool
	Image        []byte
}

type RemoveCoverRequest struct {
	TrackIDs          []string `json:"trackIds"`
	AlbumID           string   `json:"albumId"`
	RemoveFolderImage bool     `json:"removeFolderImage"`
}

type preparedCover struct {
	data []byte
	ext  string
}

func prepareCover(data []byte) (*preparedCover, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: the image is empty", store.ErrInvalid)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: unsupported image (use JPEG, PNG or WebP)", store.ErrInvalid)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxCoverPixels {
		return nil, fmt.Errorf("%w: image dimensions %dx%d are not supported", store.ErrInvalid, cfg.Width, cfg.Height)
	}
	small := cfg.Width <= coverMaxDim && cfg.Height <= coverMaxDim && len(data) <= coverMaxBytes
	switch {
	case small && format == "jpeg":
		return &preparedCover{data: data, ext: "jpg"}, nil
	case small && format == "png":
		return &preparedCover{data: data, ext: "png"}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: cannot decode image: %v", store.ErrInvalid, err)
	}
	out, err := artwork.EncodeJPEG(fit(img, coverTargetDim), coverQuality)
	if err != nil {
		return nil, err
	}
	return &preparedCover{data: out, ext: "jpg"}, nil
}

func fit(img image.Image, dim int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > dim || h > dim {
		if w >= h {
			h = max(1, h*dim/w)
			w = dim
		} else {
			w = max(1, w*dim/h)
			h = dim
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

func writePicture(abs string, img []byte) error {
	if err := checkWritable("", abs); err != nil {
		return err
	}
	return tags.WritePicture(abs, img)
}

func (s *Service) coverTargets(ctx context.Context, trackIDs []string, albumID string) ([]model.Track, error) {
	trackIDs = dedupe(trackIDs)
	switch {
	case albumID != "" && len(trackIDs) > 0:
		return nil, fmt.Errorf("%w: give either trackIds or albumId", store.ErrInvalid)
	case albumID != "":
		if _, err := s.st.GetAlbum(ctx, albumID, ""); err != nil {
			return nil, err
		}
		ts, _, err := s.st.ListTracks(ctx, store.TrackQuery{AlbumID: albumID, Sort: "track"})
		if err != nil {
			return nil, err
		}
		if len(ts) == 0 {
			return nil, fmt.Errorf("%w: the album has no tracks", store.ErrInvalid)
		}
		return ts, nil
	}
	if err := checkBatch(len(trackIDs), "trackIds"); err != nil {
		return nil, err
	}
	return s.st.GetTracks(ctx, trackIDs, "")
}

func (s *Service) SetCover(ctx context.Context, u *model.User, req CoverRequest) (*BatchResult, error) {
	if !req.Embed && !req.SaveToFolder {
		return nil, fmt.Errorf("%w: nothing to do (embed and saveToFolder are both false)", store.ErrInvalid)
	}
	pc, err := prepareCover(req.Image)
	if err != nil {
		return nil, err
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx)
	targets, err := s.coverTargets(ctx, req.TrackIDs, req.AlbumID)
	if err != nil {
		return nil, err
	}
	res := newBatch()
	if len(targets) == 0 {
		return res, nil
	}
	libs := s.libs()
	var ok []model.Track
	folderImages := map[string]string{}
	for _, t := range targets {
		_, abs, err := s.trackFile(ctx, libs, &t)
		if err != nil {
			res.fail(t.ID, t.Path, err)
			continue
		}
		if req.Embed {
			if err := writePicture(abs, pc.data); err != nil {
				res.fail(t.ID, t.Path, fsErr(t.Path, err))
				continue
			}
		}
		if req.SaveToFolder {
			dir := filepath.Dir(abs)
			if _, done := folderImages[dir]; !done {
				lib, _ := libs.get(ctx, t.LibraryID) // cached by trackFile
				p, err := s.saveFolderImage(ctx, u, lib, dir, pc)
				if err != nil {
					res.fail(t.ID, t.Path, fsErr(t.Dir+"/cover."+pc.ext, err))
					if !req.Embed {
						continue
					}
				} else {
					folderImages[dir] = p
				}
			}
		}
		ok = append(ok, t)
	}

	s.afterCoverChange(ctx, u, ok, req.Embed, "set", folderImages)
	res.Updated = s.tracksByID(ctx, trackIDsOf(ok), u.ID)
	if err := res.failure(); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) RemoveCover(ctx context.Context, u *model.User, req RemoveCoverRequest) (*BatchResult, error) {
	patterns := s.settings(ctx).CoverArtPatterns()

	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx)
	targets, err := s.coverTargets(ctx, req.TrackIDs, req.AlbumID)
	if err != nil {
		return nil, err
	}
	res := newBatch()
	if len(targets) == 0 {
		return res, nil
	}
	libs := s.libs()
	var ok []model.Track
	removedDirs := map[string]string{}
	for _, t := range targets {
		lib, err := libs.get(ctx, t.LibraryID)
		if err != nil {
			res.fail(t.ID, t.Path, err)
			continue
		}
		abs, err := libPath(lib.Path, t.Path)
		if err != nil {
			res.fail(t.ID, t.Path, err)
			continue
		}
		if pic, err := tags.ReadPicture(abs); err != nil || len(pic) > 0 {
			// Also when reading failed, so that the write reports the real problem.
			if err := writePicture(abs, nil); err != nil {
				res.fail(t.ID, t.Path, fsErr(t.Path, err))
				continue
			}
		}
		if req.RemoveFolderImage {
			dir := filepath.Dir(abs)
			if _, done := removedDirs[dir]; !done {
				removedDirs[dir] = ""
				if err := s.trashFolderImages(ctx, u, lib, dir, patterns); err != nil {
					// The embedded picture is already gone: still rescan and log the track.
					res.fail(t.ID, t.Path, fsErr(t.Dir, err))
				}
			}
		}
		ok = append(ok, t)
	}

	s.afterCoverChange(ctx, u, ok, true, "remove", nil)
	res.Updated = s.tracksByID(ctx, trackIDsOf(ok), u.ID)
	if err := res.failure(); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) afterCoverChange(ctx context.Context, u *model.User, ok []model.Track, embedded bool, op string, folderImages map[string]string) {
	if len(ok) == 0 {
		return
	}
	byLib := map[int64][]string{}
	for _, t := range ok {
		byLib[t.LibraryID] = append(byLib[t.LibraryID], t.Path)
	}
	if embedded {
		for lib, paths := range byLib {
			s.rescan(ctx, lib, paths)
		}
	}
	// A rescan may have set the cover paths already, but none runs for a folder image alone.
	now := s.tracksByID(ctx, trackIDsOf(ok), "")
	patterns := s.settings(ctx).CoverArtPatterns()
	libs := s.libs()
	albumCover := map[string]string{}
	for _, t := range now {
		if _, done := albumCover[t.AlbumID]; done {
			continue
		}
		lib, err := libs.get(ctx, t.LibraryID)
		if err != nil {
			continue
		}
		abs, err := libPath(lib.Path, t.Path)
		if err != nil {
			continue
		}
		dir := filepath.Dir(abs)
		if p, saved := folderImages[dir]; saved {
			albumCover[t.AlbumID] = p
		} else {
			albumCover[t.AlbumID] = artwork.FindFolderImage(lib.Path, dir, patterns)
		}
	}
	albumIDs := make([]string, 0, len(albumCover))
	for id, p := range albumCover {
		albumIDs = append(albumIDs, id)
		if err := s.st.SetAlbumCoverPath(ctx, id, p); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("manage: setting album cover path", "album", id, "err", err)
		}
	}
	if err := s.st.TouchAlbums(ctx, albumIDs); err != nil {
		slog.Warn("manage: touching albums", "err", err)
	}
	for _, t := range ok {
		details := map[string]any{"op": op, "embedded": embedded}
		if lib, err := libs.get(ctx, t.LibraryID); err == nil {
			if abs, err := libPath(lib.Path, t.Path); err == nil {
				if p, saved := folderImages[filepath.Dir(abs)]; saved {
					if rel, err := util.ToRel(lib.Path, p); err == nil {
						details["folderImage"] = rel
					}
				}
			}
		}
		s.logEdit(ctx, u, "cover", t.ID, t.Path, details)
	}
	s.publish("cover")
}

// Callers hold the library lock. The new image is written before the old ones go to the trash,
// so a full disk leaves them alone.
func (s *Service) saveFolderImage(ctx context.Context, u *model.User, lib *model.Library, dir string, pc *preparedCover) (string, error) {
	if err := util.EnsureWithinRoot(lib.Path, dir); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "cover."+pc.ext)
	tmp, err := os.CreateTemp(dir, ".rainy-cover-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(pc.data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		return "", errors.Join(werr, cerr)
	}
	_ = os.Chmod(tmpName, 0o644)
	entries, err := os.ReadDir(dir)
	if err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(stem(name), "cover") ||
			!util.IsImageSuffix(strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))) {
			continue
		}
		p := filepath.Join(dir, name)
		if !isRegularFile(p) {
			// A link: what it points to stays.
			_ = os.Remove(p)
			continue
		}
		if name == "cover."+pc.ext {
			if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, pc.data) {
				continue // same image: replacing it loses nothing
			}
		}
		rel, err := util.ToRel(lib.Path, p)
		if err == nil {
			entry := &model.TrashEntry{LibraryID: lib.ID, OriginalPath: rel, Title: name, DeletedBy: u.Username}
			if err = s.moveToTrash(ctx, lib, entry); err == nil {
				s.logEdit(ctx, u, "delete", "", rel, map[string]any{"trashId": entry.ID, "trashPath": entry.TrashPath, "replacedBy": "cover." + pc.ext})
				continue
			}
		}
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("moving the replaced folder image %s to the trash: %w", name, err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return target, nil
}

func (s *Service) trashFolderImages(ctx context.Context, u *model.User, lib *model.Library, dir string, patterns []string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !util.IsImageSuffix(strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))) || !matchesAny(name, patterns) {
			continue
		}
		rel, err := util.ToRel(lib.Path, filepath.Join(dir, name))
		if err != nil {
			return err
		}
		entry := &model.TrashEntry{LibraryID: lib.ID, OriginalPath: rel, Title: name, DeletedBy: u.Username}
		if err := s.moveToTrash(ctx, lib, entry); err != nil {
			return err
		}
		s.logEdit(ctx, u, "delete", "", rel, map[string]any{"trashId": entry.ID, "trashPath": entry.TrashPath})
	}
	return nil
}

func matchesAny(name string, patterns []string) bool {
	lower := strings.ToLower(name)
	for _, p := range patterns {
		if ok, _ := filepath.Match(strings.ToLower(p), lower); ok {
			return true
		}
	}
	return false
}

func trackIDsOf(ts []model.Track) []string {
	ids := make([]string, len(ts))
	for i := range ts {
		ids[i] = ts[i].ID
	}
	return ids
}
