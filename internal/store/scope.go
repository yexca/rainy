package store

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"rainy/internal/model"
)

// Library scope (docs/architecture/contract.md §5.4): a request context may carry the
// libraries and folders its user is allowed to read. Library reads made with such a
// context only see tracks of those libraries and of those folders (and every folder below
// them), and the albums, artists, genres and playlist entries derived from them; everything
// else behaves as if it did not exist (ErrNotFound, left out of lists, counts computed from
// the visible tracks). A library is visible when any of its tracks may be. A context
// without a scope reads every library: administrators, managers, the scanner and
// background jobs. Writes that index files (scanner, manage) never consult the scope.

type libraryScopeKey struct{}

type libraryScope struct {
	libraries []int64               // whole libraries, sorted and distinct
	folders   []model.LibraryFolder // folders of other libraries
}

// WithLibraryScope returns a context whose library reads only see the given whole
// libraries and folders (none: no library at all). Folders must be valid
// (model.CleanFolderPath); invalid ones are ignored.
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

// LibraryScope returns the libraries ctx may read at least in part (sorted) and true, or
// nil and false when it may read every library.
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

// CanReadLibrary reports whether ctx may read at least part of the library id.
func CanReadLibrary(ctx context.Context, id int64) bool {
	ids, restricted := LibraryScope(ctx)
	return !restricted || slices.Contains(ids, id)
}

// CanReadPath reports whether ctx may read a library-relative path (file or directory,
// forward-slash separated, e.g. "Artist/Album/cover.jpg") inside libraryID.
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

// inList returns "col IN (1, 2)", or "0" for no id. The ids are integers, so they are
// inlined and the condition adds no bind parameters.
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

// sqlString quotes s as an SQLite string literal. Folder paths are inlined (like library
// ids) so that the scope conditions add no bind parameters.
func sqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// libraryCond returns the condition on a libraries id column for a scoped context ("0"
// when no library is readable) and "" otherwise.
func libraryCond(ctx context.Context, col string) string {
	ids, restricted := LibraryScope(ctx)
	if !restricted {
		return ""
	}
	return inList(col, ids)
}

// folderListThreshold is the per-library folder count above which folder conditions use
// json_each instead of per-folder OR branches. Small grants keep direct (library_id, dir)
// index OR-seeks; large grants avoid exploding SQLite's parser and OR query planner.
const folderListThreshold = 16

// trackCond returns the condition on the tracks columns <prefix>library_id and <prefix>dir
// for a scoped context ("0" when nothing is readable) and "" otherwise. Folders match as
// folderTerm describes.
func trackCond(ctx context.Context, prefix string) string {
	sc, restricted := ctx.Value(libraryScopeKey{}).(libraryScope)
	if !restricted {
		return ""
	}
	return scopeCond(prefix, sc.libraries, sc.folders)
}

// folderTerm returns the condition that the tracks columns <prefix>library_id and
// <prefix>dir lie in the folder path of library id: its own dir and every dir below it.
// The range test (dir >= 'a/' AND dir < 'a0', '0' following '/') keeps the
// (library_id, dir) index usable and does not match siblings such as "a b" or "ab".
func folderTerm(prefix string, id int64, path string) string {
	lib, dir := prefix+"library_id", prefix+"dir"
	return "(" + lib + " = " + strconv.FormatInt(id, 10) + " AND (" + dir + " = " + sqlString(path) +
		" OR (" + dir + " >= " + sqlString(path+"/") + " AND " + dir + " < " + sqlString(path+"0") + ")))"
}

// folderSetTerm matches any of paths (all in library id) via json_each so large folder
// lists stay a single flat expression for SQLite to parse and plan.
func folderSetTerm(prefix string, id int64, paths []string) string {
	raw, err := json.Marshal(paths)
	if err != nil {
		// []string marshalling cannot fail; fall back to OR terms if it ever did.
		terms := make([]string, len(paths))
		for i, p := range paths {
			terms[i] = folderTerm(prefix, id, p)
		}
		return orTree(terms)
	}
	lib, dir := prefix+"library_id", prefix+"dir"
	return "(" + lib + " = " + strconv.FormatInt(id, 10) +
		" AND EXISTS (SELECT 1 FROM json_each(" + sqlString(string(raw)) + ") _f" +
		" WHERE " + dir + " = _f.value OR (" + dir + " >= _f.value || '/' AND " + dir + " < _f.value || '0')))"
}

