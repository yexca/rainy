package store

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"rainy/internal/model"
)

type libraryScopeKey struct{}

type libraryScope struct {
	libraries []int64
	folders   []model.LibraryFolder
}

func WithLibraryScope(ctx context.Context, ids []int64, folders ...model.LibraryFolder) context.Context {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if ids == nil {
		ids = []int64{}
	}
	sc := libraryScope{libraries: ids}
	for _, f := range folders {
		if p, ok := model.CleanFolderPath(f.Path); ok && p == f.Path && !slices.Contains(ids, f.LibraryID) {
			sc.folders = append(sc.folders, f)
		}
	}
	return context.WithValue(ctx, libraryScopeKey{}, sc)
}

func LibraryScope(ctx context.Context) ([]int64, bool) {
	sc, ok := ctx.Value(libraryScopeKey{}).(libraryScope)
	if !ok {
		return nil, false
	}
	return sc.visibleLibraries(), true
}

func (sc libraryScope) visibleLibraries() []int64 {
	ids := slices.Clone(sc.libraries)
	for _, f := range sc.folders {
		ids = append(ids, f.LibraryID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func CanReadLibrary(ctx context.Context, id int64) bool {
	ids, restricted := LibraryScope(ctx)
	return !restricted || slices.Contains(ids, id)
}

func CanReadPath(ctx context.Context, libraryID int64, relPath string) bool {
	sc, restricted := ctx.Value(libraryScopeKey{}).(libraryScope)
	if !restricted {
		return true
	}
	if slices.Contains(sc.libraries, libraryID) {
		return true
	}
	relPath = strings.Trim(strings.ReplaceAll(relPath, "\\", "/"), "/")
	if relPath == "" {
		return false
	}
	for _, f := range sc.folders {
		if f.LibraryID != libraryID {
			continue
		}
		if relPath == f.Path || strings.HasPrefix(relPath, f.Path+"/") {
			return true
		}
	}
	return false
}

// The ids are integers, so inlining them is safe and adds no bind parameters.
func inList(col string, ids []int64) string {
	if len(ids) == 0 {
		return "0"
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return col + " IN (" + strings.Join(parts, ", ") + ")"
}

// Folder paths are inlined like library ids, so that scope conditions add no bind parameters.
func sqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// "" without a scope, "0" when nothing is readable.
func libraryCond(ctx context.Context, col string) string {
	ids, restricted := LibraryScope(ctx)
	if !restricted {
		return ""
	}
	return inList(col, ids)
}

// Up to this many paths each OR branch seeks in the (library_id, dir) index; SQLite is slow to parse and plan more,
// so json_each replaces them.
const folderListThreshold = 16

func trackCond(ctx context.Context, prefix string) string {
	sc, restricted := ctx.Value(libraryScopeKey{}).(libraryScope)
	if !restricted {
		return ""
	}
	return scopeCond(prefix, sc.libraries, sc.folders, folderSetTerm)
}

// For queries that walk many tracks: the directories below a long folder list are looked up once.
func trackSetCond(ctx context.Context, prefix string) string {
	sc, restricted := ctx.Value(libraryScopeKey{}).(libraryScope)
	if !restricted {
		return ""
	}
	return scopeCond(prefix, sc.libraries, sc.folders, folderDirsTerm)
}

// The range ('0' follows '/') uses the (library_id, dir) index and skips siblings such as "a b" or "ab".
func folderTerm(prefix string, id int64, path string) string {
	lib, dir := prefix+"library_id", prefix+"dir"
	return "(" + lib + " = " + strconv.FormatInt(id, 10) + " AND (" + dir + " = " + sqlString(path) +
		" OR (" + dir + " >= " + sqlString(path+"/") + " AND " + dir + " < " + sqlString(path+"0") + ")))"
}

func folderSetTerm(prefix string, id int64, paths []string) string {
	raw, err := json.Marshal(paths)
	if err != nil {
		return folderTerms(prefix, id, paths)
	}
	lib, dir := prefix+"library_id", prefix+"dir"
	return "(" + lib + " = " + strconv.FormatInt(id, 10) +
		" AND EXISTS (SELECT 1 FROM json_each(" + sqlString(string(raw)) + ") _f" +
		" WHERE " + dir + " = _f.value OR (" + dir + " >= _f.value || '/' AND " + dir + " < _f.value || '0')))"
}

// The set does not depend on the track, so SQLite builds it once, with one index seek per path.
func folderDirsTerm(prefix string, id int64, paths []string) string {
	raw, err := json.Marshal(paths)
	if err != nil {
		return folderTerms(prefix, id, paths)
	}
	lib := strconv.FormatInt(id, 10)
	list := "json_each(" + sqlString(string(raw)) + ") _f"
	return "(" + prefix + "library_id = " + lib + " AND " + prefix + "dir IN (SELECT _f.value FROM " + list +
		" UNION ALL SELECT _d.dir FROM " + list + " CROSS JOIN tracks _d INDEXED BY idx_tracks_dir" +
		" WHERE _d.library_id = " + lib + " AND _d.dir >= _f.value || '/' AND _d.dir < _f.value || '0'))"
}

// Only if encoding the paths as JSON failed, which it cannot for strings.
func folderTerms(prefix string, id int64, paths []string) string {
	terms := make([]string, len(paths))
	for i, p := range paths {
		terms[i] = folderTerm(prefix, id, p)
	}
	return orTree(terms)
}

func scopeCond(prefix string, libraries []int64, folders []model.LibraryFolder, manyFolders func(string, int64, []string) string) string {
	var parts []string
	if len(libraries) > 0 {
		parts = append(parts, inList(prefix+"library_id", libraries))
	}
	byLib := map[int64][]string{}
	var libIDs []int64
	for _, f := range folders {
		if slices.Contains(libraries, f.LibraryID) {
			continue
		}
		if _, ok := byLib[f.LibraryID]; !ok {
			libIDs = append(libIDs, f.LibraryID)
		}
		byLib[f.LibraryID] = append(byLib[f.LibraryID], f.Path)
	}
	slices.Sort(libIDs)
	for _, lid := range libIDs {
		ps := byLib[lid]
		slices.Sort(ps)
		ps = slices.Compact(ps)
		if len(ps) > folderListThreshold {
			parts = append(parts, manyFolders(prefix, lid, ps))
			continue
		}
		for _, p := range ps {
			parts = append(parts, folderTerm(prefix, lid, p))
		}
	}
	if len(parts) == 0 {
		return "0"
	}
	return orTree(parts)
}

func programsCond(prefix string, p Programs) string {
	folders := make([]model.LibraryFolder, len(p.Folders))
	for i, f := range p.Folders {
		folders[i] = model.LibraryFolder{LibraryID: f.LibraryID, Path: f.Path}
	}
	return scopeCond(prefix, p.Libraries, folders, folderSetTerm)
}

// Nested halves keep the expression about log2(n) deep: SQLite limits its depth.
func orTree(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	mid := len(parts) / 2
	return "(" + orTree(parts[:mid]) + " OR " + orTree(parts[mid:]) + ")"
}

func andLibrary(ctx context.Context, col string) string {
	if c := libraryCond(ctx, col); c != "" {
		return " AND " + c
	}
	return ""
}

func andTrack(ctx context.Context, prefix string) string {
	if c := trackCond(ctx, prefix); c != "" {
		return " AND " + c
	}
	return ""
}

func TracksFrom(ctx context.Context) string {
	c := trackCond(ctx, "")
	if c == "" {
		return "tracks"
	}
	return "(SELECT * FROM tracks WHERE " + c + ")"
}

func AlbumsFrom(ctx context.Context) string {
	c := trackCond(ctx, "st.")
	if c == "" {
		return "albums"
	}
	return "(SELECT * FROM albums WHERE id IN (SELECT st.album_id FROM tracks st WHERE st.missing = 0 AND " + c + "))"
}

// Tests visibility artist by artist, which suits lookups by id; lists use artistsCounted with ArtistQuery.where.
func ArtistsFrom(ctx context.Context) string {
	if _, restricted := LibraryScope(ctx); !restricted {
		return "artists"
	}
	return "(SELECT ar.* FROM " + artistsCounted(ctx) + " ar WHERE " + artistHasTrack(ctx, false, "", "") + ")"
}

// Also returns artists ctx cannot read: a query over it must restrict them itself (ArtistQuery.where).
// The CROSS JOINs keep SQLite walking the artist's own links.
func artistsCounted(ctx context.Context) string {
	c := trackSetCond(ctx, "st.")
	if c == "" {
		return "artists"
	}
	return `(SELECT a.id, a.name, a.sort_name, a.index_key,
			(SELECT COUNT(DISTINCT st.album_id) FROM track_artists sa CROSS JOIN tracks st ON st.id = sa.track_id
				WHERE sa.artist_id = a.id AND sa.role = 'album_artist' AND st.missing = 0 AND ` + c + `) AS album_count,
			(SELECT COUNT(DISTINCT st.id) FROM track_artists sa CROSS JOIN tracks st ON st.id = sa.track_id
				WHERE sa.artist_id = a.id AND st.missing = 0 AND ` + c + `) AS song_count,
			a.mbz_artist_id, a.image_path, a.search_text, a.search_readings, a.created_at, a.updated_at
		FROM artists a)`
}

func libraryVisible(ctx context.Context, col string) string {
	if c := libraryCond(ctx, col); c != "" {
		return "(" + c + ")"
	}
	return "1"
}

func trackVisible(ctx context.Context, prefix string) string {
	if c := trackCond(ctx, prefix); c != "" {
		return "(" + c + ")"
	}
	return "1"
}
