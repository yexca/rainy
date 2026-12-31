package scanner

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
)

var discImageRe = regexp.MustCompile(`(?i)^(?:disc|disk|cd)(?:[\s._-]*(\d{1,3}))?\.[^.]+$`)

type discDir struct {
	abs  string
	disc int
}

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
