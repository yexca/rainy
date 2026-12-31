// Package artwork resolves, resizes and caches cover art: docs/architecture/contract.md §5.9.
package artwork

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

var ErrNotFound = errors.New("artwork not found")

const (
	MaxCacheBytes     int64 = 1 << 30
	MinSize                 = 16
	MaxSize                 = 2048
	mosaicDefaultSize       = 600
	jpegQuality             = 85
	maxSourceBytes          = 64 << 20
)

type Image struct {
	Data        []byte
	ContentType string
	ModTime     time.Time
}

type Service struct {
	st       *store.Store
	cacheDir string
	maxCache int64

	group        singleflight.Group
	cacheBytes   atomic.Int64 // approximate; -1 = not measured yet
	pruning      atomic.Bool
	pruneWG      sync.WaitGroup
	placeholders sync.Map
}

func New(st *store.Store, cacheDir string) *Service {
	s := &Service{st: st, cacheDir: cacheDir, maxCache: MaxCacheBytes}
	s.cacheBytes.Store(-1)
	return s
}

type source struct {
	key      string
	modTime  time.Time
	load     func() ([]byte, error)
	fallback func() (*source, error)
}

func (s *Service) Get(ctx context.Context, coverArtID string, size int) (*Image, error) {
	if size > 0 {
		size = min(max(size, MinSize), MaxSize)
	}
	return s.serve(ctx, coverArtID, func(srcs []*source) (*Image, error) {
		switch {
		case size > 0:
			return s.thumbnail(srcs, size)
		case len(srcs) > 1:
			return s.thumbnail(srcs, mosaicDefaultSize)
		}
		return original(srcs[0])
	})
}

func (s *Service) serve(ctx context.Context, coverArtID string, render func([]*source) (*Image, error)) (*Image, error) {
	kind, id, version := util.SplitCoverArtID(coverArtID)
	if id == "" {
		return nil, ErrNotFound
	}
	srcs, err := s.resolve(ctx, kind, id, version)
	if err != nil {
		return nil, err
	}
	var img *Image
	if len(srcs) == 1 {
		img, err = single(ctx, srcs[0], render)
	} else {
		img, err = render(srcs)
	}
	if errors.Is(err, errBadImage) {
		slog.Warn("artwork: unusable image", "id", coverArtID, "err", err)
		return nil, fmt.Errorf("%w: %v", ErrNotFound, err)
	}
	return img, err
}

func original(src *source) (*Image, error) {
	data, err := src.load()
	if err != nil {
		return nil, err
	}
	if err := checkImage(data); err != nil {
		return nil, err
	}
	return &Image{Data: data, ContentType: sniff(data), ModTime: src.modTime}, nil
}

func single(ctx context.Context, src *source, render func([]*source) (*Image, error)) (*Image, error) {
	for {
		img, err := render([]*source{src})
		if err == nil || src.fallback == nil || ctx.Err() != nil || !unusable(err) {
			return img, err
		}
		next, ferr := src.fallback()
		if ferr != nil {
			if errors.Is(ferr, ErrNotFound) {
				return nil, err // why the last candidate failed
			}
			return nil, ferr
		}
		src = next
	}
}

func unusable(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, errBadImage) || errors.Is(err, tags.ErrUnsupported)
}

