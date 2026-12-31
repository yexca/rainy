package util

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrUnsafePath = errors.New("unsafe path")

func SafeJoin(root, rel string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("%w: empty root", ErrUnsafePath)
	}
	if strings.ContainsRune(rel, 0) || strings.ContainsRune(root, 0) {
		return "", fmt.Errorf("%w: NUL byte", ErrUnsafePath)
	}
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) || filepath.IsAbs(rel) ||
		filepath.VolumeName(rel) != "" || hasDriveLetter(rel) {
		return "", fmt.Errorf("%w: absolute path %q", ErrUnsafePath, rel)
	}
	parts := strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' })
	elems := make([]string, 0, len(parts)+1)
	root = filepath.Clean(root)
	elems = append(elems, root)
	for _, p := range parts {
		if p == "." {
			continue
		}
		if p == ".." {
			return "", fmt.Errorf("%w: parent reference in %q", ErrUnsafePath, rel)
		}
		// Windows rewrites names of dots and spaces, and opens streams ("a:b") and devices ("NUL").
		if runtime.GOOS == "windows" && (strings.Trim(p, ". ") == "" || strings.ContainsRune(p, ':') || !filepath.IsLocal(p)) {
			return "", fmt.Errorf("%w: invalid component %q", ErrUnsafePath, p)
		}
		elems = append(elems, p)
	}
	joined := filepath.Join(elems...)
	if !within(root, joined) {
		return "", fmt.Errorf("%w: %q escapes root", ErrUnsafePath, rel)
	}
	return joined, nil
}

func hasDriveLetter(s string) bool {
	return len(s) >= 2 && s[1] == ':' && ((s[0] >= 'a' && s[0] <= 'z') || (s[0] >= 'A' && s[0] <= 'Z'))
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func IsWithin(root, abs string) bool { return within(filepath.Clean(root), filepath.Clean(abs)) }

func EnsureWithinRoot(root, abs string) error {
	realRoot, err := ResolveLinks(root)
	if err != nil {
		return fmt.Errorf("resolving root: %w", err)
	}
	real, missing, err := resolveLinks(abs)
	switch {
	case errors.Is(err, errDangling):
		return fmt.Errorf("%w: %q leads through a dangling link", ErrUnsafePath, abs)
	case errors.Is(err, errUnresolvable):
		return fmt.Errorf("%w: %q leads through a link that cannot be resolved: %v", ErrUnsafePath, abs, err)
	case err != nil:
		return fmt.Errorf("resolving %q: %w", abs, err)
	}
	if !within(realRoot, filepath.Join(real, missing)) {
		return fmt.Errorf("%w: %q resolves outside the library", ErrUnsafePath, abs)
	}
	return nil
}

func ToRel(root, abs string) (string, error) {
	root, abs = filepath.Clean(root), filepath.Clean(abs)
	if !within(root, abs) {
		return "", fmt.Errorf("%w: %q is not inside %q", ErrUnsafePath, abs, root)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return "", nil
	}
	return filepath.ToSlash(rel), nil
}

func PathParts(rel string) (dir, filename, suffix string) {
	rel = strings.Trim(strings.ReplaceAll(rel, `\`, "/"), "/")
	dir, filename = path.Split(rel)
	dir = strings.TrimSuffix(dir, "/")
	suffix = strings.ToLower(strings.TrimPrefix(path.Ext(filename), "."))
	return dir, filename, suffix
}

var systemNames = map[string]bool{
	"@eadir":                    true,
	"#recycle":                  true,
	"#snapshot":                 true,
	"@recycle":                  true,
	"$recycle.bin":              true,
	"lost+found":                true,
	"system volume information": true,
}

func IsHiddenOrSystem(name string) bool {
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	return systemNames[strings.ToLower(name)]
}

func DirSize(root string) (int64, error) {
	var total int64
	var first error
	keep := func(err error) {
		if first == nil {
			first = err
		}
	}
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			keep(err)
			return nil
		}
		if d.Type().IsRegular() {
			fi, err := d.Info()
			if err != nil {
				keep(err)
				return nil
			}
			total += fi.Size()
		}
		return nil
	})
	return total, first
}
