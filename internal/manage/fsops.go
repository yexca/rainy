package manage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

var errExists = fmt.Errorf("%w: target file already exists", store.ErrConflict)

func isCrossDevice(err error) bool {
	if errors.Is(err, syscall.EXDEV) {
		return true
	}
	var errno syscall.Errno
	// ERROR_NOT_SAME_DEVICE (17) on Windows.
	return runtime.GOOS == "windows" && errors.As(err, &errno) && errno == 17
}

// Lstat: a dangling link takes a name too.
func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// The check comes first because os.Rename replaces an existing dst.
func moveFile(src, dst string) error {
	if exists(dst) && !sameFile(src, dst) {
		return errExists
	}
	err := os.Rename(src, dst)
	if err == nil || !isCrossDevice(err) {
		return err
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dst) // keep exactly one copy
		return err
	}
	return nil
}

// A rename that only changes case finds its own file at the target where case is ignored.
func sameFile(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
}

// Two steps, as a file system that ignores case may skip a rename that only changes case.
func renameCaseOnly(src, dst string) error {
	if exists(dst) && !sameFile(src, dst) {
		return errExists
	}
	tmp := src + ".rainy-" + randSuffix()
	if err := os.Rename(src, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(tmp, src)
		return err
	}
	return nil
}

func randSuffix() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Lstat, then the same file once open: a link swapped in between is not followed.
func copyFile(src, dst string) (err error) {
	lfi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !lfi.Mode().IsRegular() {
		return fmt.Errorf("%w: refusing to copy non-regular file", util.ErrUnsafePath)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || !os.SameFile(lfi, fi) {
		return fmt.Errorf("%w: refusing to copy non-regular file", util.ErrUnsafePath)
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm()|0o200)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return errExists
		}
		return err
	}
	defer func() {
		if err != nil {
			_ = out.Close()
			_ = os.Remove(dst)
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	return nil
}

var (
	junkFiles = map[string]bool{".ds_store": true, "thumbs.db": true, "ehthumbs.db": true, "desktop.ini": true}
	junkDirs  = map[string]bool{"@eadir": true, ".@__thumb": true}
)

// A link, or a folder that only has a junk file's name, is not junk: removeEmptyDirs deletes
// junk with its content.
func isJunk(e fs.DirEntry) bool {
	name := strings.ToLower(e.Name())
	switch {
	case e.IsDir():
		return junkDirs[name]
	case !e.Type().IsRegular():
		return false
	}
	return junkFiles[name] || strings.HasPrefix(name, "._")
}

func removeEmptyDirs(stop, dir string) {
	stop = filepath.Clean(stop)
	for dir = filepath.Clean(dir); dir != stop && util.IsWithin(stop, dir); dir = filepath.Dir(dir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !isJunk(e) {
				return
			}
		}
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
		if err := os.Remove(dir); err != nil {
			return
		}
	}
}

func DirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".rainy-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func fileWritable(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// TagLib only says that it could not save, so ask the file system first.
func checkWritable(rel, path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return fsErr(rel, err)
	}
	return f.Close()
}

var sidecarExts = []string{".lrc", ".cue"}

func findSidecar(audioAbs string) string { return findSidecarExt(audioAbs, ".lrc") }

func findSidecarExt(audioAbs, ext string) string {
	dir := filepath.Dir(audioAbs)
	want := stem(filepath.Base(audioAbs)) + ext
	if p := filepath.Join(dir, want); isRegularFile(p) {
		return p
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.EqualFold(e.Name(), want) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func sidecarShared(audioAbs string) bool {
	entries, err := os.ReadDir(filepath.Dir(audioAbs))
	if err != nil {
		return false
	}
	self, want := filepath.Base(audioAbs), stem(filepath.Base(audioAbs))
	for _, e := range entries {
		if n := e.Name(); n != self && !e.IsDir() && tags.IsAudioFile(n) && strings.EqualFold(stem(n), want) {
			return true
		}
	}
	return false
}

func ownSidecars(audioAbs string) map[string]string {
	out := map[string]string{}
	for _, ext := range sidecarExts {
		if p := findSidecarExt(audioAbs, ext); p != "" {
			out[ext] = p
		}
	}
	if len(out) == 0 || sidecarShared(audioAbs) {
		return map[string]string{}
	}
	return out
}

func stemTaken(p string) bool {
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		return false
	}
	self, want := filepath.Base(p), stem(filepath.Base(p))
	for _, e := range entries {
		if n := e.Name(); !strings.EqualFold(n, self) && strings.EqualFold(stem(n), want) {
			return true
		}
	}
	return false
}

// Lstat: a sidecar that is a link could lead outside the library.
func isRegularFile(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode().IsRegular()
}

// The rename leaves no truncated file after a crash and replaces a link at p instead of
// following it.
func writeFileAtomic(p string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), ".rainy-tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, 0o644)
	if err := os.Rename(name, p); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func stem(name string) string { return strings.TrimSuffix(name, filepath.Ext(name)) }

type nameIndex struct {
	dirs map[string]map[string]bool
}

func newNameIndex() *nameIndex { return &nameIndex{dirs: map[string]map[string]bool{}} }

func (x *nameIndex) dir(absDir string) map[string]bool {
	absDir = filepath.Clean(absDir)
	m, ok := x.dirs[absDir]
	if ok {
		return m
	}
	m = map[string]bool{}
	if entries, err := os.ReadDir(absDir); err == nil {
		for _, e := range entries {
			m[strings.ToLower(e.Name())] = true
		}
	}
	x.dirs[absDir] = m
	return m
}

func (x *nameIndex) taken(abs string) bool {
	return x.dir(filepath.Dir(abs))[strings.ToLower(filepath.Base(abs))]
}

func (x *nameIndex) reserve(abs string) {
	x.dir(filepath.Dir(abs))[strings.ToLower(filepath.Base(abs))] = true
}

func (x *nameIndex) unique(abs string) string {
	dir, name := filepath.Split(abs)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	cand := abs
	for n := 1; x.taken(cand); n++ {
		suffix := " (" + strconv.Itoa(n) + ")"
		cand = filepath.Join(dir, truncateBytes(base, maxComponent-len(suffix)-len(ext))+suffix+ext)
	}
	x.reserve(cand)
	return cand
}