func (s *Service) resolve(ctx context.Context, kind, id, version string) ([]*source, error) {
	one := func(src *source, err error) ([]*source, error) {
		if err != nil {
			return nil, err
		}
		return []*source{src}, nil
	}
	switch kind {
	case util.CoverKindAlbum:
		return one(s.albumSourceByID(ctx, id))
	case util.CoverKindTrack:
		return one(s.trackSource(ctx, id, version))
	case util.CoverKindArtist:
		return one(s.artistSource(ctx, id))
	case util.CoverKindPlaylist:
		return s.playlistSources(ctx, id)
	case util.CoverKindDisc:
		return one(s.discSourceByID(ctx, id))
	}
	for _, k := range []string{util.CoverKindTrack, util.CoverKindAlbum, util.CoverKindArtist, util.CoverKindPlaylist} {
		srcs, err := s.resolve(ctx, k, id, version)
		if err == nil {
			return srcs, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	return nil, ErrNotFound
}

func lookupErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) albumSourceByID(ctx context.Context, id string) (*source, error) {
	a, err := s.st.GetAlbum(ctx, id, "")
	if err != nil {
		return nil, lookupErr(err)
	}
	return s.albumSource(ctx, a)
}

func (s *Service) albumSource(ctx context.Context, a *model.Album) (*source, error) {
	if a.CoverPath != "" {
		if src, err := s.fileSource(ctx, a.CoverPath); err == nil {
			src.fallback = func() (*source, error) { return s.albumEmbeddedSource(ctx, a) }
			return src, nil
		}
	}
	return s.albumEmbeddedSource(ctx, a)
}

func (s *Service) albumEmbeddedSource(ctx context.Context, a *model.Album) (*source, error) {
	discs := func() (*source, error) { return s.albumDiscSource(ctx, a.ID) }
	if a.CoverTrackID != "" {
		t, err := s.st.GetTrack(ctx, a.CoverTrackID, "")
		if err == nil && t.HasCover && !t.Missing {
			src, err := s.embeddedSource(ctx, t)
			if err == nil {
				src.fallback = discs
				return src, nil
			}
			if !errors.Is(err, ErrNotFound) {
				return nil, err
			}
		}
	}
	return discs()
}

func (s *Service) albumDiscSource(ctx context.Context, albumID string) (*source, error) {
	art, err := s.st.AlbumDiscArt(ctx, albumID)
	if err != nil {
		return nil, err
	}
	var from func(i int) (*source, error)
	from = func(i int) (*source, error) {
		for ; i < len(art); i++ {
			if src, err := s.fileSource(ctx, art[i].Path); err == nil {
				next := i + 1
				src.fallback = func() (*source, error) { return from(next) }
				return src, nil
			}
		}
		return nil, ErrNotFound
	}
	return from(0)
}

func (s *Service) discSourceByID(ctx context.Context, id string) (*source, error) {
	albumID, disc, ok := util.ParseDiscID(id)
	if !ok {
		return nil, ErrNotFound
	}
	if _, err := s.st.GetAlbum(ctx, albumID, ""); err != nil {
		return nil, lookupErr(err)
	}
	art, err := s.st.AlbumDiscArt(ctx, albumID)
	if err != nil {
		return nil, err
	}
	for _, d := range art {
		if d.Disc == disc {
			return s.fileSource(ctx, d.Path)
		}
	}
	return nil, ErrNotFound
}

func (s *Service) trackSource(ctx context.Context, id, version string) (*source, error) {
	t, err := s.st.GetTrack(ctx, id, "")
	if err != nil {
		return nil, lookupErr(err)
	}
	if v, perr := strconv.ParseInt(version, 36, 64); version != "" && perr == nil && !store.CoverVersionMatches(t, v) {
		ref, err := s.st.TrackIDByCoverVersion(ctx, v)
		if err != nil {
			return nil, lookupErr(err)
		}
		if t, err = s.st.GetTrack(ctx, ref, ""); err != nil {
			return nil, lookupErr(err)
		}
	}
	album := func() (*source, error) {
		if t.AlbumID == "" {
			return nil, ErrNotFound
		}
		return s.albumSourceByID(ctx, t.AlbumID)
	}
	if t.HasCover && !t.Missing {
		if src, err := s.embeddedSource(ctx, t); err == nil {
			src.fallback = album
			return src, nil
		}
	}
	return album()
}

func (s *Service) artistSource(ctx context.Context, id string) (*source, error) {
	a, err := s.st.GetArtist(ctx, id, "")
	if err != nil {
		return nil, lookupErr(err)
	}
	albums := func() (*source, error) { return s.artistAlbumSource(ctx, id) }
	if a.ImagePath != "" {
		if src, err := s.fileSource(ctx, a.ImagePath); err == nil {
			src.fallback = albums
			return src, nil
		}
	}
	return albums()
}

func (s *Service) artistAlbumSource(ctx context.Context, artistID string) (*source, error) {
	albums, _, err := s.st.ListAlbums(ctx, store.AlbumQuery{ArtistID: artistID, SoleArtist: true, Sort: "year", Order: "desc", Limit: 20, NoTotal: true})
	if err != nil {
		return nil, err
	}
	var from func(i int) (*source, error)
	from = func(i int) (*source, error) {
		for ; i < len(albums); i++ {
			if src, err := s.albumSource(ctx, &albums[i]); err == nil {
				next := i + 1
				return withFallback(src, func() (*source, error) { return from(next) }), nil
			}
		}
		return nil, ErrNotFound
	}
	return from(0)
}

func withFallback(src *source, next func() (*source, error)) *source {
	own := src.fallback
	if own == nil {
		src.fallback = next
		return src
	}
	src.fallback = func() (*source, error) {
		n, err := own()
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return next()
			}
			return nil, err
		}
		return withFallback(n, next), nil
	}
	return src
}

func (s *Service) playlistSources(ctx context.Context, id string) ([]*source, error) {
	if _, err := s.st.GetPlaylist(ctx, id); err != nil {
		return nil, lookupErr(err)
	}
	var albumIDs []string
	err := s.st.DB().R.SelectContext(ctx, &albumIDs, `SELECT t.album_id FROM playlist_tracks pt
		JOIN `+store.TracksFrom(ctx)+` t ON t.id = pt.track_id AND t.missing = 0
		WHERE pt.playlist_id = ? AND t.album_id != ''
		GROUP BY t.album_id ORDER BY MIN(pt.position) LIMIT 32`, id)
	if err != nil {
		return nil, fmt.Errorf("listing playlist albums: %w", err)
	}
	var srcs []*source
	for _, aid := range albumIDs {
		al, err := s.st.GetAlbum(ctx, aid, "")
		if err != nil {
			continue
		}
		src, err := s.albumSource(ctx, al)
		if err != nil {
			continue
		}
		// A tile may come from the source's fallback (decodeSource), whose identity is not part of
		// src.key: the album version keeps the cached mosaic in step with it.
		src.key += "\x00album\x00" + al.ID + "\x00" + strconv.FormatInt(al.UpdatedAt, 10) + "\x00" + al.CoverTrackID
		srcs = append(srcs, src)
		if len(srcs) == 4 {
			return srcs, nil
		}
	}
	if len(srcs) == 0 {
		return nil, ErrNotFound
	}
	return srcs[:1], nil
}

