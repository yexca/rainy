package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

var artistImagePatterns = []string{"artist.*"}

type artistFolderRow struct {
	ArtistID  string `db:"artist_id"`
	Name      string `db:"name"`
	AlbumID   string `db:"album_id"`
	LibraryID int64  `db:"library_id"`
	Dir       string `db:"dir"`
	N         int    `db:"n"`
}

const artistFolderSelect = `SELECT ta.artist_id, MIN(ta.name) AS name, t.album_id, t.library_id, t.dir, COUNT(*) AS n
	FROM tracks t JOIN track_artists ta ON ta.track_id = t.id AND ta.role = 'album_artist'
	WHERE t.missing = 0`

const artistFolderGroup = ` GROUP BY ta.artist_id, t.album_id, t.library_id, t.dir`

type libDir struct {
	lib int64
	rel string
}

type artistFolders struct {
	rows   []artistFolderRow
	seen   map[artistFolderRow]bool
	loaded map[libDir]bool
}

func newArtistFolders() *artistFolders {
	return &artistFolders{seen: map[artistFolderRow]bool{}, loaded: map[libDir]bool{}}
}

func (f *artistFolders) add(rows []artistFolderRow) {
	for _, r := range rows {
		if !f.seen[r] {
			f.seen[r] = true
			f.rows = append(f.rows, r)
		}
	}
}

func (f *artistFolders) load(ctx context.Context, s *Scanner, cond string, args ...any) error {
	var rows []artistFolderRow
	if err := s.st.DB().R.SelectContext(ctx, &rows, artistFolderSelect+cond+artistFolderGroup, args...); err != nil {
		return err
	}
	f.add(rows)
	return nil
}

func (f *artistFolders) loadIn(ctx context.Context, s *Scanner, col string, ids []string) error {
	for _, chunk := range chunkStrings(ids, 400) {
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if err := f.load(ctx, s, ` AND `+col+` IN (`+placeholders(len(chunk))+`)`, args...); err != nil {
			return err
		}
	}
	return nil
}

func (f *artistFolders) loadUnder(ctx context.Context, s *Scanner, dirs []libDir) error {
	for _, d := range dirs {
		if f.loaded[d] {
			continue
		}
		// "0" sorts right after "/": the range holds exactly the paths below d.
		if err := f.load(ctx, s, ` AND t.library_id = ? AND (t.dir = ? OR (t.dir >= ? AND t.dir < ?))`,
			d.lib, d.rel, d.rel+"/", d.rel+"0"); err != nil {
			return err
		}
		f.loaded[d] = true
	}
	return nil
}

func (f *artistFolders) artists() map[string]bool {
	out := map[string]bool{}
	for _, r := range f.rows {
		out[r.ArtistID] = true
	}
	return out
}

