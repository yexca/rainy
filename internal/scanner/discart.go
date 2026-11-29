package scanner

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
)

// discImageRe matches disc art: a picture of a disc's printed face named "disc", "disk" or
// "cd", optionally followed by its disc number ("disc.jpg", "cd2.png", "Disc 1.webp",
// "disk-03.jpeg"). The image suffix is checked when the folder is listed.
var discImageRe = regexp.MustCompile(`(?i)^(?:disc|disk|cd)(?:[\s._-]*(\d{1,3}))?\.[^.]+$`)

// discDir is a folder that may hold an album's disc art: a folder of its tracks, or the parent
// of its per-disc folders. disc is the disc a numberless image in it belongs to: the lowest
// disc of the tracks in it (0 for a parent folder, which takes the album's lowest disc).
type discDir struct {
	abs  string
	disc int
}

// findDiscArt returns the disc art found in dirs (in priority order) for discs 1..maxDisc:
// disc number → absolute path. A numbered image ("disc2.jpg") names its disc wherever it is;
// a numberless one ("disc.jpg") belongs to its folder's disc and only counts when no
// numbered image claims that disc, one in a folder of the disc's tracks before one in a
// parent folder. Within a folder names are tried alphabetically. known is false when a
// folder could not be listed (share offline): the stored art must then be kept.
func findDiscArt(cache *dirCache, dirs []discDir, lowest, maxDisc int) (art map[int]string, known bool) {
	art = map[int]string{}
	type match struct {
		path string
		disc int
	}
	var numbered, numberless, parents []match
	for _, d := range dirs {
		names, ok := cache.list(d.abs)
		if !ok {
			return nil, false
		}
		names = slices.Clone(names)
		slices.Sort(names)
		for _, n := range names {
			m := discImageRe.FindStringSubmatch(n)
			if m == nil {
				continue
			}
			p := filepath.Join(d.abs, n)
			switch {
			case m[1] != "":
				disc, _ := strconv.Atoi(m[1])
				numbered = append(numbered, match{p, disc})
			case d.disc > 0:
				numberless = append(numberless, match{p, d.disc})
			default:
				parents = append(parents, match{p, lowest})
			}
		}
	}
	for _, m := range slices.Concat(numbered, numberless, parents) {
		if m.disc < 1 || m.disc > maxDisc {
			continue
		}
		if _, taken := art[m.disc]; !taken {
			art[m.disc] = m.path
		}
	}
	return art, true
}
