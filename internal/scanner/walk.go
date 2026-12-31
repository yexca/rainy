package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	"rainy/internal/artwork"
	"rainy/internal/tags"
	"rainy/internal/util"
)

const offlineDirMinTracks = 20

const IgnoreFile = ".rainyignore"

type fileInfo struct {
	rel    string
	abs    string
	size   int64
	mtime  int64
	hasLrc bool
	cue    cueFile
}

type walkResult struct {
	files   []fileInfo
	failed  []string
	empty   []string
	outside []string
}

func (w *walkResult) underFailed(rel string) bool {
	for _, d := range w.failed {
		if d == "" || rel == d || strings.HasPrefix(rel, d+"/") {
			return true
		}
	}
	return false
}

type dirCache struct {
	images map[string][]string
	roots  []string
}

func newDirCache() *dirCache { return &dirCache{images: map[string][]string{}} }

func (c *dirCache) setRoots(roots []string) { c.roots = roots }

func (c *dirCache) rootOf(absDir string) string {
	for _, r := range c.roots {
		if util.IsWithin(r, absDir) {
			return r
		}
	}
	return ""
}

func (c *dirCache) set(absDir string, images []string) {
	if images == nil {
		images = []string{} // nil marks an unreadable directory
	}
	c.images[filepath.Clean(absDir)] = images
}

func (c *dirCache) find(absDir string, patterns []string) (match string, ok bool) {
	absDir = filepath.Clean(absDir)
	names, ok := c.list(absDir)
	if !ok {
		return "", false
	}
	if n := artwork.MatchFolderImage(names, patterns); n != "" {
		return filepath.Join(absDir, n), true
	}
	return "", true
}

// The slice is shared: callers must not modify it.
func (c *dirCache) list(absDir string) (names []string, ok bool) {
	absDir = filepath.Clean(absDir)
	names, cached := c.images[absDir]
	if !cached {
		root := c.rootOf(absDir)
		err := fs.ErrNotExist
		if root != "" {
			err = util.EnsureWithinRoot(root, absDir)
		}
		if err == nil {
			names, err = listImages(root, absDir)
		}
		if err != nil {
			names = nil
		} else if names == nil {
			names = []string{}
		}
		c.images[absDir] = names
	}
	return names, names != nil
}