// scopeCond joins whole-library and per-folder conditions for <prefix>library_id and
// <prefix>dir ("0" for none). Folders of libraries already granted in full are omitted.
func scopeCond(prefix string, libraries []int64, folders []model.LibraryFolder) string {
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
			parts = append(parts, folderSetTerm(prefix, lid, ps))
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

// programsCond returns the condition that the tracks columns <prefix>library_id and
// <prefix>dir lie in one of p's libraries or folders ("0" for none); folders of those
// libraries add nothing and are left out.
func programsCond(prefix string, p Programs) string {
	folders := make([]model.LibraryFolder, len(p.Folders))
	for i, f := range p.Folders {
		folders[i] = model.LibraryFolder{LibraryID: f.LibraryID, Path: f.Path}
	}
	return scopeCond(prefix, p.Libraries, folders)
}

// orTree joins non-empty parts with OR, nesting the halves so the expression is only
// about log2(len(parts)) levels deep.
func orTree(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	mid := len(parts) / 2
	return "(" + orTree(parts[:mid]) + " OR " + orTree(parts[mid:]) + ")"
}

// andLibrary returns " AND " + libraryCond, or "" for an unscoped context.
func andLibrary(ctx context.Context, col string) string {
	if c := libraryCond(ctx, col); c != "" {
		return " AND " + c
	}
	return ""
}

// andTrack returns " AND " + trackCond, or "" for an unscoped context.
func andTrack(ctx context.Context, prefix string) string {
	if c := trackCond(ctx, prefix); c != "" {
		return " AND " + c
	}
	return ""
}

// TracksFrom returns the tracks table as seen by ctx, to be used as "FROM <expr> t": the
// plain table, or a sub-select of the readable tracks.
func TracksFrom(ctx context.Context) string {
	c := trackCond(ctx, "")
	if c == "" {
		return "tracks"
	}
	return "(SELECT * FROM tracks WHERE " + c + ")"
}

// AlbumsFrom returns the albums table as seen by ctx: albums with at least one readable
// live track. Their stored aggregates (song count, duration) cover every track of the album.
func AlbumsFrom(ctx context.Context) string {
	c := trackCond(ctx, "st.")
	if c == "" {
		return "albums"
	}
	return "(SELECT * FROM albums WHERE id IN (SELECT st.album_id FROM tracks st WHERE st.missing = 0 AND " + c + "))"
}

// ArtistsFrom returns the artists table as seen by ctx: artists with a readable live track,
// with album_count and song_count computed from the readable present tracks (the same
// definitions RefreshArtists stores).
func ArtistsFrom(ctx context.Context) string {
	c := trackCond(ctx, "st.")
	if c == "" {
		return "artists"
	}
	return `(SELECT a.id, a.name, a.sort_name, a.index_key,
			(SELECT COUNT(DISTINCT st.album_id) FROM track_artists sa JOIN tracks st ON st.id = sa.track_id
				WHERE sa.artist_id = a.id AND sa.role = 'album_artist' AND st.missing = 0 AND ` + c + `) AS album_count,
			(SELECT COUNT(DISTINCT st.id) FROM track_artists sa JOIN tracks st ON st.id = sa.track_id
				WHERE sa.artist_id = a.id AND st.missing = 0 AND ` + c + `) AS song_count,
			a.mbz_artist_id, a.image_path, a.search_text, a.created_at, a.updated_at
		FROM artists a
		WHERE a.id IN (SELECT sa.artist_id FROM track_artists sa JOIN tracks st ON st.id = sa.track_id WHERE st.missing = 0 AND ` + c + `))`
}

// libraryVisible returns a condition that holds for rows of libraries ctx reads at least in
// part ("1" for an unscoped context); col is a libraries id column.
func libraryVisible(ctx context.Context, col string) string {
	if c := libraryCond(ctx, col); c != "" {
		return "(" + c + ")"
	}
	return "1"
}

// trackVisible returns a condition that holds for readable rows of the tracks columns
// <prefix>library_id and <prefix>dir ("1" for an unscoped context).
func trackVisible(ctx context.Context, prefix string) string {
	if c := trackCond(ctx, prefix); c != "" {
		return "(" + c + ")"
	}
	return "1"
}
