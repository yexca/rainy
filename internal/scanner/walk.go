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

// offlineDirMinTracks: a directory that held at least this many tracks and is now completely
// empty is taken for an offline mount point (see libScan.guardEmptyDirs).
const offlineDirMinTracks = 20

// IgnoreFile marks a directory (and its subtree) as excluded from scanning.
const IgnoreFile = ".rainyignore"

// fileInfo is one audio file found on disk.
type fileInfo struct {
	rel    string // library-relative, forward slashes
	abs    string
	size   int64
	mtime  int64 // unix ms
	hasLrc bool
	cue    cueFile // sidecar <basename>.cue (zero when none)
}

// walkResult is the outcome of walking a (sub)tree.
type walkResult struct {
	files  []fileInfo
	failed []string // relative dirs that could not be read (their tracks are left alone)
	empty  []string // relative dirs (below the start) without any entry at all
	// outside lists the links (relative paths) that lead out of the library root and were
	// not followed; they are in failed too, so tracks already indexed behind them stay.
	outside []string
}

// underFailed reports whether rel lies inside a directory that could not be read.
func (w *walkResult) underFailed(rel string) bool {
	for _, d := range w.failed {
		if d == "" || rel == d || strings.HasPrefix(rel, d+"/") {
			return true
		}
	}
	return false
}

// dirCache remembers the image files of directories (absolute path → image names; nil for
// a directory that could not be listed) so cover detection after a walk needs no extra I/O.
// A directory listed by the cache itself keeps a linked image only when the link resolves
// inside the library root holding the directory (setRoots), as the walker does.
type dirCache struct {
	images map[string][]string
	roots  []string
}

func newDirCache() *dirCache { return &dirCache{images: map[string][]string{}} }

// setRoots sets the library roots that linked images must stay inside.
func (c *dirCache) setRoots(roots []string) { c.roots = roots }

// rootOf returns the library root holding absDir ("" when none does).
func (c *dirCache) rootOf(absDir string) string {
	for _, r := range c.roots {
		if util.IsWithin(r, absDir) {
			return r
		}
	}
	return ""
}

// set records the image names of a directory that was listed successfully.
func (c *dirCache) set(absDir string, images []string) {
	if images == nil {
		images = []string{} // nil marks an unreadable directory
	}
	c.images[filepath.Clean(absDir)] = images
}

// find returns the absolute path of the first image in absDir matching patterns. ok is
// false when absDir cannot be listed (share offline, permissions): the caller must then
// keep what it knows instead of concluding that there is no image.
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

// list returns the image names of absDir (listing it when it is not cached yet); ok is false
// when it cannot be listed. The slice is shared: callers must not modify it.
func (c *dirCache) list(absDir string) (names []string, ok bool) {
	absDir = filepath.Clean(absDir)
	names, cached := c.images[absDir]
	if !cached {
		// A directory outside every library root, or behind a link out of its root, counts as
		// unreadable (current covers are kept), like a directory the walker did not follow.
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

// listImages returns the names of the image files in dir: regular files, and links to
// regular files that resolve inside root (none when root is "").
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

// maxOutsideLogs bounds the links out of the library logged one by one per walk.
const maxOutsideLogs = 10

// walker walks a library subtree. Links (symbolic links, and on Windows directory
// junctions) are followed only while they resolve inside the library root: everything the
// scanner indexes can then also be served and edited, since every read and write checks
// util.EnsureWithinRoot. A link leading out of the root is treated like an unreadable
// directory: not followed, and the tracks indexed behind it are left unchanged.
type walker struct {
	root     string
	realRoot string // root with its links resolved
	cache    *dirCache
	visited  map[string]bool // real paths of visited dirs (link loop protection)
	res      walkResult
	onDir    func(files int) // progress callback (audio files found in a dir)
}

// walk walks root/rel. A missing or unreadable start directory is an error.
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
		return err // fs.ErrNotExist for a missing start
	}
	if !util.IsWithin(w.realRoot, real) {
		// The start lies behind a link out of the library.
		w.skipOutside(start, rel, real)
		return nil
	}
	err = w.dir(ctx, start, real, rel, true)
	w.logOutside()
	return err
}

// skipOutside records a link (or a start below one) that leads out of the library root:
// it is not followed and the tracks indexed behind it are left unchanged.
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

// follow resolves the link at abs (in a directory whose resolved path is dirReal). ok is
// false when the link cannot be followed: dangling or unreadable (a share offline) or
// leading out of the library; it is then recorded as failed so its tracks stay unchanged.
func (w *walker) follow(abs, dirReal, rel string) (fi fs.FileInfo, real string, ok bool) {
	fi, err := os.Stat(abs)
	if err == nil {
		real, err = util.ResolveLinks(filepath.Join(dirReal, filepath.Base(abs)))
	}
	if err != nil {
		// A dangling link is indistinguishable from a link to a share that is offline:
		// leave whatever the database has under it alone.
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

// dir walks the directory abs; real is its path with links resolved.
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
	var cues []string // in name order, like os.ReadDir
	for _, e := range entries {
		if e.Name() == IgnoreFile {
			return nil // excluded subtree
		}
		switch ext := path.Ext(e.Name()); {
		case ext == ".lrc" || ext == ".LRC":
			lrc[e.Name()] = true
		case strings.EqualFold(ext, ".cue"):
			if util.IsLink(e.Type()) && !w.inside(real, e.Name()) {
				continue // a sheet linked from outside the library is never read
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
		// Symlinks, and on Windows directory junctions (reported as irregular files), are
		// followed while they stay inside the library.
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

// inside reports whether the link name in the directory dirReal (resolved) resolves inside
// the library root.
func (w *walker) inside(dirReal, name string) bool {
	real, err := util.ResolveLinks(filepath.Join(dirReal, name))
	return err == nil && util.IsWithin(w.realRoot, real)
}

// addressable reports whether a directory entry name can be part of a library-relative
// path: util.SafeJoin and util.PathParts treat `\` as a separator on every OS, so a Linux
// file named `AC\DC.mp3` could never be opened again through its stored path.
func addressable(name string) bool { return !strings.ContainsRune(name, '\\') }

func joinRel(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// checkRoot verifies that a library root exists and is a readable directory.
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