func listImages(root, dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range entries {
		if util.IsImageSuffix(path.Ext(e.Name())) && isFile(root, dir, e) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func isFile(root, dir string, e fs.DirEntry) bool {
	if e.Type().IsRegular() {
		return true
	}
	if util.IsLink(e.Type()) && root != "" {
		p := filepath.Join(dir, e.Name())
		fi, err := os.Stat(p)
		return err == nil && fi.Mode().IsRegular() && util.EnsureWithinRoot(root, p) == nil
	}
	return false
}

const maxOutsideLogs = 10

type walker struct {
	root     string
	realRoot string
	cache    *dirCache
	visited  map[string]bool
	res      walkResult
	onDir    func(files int)
}

func (w *walker) walk(ctx context.Context, rel string) error {
	start, err := util.SafeJoin(w.root, rel)
	if err != nil {
		return err
	}
	if w.realRoot, err = util.ResolveLinks(w.root); err != nil {
		return err
	}
	w.visited = map[string]bool{}
	rel = strings.Trim(rel, "/")
	real, err := util.ResolveLinks(start)
	if err != nil {
		return err
	}
	if !util.IsWithin(w.realRoot, real) {
		w.skipOutside(start, rel, real)
		return nil
	}
	err = w.dir(ctx, start, real, rel, true)
	w.logOutside()
	return err
}

func (w *walker) skipOutside(abs, rel, target string) {
	if len(w.res.outside) < maxOutsideLogs {
		slog.Warn("scanner: link leads outside the library and is not followed; its tracks are left unchanged (add its target as a library instead)",
			"path", abs, "target", target)
	}
	w.res.outside = append(w.res.outside, rel)
	w.res.failed = append(w.res.failed, rel)
}

func (w *walker) logOutside() {
	if n := len(w.res.outside); n > maxOutsideLogs {
		slog.Warn("scanner: more links lead outside the library and were not followed", "library", w.root, "links", n)
	}
}

func (w *walker) follow(abs, dirReal, rel string) (fi fs.FileInfo, real string, ok bool) {
	fi, err := os.Stat(abs)
	if err == nil {
		real, err = util.ResolveLinks(filepath.Join(dirReal, filepath.Base(abs)))
	}
	if err != nil {
		slog.Warn("scanner: cannot follow link; its tracks are left unchanged", "path", abs, "err", err)
		w.res.failed = append(w.res.failed, rel)
		return nil, "", false
	}
	if !util.IsWithin(w.realRoot, real) {
		w.skipOutside(abs, rel, real)
		return nil, "", false
	}
	return fi, real, true
}

func (w *walker) dir(ctx context.Context, abs, real, rel string, isStart bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w.visited[real] {
		return nil
	}
	w.visited[real] = true
	entries, err := os.ReadDir(abs)
	if err != nil {
		if isStart {
			return err
		}
		slog.Warn("scanner: cannot read directory; its tracks are left unchanged", "dir", abs, "err", err)
		w.res.failed = append(w.res.failed, rel)
		return nil
	}
	if len(entries) == 0 && rel != "" {
		w.res.empty = append(w.res.empty, rel)
	}
	lrc := map[string]bool{}
	var cues []string
	for _, e := range entries {
		if e.Name() == IgnoreFile {
			return nil
		}
		switch ext := path.Ext(e.Name()); {
		case ext == ".lrc" || ext == ".LRC":
			lrc[e.Name()] = e.Type().IsRegular()
		case strings.EqualFold(ext, ".cue"):
			if util.IsLink(e.Type()) && !w.inside(real, e.Name()) {
				continue
			}
			cues = append(cues, e.Name())
		}
	}

	type subdir struct{ name, real string }
	var images []string
	var subdirs []subdir
	found := 0
	for _, e := range entries {
		name := e.Name()
		if util.IsHiddenOrSystem(name) {
			continue
		}
		if !addressable(name) {
			slog.Warn(`scanner: skipping a name containing a backslash (library paths treat / and \ as separators)`,
				"path", filepath.Join(abs, name))
			continue
		}
		typ := e.Type()
		childReal := filepath.Join(real, name)
		if util.IsLink(typ) {
			fi, target, ok := w.follow(filepath.Join(abs, name), real, joinRel(rel, name))
			if !ok {
				continue
			}
			typ, childReal = fi.Mode().Type(), target
		}
		switch {
		case typ.IsDir():
			subdirs = append(subdirs, subdir{name, childReal})
		case typ.IsRegular():
			if util.IsImageSuffix(path.Ext(name)) {
				images = append(images, name)
			}
			if !tags.IsAudioFile(name) {
				continue
			}
			fabs := filepath.Join(abs, name)
			fi, err := os.Stat(fabs)
			if err != nil {
				slog.Warn("scanner: cannot stat file", "path", fabs, "err", err)
				w.res.failed = append(w.res.failed, joinRel(rel, name))
				continue
			}
			base := strings.TrimSuffix(name, path.Ext(name))
			w.res.files = append(w.res.files, fileInfo{
				rel:    joinRel(rel, name),
				abs:    fabs,
				size:   fi.Size(),
				mtime:  fi.ModTime().UnixMilli(),
				hasLrc: lrc[base+".lrc"] || lrc[base+".LRC"],
				cue:    dirCue(abs, base, cues),
			})
			found++
		}
	}
	if w.cache != nil {
		w.cache.set(abs, images)
	}
	if w.onDir != nil {
		w.onDir(found)
	}
	for _, d := range subdirs {
		if err := w.dir(ctx, filepath.Join(abs, d.name), d.real, joinRel(rel, d.name), false); err != nil {
			return err
		}
	}
	return nil
}

func (w *walker) inside(dirReal, name string) bool {
	real, err := util.ResolveLinks(filepath.Join(dirReal, name))
	return err == nil && util.IsWithin(w.realRoot, real)
}

func addressable(name string) bool { return !strings.ContainsRune(name, '\\') }

func joinRel(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

func checkRoot(root string) error {
	fi, err := os.Stat(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s does not exist (is the share mounted?)", ErrLibraryUnavailable, root)
		}
		return fmt.Errorf("%w: %v", ErrLibraryUnavailable, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrLibraryUnavailable, root)
	}
	f, err := os.Open(root)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrLibraryUnavailable, err)
	}
	_ = f.Close()
	return nil
}