func (s *Service) fileSource(ctx context.Context, abs string) (*source, error) {
	if !s.insideLibrary(ctx, abs) {
		slog.Warn("artwork: ignoring image outside the libraries", "path", abs)
		return nil, ErrNotFound
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > maxSourceBytes {
		return nil, ErrNotFound
	}
	return &source{
		key:     "file\x00" + abs + "\x00" + strconv.FormatInt(fi.ModTime().UnixNano(), 10) + "\x00" + strconv.FormatInt(fi.Size(), 10),
		modTime: fi.ModTime(),
		load: func() ([]byte, error) {
			data, err := os.ReadFile(abs)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil, ErrNotFound
				}
				return nil, fmt.Errorf("reading %s: %w", abs, err)
			}
			return data, nil
		},
	}, nil
}

func (s *Service) insideLibrary(ctx context.Context, abs string) bool {
	libs, err := s.st.ListLibraries(ctx)
	if err != nil {
		return false
	}
	for _, l := range libs {
		if util.IsWithin(l.Path, abs) && util.EnsureWithinRoot(l.Path, abs) == nil {
			rel, err := util.ToRel(l.Path, abs)
			if err == nil && store.CanReadPath(ctx, l.ID, rel) {
				return true
			}
		}
	}
	return false
}

func (s *Service) embeddedSource(ctx context.Context, t *model.Track) (*source, error) {
	lib, err := s.st.GetLibrary(ctx, t.LibraryID)
	if err != nil {
		return nil, lookupErr(err)
	}
	abs, err := util.SafeJoin(lib.Path, t.Path)
	if err != nil {
		return nil, ErrNotFound
	}
	if err := util.EnsureWithinRoot(lib.Path, abs); err != nil {
		return nil, ErrNotFound
	}
	return &source{
		// The hash alone changes when only the picture was replaced (same size and mtime).
		key: "embedded\x00" + t.ID + "\x00" + strconv.FormatInt(t.UpdatedAt, 10) + "\x00" + strconv.FormatInt(t.Mtime, 10) +
			"\x00" + t.CoverHash,
		modTime: time.UnixMilli(t.Mtime),
		load: func() ([]byte, error) {
			data, err := tags.ReadPicture(abs)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil, ErrNotFound
				}
				return nil, err
			}
			if len(data) == 0 {
				return nil, ErrNotFound
			}
			return data, nil
		},
	}, nil
}

func (s *Service) thumbnail(srcs []*source, size int) (*Image, error) {
	return s.cached(srcs, fmt.Sprintf("size=%d;v2", size), func() ([]byte, error) {
		if len(srcs) > 1 {
			return mosaic(srcs, size)
		}
		orig, err := srcs[0].load()
		if err != nil {
			return nil, err
		}
		return resize(orig, size)
	})
}

func (s *Service) cached(srcs []*source, variant string, render func() ([]byte, error)) (*Image, error) {
	h := sha1.New()
	for _, src := range srcs {
		h.Write([]byte(src.key))
		h.Write([]byte{0xff})
	}
	h.Write([]byte(variant))
	key := hex.EncodeToString(h.Sum(nil))
	modTime := srcs[0].modTime
	for _, src := range srcs[1:] {
		if src.modTime.After(modTime) {
			modTime = src.modTime
		}
	}

	if img := s.readCache(key, modTime); img != nil {
		return img, nil
	}
	v, err, _ := s.group.Do(key, func() (any, error) {
		if img := s.readCache(key, modTime); img != nil {
			return img, nil
		}
		data, err := render()
		if err != nil {
			return nil, err
		}
		s.writeCache(key, data)
		return &Image{Data: data, ContentType: sniff(data), ModTime: modTime}, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*Image), nil
}

func sniff(data []byte) string {
	ct := http.DetectContentType(data)
	switch ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		return ct
	}
	if bytes.HasPrefix(data, []byte("RIFF")) && len(data) > 12 && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	return "application/octet-stream"
}

func FindFolderImage(root, dir string, patterns []string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		switch p := filepath.Join(dir, e.Name()); {
		case e.Type().IsRegular():
		case util.IsLink(e.Type()):
			fi, err := os.Stat(p)
			if err != nil || !fi.Mode().IsRegular() || util.EnsureWithinRoot(root, p) != nil {
				continue
			}
		default:
			continue
		}
		names = append(names, e.Name())
	}
	if name := MatchFolderImage(names, patterns); name != "" {
		return filepath.Join(dir, name)
	}
	return ""
}