func (f *artistFolders) candidateDirs(artists map[string]bool) []libDir {
	var out []libDir
	seen := map[libDir]bool{}
	for _, r := range f.rows {
		if !artists[r.ArtistID] {
			continue
		}
		for _, d := range artistImageDirs(r) {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

func artistImageDirs(r artistFolderRow) []libDir {
	dir := albumDir(r.Dir)
	if dir == "" {
		return nil
	}
	if parent := path.Dir(dir); parent != "." && parent != "" {
		return []libDir{{r.LibraryID, parent}, {r.LibraryID, dir}}
	}
	return []libDir{{r.LibraryID, dir}}
}

type folderAlbums struct {
	albums       map[string]bool
	artistAlbums map[string]map[string]bool
	names        map[string]string
}

func (f *artistFolders) folderContents() map[libDir]*folderAlbums {
	out := map[libDir]*folderAlbums{}
	for _, r := range f.rows {
		for _, d := range artistImageDirs(r) {
			c := out[d]
			if c == nil {
				c = &folderAlbums{albums: map[string]bool{}, artistAlbums: map[string]map[string]bool{}, names: map[string]string{}}
				out[d] = c
			}
			c.albums[r.AlbumID] = true
			if c.artistAlbums[r.ArtistID] == nil {
				c.artistAlbums[r.ArtistID] = map[string]bool{}
			}
			c.artistAlbums[r.ArtistID][r.AlbumID] = true
			c.names[r.ArtistID] = r.Name
		}
	}
	return out
}

// Folded first, so that a full-width or upper-case article is stripped too.
func artistNameKey(name string, articles []string) string {
	if k := util.SortName(util.NormalizeSearch(name), articles); k != "" {
		return k
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func folderOwners(dir string, c *folderAlbums, articles []string) map[string]bool {
	out := map[string]bool{}
	if c == nil {
		return out
	}
	if want := artistNameKey(path.Base(dir), articles); want != "" {
		for id, name := range c.names {
			if artistNameKey(name, articles) == want {
				out[id] = true
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	best, bestN, tie := "", 0, false
	for id, albums := range c.artistAlbums {
		switch n := len(albums); {
		case n > bestN:
			best, bestN, tie = id, n, false
		case n == bestN:
			tie = true
		}
	}
	if !tie && bestN*2 > len(c.albums) {
		out[best] = true
	}
	return out
}

const namedArtistsDir = ".artists"

type artistLibRow struct {
	ArtistID  string `db:"artist_id"`
	Name      string `db:"name"`
	LibraryID int64  `db:"library_id"`
	N         int    `db:"n"`
}

const artistLibSelect = `SELECT ta.artist_id, ta.name, t.library_id, COUNT(*) AS n
	FROM tracks t JOIN track_artists ta ON ta.track_id = t.id
	WHERE t.missing = 0`

const artistLibGroup = ` GROUP BY ta.artist_id, ta.name, t.library_id`

type artistLibs struct {
	libs  []int64
	names []string
}

func (s *Scanner) loadArtistLibs(ctx context.Context, ids []string) (map[string]*artistLibs, error) {
	var rows []artistLibRow
	if ids == nil {
		if err := s.st.DB().R.SelectContext(ctx, &rows, artistLibSelect+artistLibGroup); err != nil {
			return nil, err
		}
	}
	for _, chunk := range chunkStrings(ids, 400) {
		var part []artistLibRow
		if err := s.st.DB().R.SelectContext(ctx, &part, artistLibSelect+` AND ta.artist_id IN (`+placeholders(len(chunk))+`)`+
			artistLibGroup, anyStrings(chunk)...); err != nil {
			return nil, err
		}
		rows = append(rows, part...)
	}
	libN := map[string]map[int64]int{}
	nameN := map[string]map[string]int{}
	for _, r := range rows {
		if libN[r.ArtistID] == nil {
			libN[r.ArtistID], nameN[r.ArtistID] = map[int64]int{}, map[string]int{}
		}
		libN[r.ArtistID][r.LibraryID] += r.N
		nameN[r.ArtistID][r.Name] += r.N
	}
	out := make(map[string]*artistLibs, len(libN))
	for id, libs := range libN {
		a := &artistLibs{}
		for l := range libs {
			a.libs = append(a.libs, l)
		}
		sort.Slice(a.libs, func(i, j int) bool {
			if libs[a.libs[i]] != libs[a.libs[j]] {
				return libs[a.libs[i]] > libs[a.libs[j]]
			}
			return a.libs[i] < a.libs[j]
		})
		names := nameN[id]
		for n := range names {
			a.names = append(a.names, n)
		}
		sort.Slice(a.names, func(i, j int) bool {
			if names[a.names[i]] != names[a.names[j]] {
				return names[a.names[i]] > names[a.names[j]]
			}
			return a.names[i] < a.names[j]
		})
		out[id] = a
	}
	return out, nil
}

type namedImages struct {
	dir   string
	byKey map[string][]string
	ok    bool // false when the folder exists but cannot be listed
}

func loadNamedImages(root string, articles []string) namedImages {
	n := namedImages{byKey: map[string][]string{}, ok: true}
	dir, err := util.SafeJoin(root, namedArtistsDir)
	if err != nil {
		return n
	}
	n.dir = dir
	fi, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !fi.IsDir()) {
		return n
	}
	if err == nil {
		err = util.EnsureWithinRoot(root, dir)
		if errors.Is(err, util.ErrUnsafePath) {
			return n
		}
	}
	var names []string
	if err == nil {
		names, err = listImages(root, dir)
	}
	if err != nil {
		n.ok = false
		return n
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		if k := artistNameKey(strings.TrimSuffix(name, path.Ext(name)), articles); k != "" {
			n.byKey[k] = append(n.byKey[k], name)
		}
	}
	return n
}

func (n namedImages) match(names []string, articles []string) string {
	for _, name := range names {
		cands := n.byKey[artistNameKey(name, articles)]
		if len(cands) == 0 {
			continue
		}
		pick := cands[0]
		for _, c := range cands {
			if strings.TrimSuffix(c, path.Ext(c)) == name {
				pick = c
				break
			}
		}
		return filepath.Join(n.dir, pick)
	}
	return ""
}

func affectedNeighbours(f *artistFolders, around []libDir, targets map[string]bool, cur map[string]string,
	articles []string, cache *dirCache, unavailable func(int64) bool, abs func(int64, string) string) map[string]bool {
	out := map[string]bool{}
	contents := f.folderContents()
	aroundAbs := map[string]bool{}
	for _, d := range around {
		p := abs(d.lib, d.rel)
		if p == "" || unavailable(d.lib) {
			continue
		}
		p = filepath.Clean(p)
		aroundAbs[p] = true
		c := contents[d]
		if c == nil {
			continue
		}
		owners := folderOwners(d.rel, c, articles)
		listed, img, known := false, "", true
		for id := range owners {
			if targets[id] {
				continue
			}
			if !listed {
				img, known = cache.find(p, artistImagePatterns)
				listed = true
			}
			if !known || img != "" && img != cur[id] {
				out[id] = true
			}
		}
	}
	// Album artist there or not: it may just have been taken off the album that gave it the folder.
	for id, img := range cur {
		if img != "" && !targets[id] && aroundAbs[filepath.Dir(img)] {
			out[id] = true
		}
	}
	return out
}

func (s *Scanner) updateArtistImages(ctx context.Context, albumIDs []string, set model.Settings, cache *dirCache,
	unavailable func(int64) bool, abs func(int64, string) string) (changed bool, err error) {
	curImages, err := s.pathColumn(ctx, `SELECT id, image_path AS p FROM artists`)
	if err != nil {
		return changed, err
	}
	articles := set.IgnoredArticleList()
	f := newArtistFolders()
	var targets map[string]bool
	var libs map[string]*artistLibs
	if albumIDs == nil {
		if err := f.load(ctx, s, ""); err != nil {
			return changed, fmt.Errorf("listing artist folders: %w", err)
		}
		var err error
		if libs, err = s.loadArtistLibs(ctx, nil); err != nil {
			return changed, fmt.Errorf("listing artist libraries: %w", err)
		}
		targets = map[string]bool{}
		for id := range libs {
			targets[id] = true
		}
	} else {
		// folderOwners needs whole folders: first those around the albums, then those of every target.
		targets = map[string]bool{}
		for _, chunk := range chunkStrings(albumIDs, 400) {
			var part []string
			if err := s.st.DB().R.SelectContext(ctx, &part, `SELECT DISTINCT ta.artist_id
				FROM tracks t JOIN track_artists ta ON ta.track_id = t.id
				WHERE t.missing = 0 AND t.album_id IN (`+placeholders(len(chunk))+`)`, anyStrings(chunk)...); err != nil {
				return changed, fmt.Errorf("listing album artists: %w", err)
			}
			for _, id := range part {
				targets[id] = true
			}
		}
		if err := f.loadIn(ctx, s, "t.album_id", albumIDs); err != nil {
			return changed, fmt.Errorf("listing artist folders: %w", err)
		}
		around := f.candidateDirs(f.artists())
		if err := f.loadUnder(ctx, s, around); err != nil {
			return changed, fmt.Errorf("listing artist folders: %w", err)
		}
		for id := range affectedNeighbours(f, around, targets, curImages, articles, cache, unavailable, abs) {
			targets[id] = true
		}
		ids := keys(targets)
		if err := f.loadIn(ctx, s, "ta.artist_id", ids); err != nil {
			return changed, fmt.Errorf("listing artist folders: %w", err)
		}
		if err := f.loadUnder(ctx, s, f.candidateDirs(targets)); err != nil {
			return changed, fmt.Errorf("listing artist folders: %w", err)
		}
		var err error
		if libs, err = s.loadArtistLibs(ctx, ids); err != nil {
			return changed, fmt.Errorf("listing artist libraries: %w", err)
		}
	}
	rows := append([]artistFolderRow(nil), f.rows...)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].N != rows[j].N {
			return rows[i].N > rows[j].N
		}
		return rows[i].Dir < rows[j].Dir
	})
	type artistInfo struct {
		parents, own []string
		seen         map[string]bool
	}
	contents := f.folderContents()
	owners := map[libDir]map[string]bool{}
	folders := map[string]*artistInfo{}
	for _, r := range rows {
		if !targets[r.ArtistID] || unavailable(r.LibraryID) {
			continue
		}
		a := folders[r.ArtistID]
		if a == nil {
			a = &artistInfo{seen: map[string]bool{}}
			folders[r.ArtistID] = a
		}
		dirs := artistImageDirs(r)
		for i, d := range dirs {
			o, ok := owners[d]
			if !ok {
				o = folderOwners(d.rel, contents[d], articles)
				owners[d] = o
			}
			p := abs(d.lib, d.rel)
			if !o[r.ArtistID] || p == "" || a.seen[p] {
				continue
			}
			a.seen[p] = true
			if i == 0 && len(dirs) == 2 {
				a.parents = append(a.parents, p)
			} else {
				a.own = append(a.own, p)
			}
		}
	}
	named := map[int64]namedImages{}
	namedIn := func(lib int64) namedImages {
		n, ok := named[lib]
		if !ok {
			n = loadNamedImages(abs(lib, ""), articles)
			named[lib] = n
		}
		return n
	}
	var errs []error
	for _, id := range keys(targets) {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		cur, ok := curImages[id]
		l := libs[id]
		if !ok || l == nil || slices.ContainsFunc(l.libs, unavailable) {
			continue
		}
		img, known := "", true
		for _, lib := range l.libs {
			n := namedIn(lib)
			if !n.ok {
				known = false
				break
			}
			if img = n.match(l.names, articles); img != "" {
				break
			}
		}
		if img == "" && known {
			if a := folders[id]; a != nil {
				img, known = findFirst(cache, append(a.parents, a.own...), artistImagePatterns)
			}
		}
		if !known || cur == img {
			continue
		}
		changed = true
		if err := s.st.SetArtistImagePath(ctx, id, img); err != nil && !errors.Is(err, store.ErrNotFound) {
			errs = append(errs, err)
		}
	}
	return changed, errors.Join(errs...)
}
