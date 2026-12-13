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

// maxLinks bounds the links resolved for one path, so that a link loop ends in an error.
const maxLinks = 255

var (
	// errDangling: a link, or a link in a link's target, points at nothing.
	errDangling = errors.New("dangling link")
	// errUnresolvable: a link whose target cannot be read or has a form Rainy cannot place
	// (an unsupported kind of Windows reparse point, a drive-relative target), or a loop.
	errUnresolvable = errors.New("unresolvable link")
)

// IsLink reports whether mode, as os.Lstat or a directory entry reports it, may be a link
// that the OS follows: a symbolic link or, on Windows, a reparse point that Go reports as an
// irregular file — directory junctions and volume mount points (since Go 1.23,
// filepath.EvalSymlinks no longer resolves those either). Resolve such an entry with
// ResolveLinks before following it; an irregular file that is no link (a compressed or cloud
// placeholder file) resolves to itself.
func IsLink(mode fs.FileMode) bool {
	if mode&fs.ModeSymlink != 0 {
		return true
	}
	return runtime.GOOS == "windows" && mode&fs.ModeIrregular != 0 && !mode.IsDir()
}

// ResolveLinks returns the absolute, clean form of p with every link in it resolved:
// symbolic links and, on Windows, directory junctions and mount points. Unlike
// filepath.EvalSymlinks it resolves junctions, so the result is where the OS really goes.
// p must exist (an error wrapping fs.ErrNotExist otherwise); a dangling link, a link that
// cannot be read in the middle of p, or a link loop is an error too.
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

// resolveLinks resolves the links in the absolute form of p. It returns the resolved path of
// the longest existing prefix of p and the part of p below it that does not exist yet (""
// when p exists). Only components of p itself may be missing: a missing component in a
// link's target is a dangling link (errDangling), since creating a file there would follow
// the link.
func resolveLinks(p string) (real, missing string, err error) {
	p, err = filepath.Abs(p)
	if err != nil {
		return "", "", err
	}
	sep := string(filepath.Separator)
	vol := filepath.VolumeName(p)
	dest := vol + sep // resolved so far: always a link-free directory that exists
	orig := p[len(vol):]
	pending := "" // components of link targets, consumed before the rest of orig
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
				// A final irregular file that is no link: the file itself.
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
			// Junctions and mount points always hold absolute targets; a Windows target
			// relative to a drive ("C:x", `\x`) depends on process state.
			return "", "", &fs.PathError{Op: "resolve", Path: next, Err: fmt.Errorf("%w: target %q", errUnresolvable, target)}
		}
		// A relative target continues from the link's directory, dest.
		if pending != "" {
			target += sep + pending
		}
		pending = target
	}
	return normalizeResolved(dest), "", nil
}

// cutComponent splits the first path component off s (separators are ASCII, so scanning
// bytes is safe for UTF-8 names).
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

// normalizeResolved gives a link-free path the spelling the file system uses. On Windows,
// filepath.EvalSymlinks expands short (8.3) names and fixes the case of each component, so
// that a link target written differently from a library root still compares equal; with no
// links left in p it changes nothing else. Elsewhere p is returned unchanged.
func normalizeResolved(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	if n, err := filepath.EvalSymlinks(p); err == nil {
		return n
	}
	return p
}
