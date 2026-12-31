package util

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

const maxLinks = 255

var (
	errDangling     = errors.New("dangling link")
	errUnresolvable = errors.New("unresolvable link")
)

func IsLink(mode fs.FileMode) bool {
	if mode&fs.ModeSymlink != 0 {
		return true
	}
	return runtime.GOOS == "windows" && mode&fs.ModeIrregular != 0 && !mode.IsDir()
}

func ResolveLinks(p string) (string, error) {
	real, missing, err := resolveLinks(p)
	if err != nil {
		return "", err
	}
	if missing != "" {
		return "", &fs.PathError{Op: "resolve", Path: p, Err: fs.ErrNotExist}
	}
	return real, nil
}

func resolveLinks(p string) (real, missing string, err error) {
	p, err = filepath.Abs(p)
	if err != nil {
		return "", "", err
	}
	sep := string(filepath.Separator)
	vol := filepath.VolumeName(p)
	dest := vol + sep // always without links, and existing
	orig := p[len(vol):]
	pending := ""
	links := 0
	for pending != "" || orig != "" {
		var name string
		fromLink := pending != ""
		if fromLink {
			name, pending = cutComponent(pending)
		} else {
			name, orig = cutComponent(orig)
		}
		switch name {
		case "", ".":
			continue
		case "..":
			// Only link targets contain "..": dest has no links, so going up is lexical.
			dest = filepath.Dir(dest)
			continue
		}
		next := filepath.Join(dest, name)
		last := pending == "" && orig == ""
		fi, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			if fromLink {
				return "", "", &fs.PathError{Op: "resolve", Path: next, Err: errDangling}
			}
			return normalizeResolved(dest), filepath.Join(name, orig), nil
		}
		if err != nil {
			return "", "", err
		}
		if !IsLink(fi.Mode()) {
			if !last && !fi.IsDir() {
				return "", "", &fs.PathError{Op: "resolve", Path: next, Err: syscall.ENOTDIR}
			}
			dest = next
			continue
		}
		target, err := os.Readlink(next)
		if err != nil {
			if last && fi.Mode()&fs.ModeSymlink == 0 {
				// Not a link after all, such as a compressed or cloud placeholder file.
				dest = next
				continue
			}
			return "", "", &fs.PathError{Op: "resolve", Path: next, Err: fmt.Errorf("%w: %v", errUnresolvable, err)}
		}
		if links++; links > maxLinks {
			return "", "", &fs.PathError{Op: "resolve", Path: p, Err: fmt.Errorf("%w: too many links", errUnresolvable)}
		}
		switch {
		case filepath.IsAbs(target):
			tv := filepath.VolumeName(target)
			dest, target = tv+sep, target[len(tv):]
		case target == "" || fi.Mode()&fs.ModeSymlink == 0 || filepath.VolumeName(target) != "" || os.IsPathSeparator(target[0]):
			// Junctions and mount points always hold absolute targets; a target relative to a
			// drive ("C:x", `\x`) depends on process state.
			return "", "", &fs.PathError{Op: "resolve", Path: next, Err: fmt.Errorf("%w: target %q", errUnresolvable, target)}
		}
		if pending != "" {
			target += sep + pending
		}
		pending = target
	}
	return normalizeResolved(dest), "", nil
}

func cutComponent(s string) (name, rest string) {
	i := 0
	for i < len(s) && os.IsPathSeparator(s[i]) {
		i++
	}
	s = s[i:]
	for j := 0; j < len(s); j++ {
		if os.IsPathSeparator(s[j]) {
			return s[:j], s[j+1:]
		}
	}
	return s, ""
}

// Without links left in p, EvalSymlinks only expands short (8.3) names and fixes the case,
// so that a link target spelled differently from the root still compares equal.
func normalizeResolved(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	if n, err := filepath.EvalSymlinks(p); err == nil {
		return n
	}
	return p
}
