package api

import (
	"archive/zip"
	"context"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"rainy/internal/lyrics"
	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
	"rainy/internal/util"
)

const maxZipNameBytes = 200

func sanitizeFileName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == utf8.RuneError || unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Trim(b.String(), " .")
	if len(out) > maxZipNameBytes {
		ext := path.Ext(out)
		if len(ext) > 16 {
			ext = ""
		}
		cut := maxZipNameBytes - len(ext)
		for cut > 0 && !utf8.RuneStart(out[cut]) {
			cut--
		}
		out = strings.TrimRight(out[:cut], " .") + ext
	}
	if out == "" {
		return "_"
	}
	return out
}

func commonDir(dirs []string) string {
	if len(dirs) == 0 {
		return ""
	}
	common := strings.Split(dirs[0], "/")
	for _, d := range dirs[1:] {
		parts := strings.Split(d, "/")
		n := 0
		for n < len(common) && n < len(parts) && common[n] == parts[n] {
			n++
		}
		common = common[:n]
	}
	return strings.Join(common, "/")
}

type zipEntry struct {
	abs     string
	name    string
	modTime time.Time
}

type zipNames map[string]bool

func (z zipNames) unique(name string) string {
	candidate := name
	ext := path.Ext(name)
	for i := 2; z[strings.ToLower(candidate)]; i++ {
		candidate = strings.TrimSuffix(name, ext) + " (" + strconv.Itoa(i) + ")" + ext
	}
	z[strings.ToLower(candidate)] = true
	return candidate
}

func zipRelName(base, rel string) string {
	rel = strings.TrimPrefix(strings.TrimPrefix(rel, base), "/")
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		parts[i] = sanitizeFileName(p)
	}
	return strings.Join(parts, "/")
}

func (a *API) albumZipEntries(ctx context.Context, album *model.Album, tracks []model.Track, top string) ([]zipEntry, error) {
	libs := map[int64]*model.Library{}
	dirs := make([]string, 0, len(tracks))
	for _, t := range tracks {
		dirs = append(dirs, t.Dir)
	}
	base := commonDir(dirs)
	names := zipNames{}
	entries := make([]zipEntry, 0, len(tracks)+1)
	add := func(root, abs, rel string) {
		if root == "" || !util.IsWithin(root, abs) || util.EnsureWithinRoot(root, abs) != nil {
			return
		}
		fi, err := os.Stat(abs)
		if err != nil || !fi.Mode().IsRegular() {
			return
		}
		entries = append(entries, zipEntry{abs: abs, name: names.unique(top + "/" + zipRelName(base, rel)), modTime: fi.ModTime()})
	}
	for _, t := range tracks {
		lib, ok := libs[t.LibraryID]
		if !ok {
			l, err := a.app.Store.GetLibrary(ctx, t.LibraryID)
			if err != nil {
				return nil, err
			}
			lib, libs[t.LibraryID] = l, l
		}
		abs, err := util.SafeJoin(lib.Path, t.Path)
		if err != nil {
			slog.Warn("album zip: unsafe track path", "track", t.ID, "err", err)
			continue
		}
		if err := util.EnsureWithinRoot(lib.Path, abs); err != nil {
			slog.Warn("album zip: track path resolves outside its library", "track", t.ID, "err", err)
			continue
		}
		before := len(entries)
		add(lib.Path, abs, t.Path)
		if len(entries) == before {
			slog.Warn("album zip: file missing, skipped", "track", t.ID, "path", t.Path)
			continue
		}
		if t.HasLrc {
			// The order lyrics.Load looks in.
			relBase, absBase := strings.TrimSuffix(t.Path, path.Ext(t.Path)), strings.TrimSuffix(lyrics.LrcPath(abs), ".lrc")
			for _, ext := range []string{".lrc", ".LRC"} {
				before := len(entries)
				if add(lib.Path, absBase+ext, relBase+ext); len(entries) > before {
					break
				}
			}
		}
		if t.SegmentCount > 0 {
			if p := scanner.CuePath(abs); p != "" {
				add(lib.Path, p, strings.TrimSuffix(t.Path, path.Ext(t.Path))+filepath.Ext(p))
			}
		}
	}
	if len(entries) == 0 {
		return nil, notFound("none of the album's files are available")
	}
	if e, ok := folderImageEntry(ctx, album, libs[album.LibraryID], names, top); ok {
		entries = append(entries, e)
	}
	if lib := libs[album.LibraryID]; lib != nil {
		art, err := a.app.Store.AlbumDiscArt(ctx, album.ID)
		if err != nil {
			return nil, err
		}
		for _, d := range art {
			if rel, err := util.ToRel(lib.Path, d.Path); err == nil && store.CanReadPath(ctx, lib.ID, rel) {
				add(lib.Path, d.Path, rel)
			}
		}
	}
	return entries, nil
}

func folderImageEntry(ctx context.Context, album *model.Album, lib *model.Library, names zipNames, top string) (zipEntry, bool) {
	if album.CoverPath == "" || lib == nil || !util.IsWithin(lib.Path, album.CoverPath) ||
		util.EnsureWithinRoot(lib.Path, album.CoverPath) != nil {
		return zipEntry{}, false
	}
	if rel, err := util.ToRel(lib.Path, album.CoverPath); err != nil || !store.CanReadPath(ctx, lib.ID, rel) {
		return zipEntry{}, false
	}
	fi, err := os.Stat(album.CoverPath)
	if err != nil || !fi.Mode().IsRegular() {
		return zipEntry{}, false
	}
	name := names.unique(top + "/" + sanitizeFileName(filepath.Base(album.CoverPath)))
	return zipEntry{abs: album.CoverPath, name: name, modTime: fi.ModTime()}, true
}

func (a *API) mediaDownloadAlbum(w http.ResponseWriter, r *http.Request) {
	if err := a.checkDownload(r); err != nil {
		writeErr(w, r, err)
		return
	}
	ctx, uid := r.Context(), userFrom(r).ID
	album, err := a.app.Store.GetAlbum(ctx, chi.URLParam(r, "albumId"), uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tracks, _, err := a.app.Store.ListTracks(ctx, store.TrackQuery{UserID: uid, AlbumID: album.ID, Sort: "track"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	top := sanitizeFileName(album.AlbumArtist + " - " + album.Name)
	entries, err := a.albumZipEntries(ctx, album, tracks, top)
	if err != nil {
		writeErr(w, r, err)
		return
	}

	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": top + ".zip"}))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	zw := zip.NewWriter(w)
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		f, err := os.Open(e.abs)
		if err != nil {
			slog.Warn("album zip: file vanished, skipped", "album", album.ID, "entry", e.name, "err", err)
			continue
		}
		err = writeZipEntry(zw, f, e)
		_ = f.Close()
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("album zip: writing entry failed", "album", album.ID, "entry", e.name, "err", err)
			}
			return
		}
	}
	if err := zw.Close(); err != nil && ctx.Err() == nil {
		slog.Warn("album zip: finishing archive", "album", album.ID, "err", err)
	}
}

func writeZipEntry(zw *zip.Writer, f io.Reader, e zipEntry) error {
	ew, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store, Modified: e.modTime})
	if err != nil {
		return err
	}
	_, err = io.Copy(ew, f)
	return err
}
