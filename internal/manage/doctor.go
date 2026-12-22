package manage

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

// Issue types of the library doctor.
const (
	IssueMissingTags  = "missing_tags"
	IssueNoCover      = "no_cover"
	IssueDuplicates   = "duplicates"
	IssueAlbumDupes   = "album_duplicates"
	IssueMissingFiles = "missing_files"
	IssueEncoding     = "encoding"
)

// IssueTypes lists every issue type (summary order).
var IssueTypes = []string{IssueMissingTags, IssueNoCover, IssueDuplicates, IssueAlbumDupes, IssueMissingFiles, IssueEncoding}

// What the tracks of an album_duplicates issue share (Issue.Shared).
const (
	SharedTitle  = "title"
	SharedNumber = "number"
	SharedEither = "either"
)

// Issue is one finding of the library doctor. Message says it in English; Fields, Encoding and
// Shared carry the same facts as codes, for clients that word it in the user's language.
type Issue struct {
	Key     string        `json:"key"`
	Type    string        `json:"type"`
	Message string        `json:"message"`
	Tracks  []model.Track `json:"tracks"`
	Album   *model.Album  `json:"album,omitempty"`
	// Fields lists the tag keys concerned: the missing ones (missing_tags) or the garbled ones
	// (encoding).
	Fields []string `json:"fields,omitempty"`
	// Encoding is the character set garbled tags were written in (encoding).
	Encoding string `json:"encoding,omitempty"`
	// Shared says what the tracks have in common (album_duplicates).
	Shared string `json:"shared,omitempty"`
	// HasUserData marks a missing file whose track someone starred, rated, played, bookmarked or
	// put in a playlist (store.TracksWithUserData); it never says who.
	HasUserData bool `json:"hasUserData,omitempty"`
}

// EncodingFix is the mojibake repair proposed for one track.
type EncodingFix struct {
	TrackID  string            `json:"trackId"`
	Path     string            `json:"path"`
	Encoding string            `json:"encoding"`
	Changes  map[string]Change `json:"changes"`
}

// EncodingResult is the response of POST /api/manage/encoding.
type EncodingResult struct {
	Items  []EncodingFix `json:"items"`
	Result *BatchResult  `json:"result,omitempty"`
}

const (
	unknownAlbum  = "[Unknown Album]"
	unknownArtist = "[Unknown Artist]"
	// duplicateTolerance is the maximum duration difference (seconds) of duplicates.
	duplicateTolerance = 2.0
)

// missingTagsWhere selects tracks with fallback values or no track number.
const missingTagsWhere = `missing = 0 AND (album = '` + unknownAlbum + `' OR artist = '` + unknownArtist + `'
	OR track_number = 0 OR title = substr(filename, 1, length(filename) - length(suffix) - 1))`

// noCoverWhere selects albums with no folder image, embedded picture or disc art.
const noCoverWhere = `cover_path = '' AND cover_track_id = '' AND id NOT IN (SELECT album_id FROM album_discs)`

// missingFilesWhere selects missing tracks that are not in the trash and not kept by a removed
// library (those wait for their files or a purge of the library).
const missingFilesWhere = `missing = 1 AND id NOT IN (SELECT track_id FROM trash WHERE track_id != '')
	AND library_id NOT IN (SELECT id FROM libraries WHERE removed_at != 0)`

// Issues returns a page of the issues of one type found by the last check in ctx's library
// scope (none before the first check). The issues on the page are checked again first;
// those fixed since leave the report.
func (s *Service) Issues(ctx context.Context, userID, typ string, offset, limit int) ([]Issue, int, error) {
	if !slices.Contains(IssueTypes, typ) {
		return nil, 0, fmt.Errorf("%w: unknown issue type %q (%s)", store.ErrInvalid, typ, strings.Join(IssueTypes, ", "))
	}
	rep := s.report(ctx)
	if rep == nil {
		return []Issue{}, 0, nil
	}
	switch typ {
	case IssueMissingTags:
		return s.trackIssues(ctx, userID, typ, missingTagsWhere, rep, &rep.missingTags, offset, limit, func(is *Issue, t *model.Track) {
			is.Fields = missingTags(t)
			is.Message = missingTagsMessage(is.Fields)
		})
	case IssueMissingFiles:
		return s.missingFileIssues(ctx, userID, rep, offset, limit)
	case IssueNoCover:
		return s.noCoverIssues(ctx, userID, rep, offset, limit)
	case IssueDuplicates:
		return s.duplicateIssues(ctx, userID, rep, offset, limit)
	case IssueAlbumDupes:
		return s.albumDuplicateIssues(ctx, userID, rep, offset, limit)
	default: // IssueEncoding
		return s.encodingIssuePage(ctx, userID, rep, offset, limit)
	}
}

// trackIssues pages a list of track ids that matched where, keeping those that still do;
// describe fills in what each issue says about its track.
func (s *Service) trackIssues(ctx context.Context, userID, typ, where string, rep *doctorReport, list *[]string, offset, limit int, describe func(*Issue, *model.Track)) ([]Issue, int, error) {
	from := store.TracksFrom(ctx) + " tracks"
	ids, total, err := prunePage(rep, list, offset, limit, func(batch []string) ([][]string, error) {
		still, err := s.selectIDs(ctx, from, where, "", batch)
		return keepIDs(batch, still), err
	})
	if err != nil {
		return nil, 0, err
	}
	tracks, err := s.st.GetTracks(ctx, ids, userID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Issue, 0, len(tracks))
	for i := range tracks {
		t := &tracks[i]
		is := Issue{Key: typ + ":" + t.ID, Type: typ, Tracks: []model.Track{*t}}
		describe(&is, t)
		out = append(out, is)
	}
	return out, total, nil
}

// missingTags lists the tag keys t has no value of its own for.
func missingTags(t *model.Track) []string {
	var miss []string
	if t.Title == stem(t.Filename) {
		miss = append(miss, "TITLE")
	}
	if t.Artist == unknownArtist {
		miss = append(miss, "ARTIST")
	}
	if t.Album == unknownAlbum {
		miss = append(miss, "ALBUM")
	}
	if t.TrackNumber == 0 {
		miss = append(miss, "TRACKNUMBER")
	}
	return miss
}

func missingTagsMessage(keys []string) string {
	if len(keys) == 0 {
		return "Incomplete tags"
	}
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = strings.ToLower(k)
		if k == "TRACKNUMBER" {
			names[i] = "track number"
		}
	}
	return "Missing " + strings.Join(names, ", ")
}

func (s *Service) noCoverIssues(ctx context.Context, userID string, rep *doctorReport, offset, limit int) ([]Issue, int, error) {
	from := store.AlbumsFrom(ctx) + " albums"
	ids, total, err := prunePage(rep, &rep.noCover, offset, limit, func(batch []string) ([][]string, error) {
		still, err := s.selectIDs(ctx, from, noCoverWhere, "", batch)
		return keepIDs(batch, still), err
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Issue, 0, len(ids))
	for _, id := range ids {
		al, err := s.st.GetAlbum(ctx, id, userID)
		if err != nil {
			continue
		}
		tracks, _, err := s.st.ListTracks(ctx, store.TrackQuery{UserID: userID, AlbumID: id, Sort: "track"})
		if err != nil {
			return nil, 0, err
		}
		out = append(out, Issue{Key: IssueNoCover + ":" + id, Type: IssueNoCover,
			Message: "No cover art for " + al.Name, Tracks: tracks, Album: al})
	}
	return out, total, nil
}

// ---- duplicates

// dupRow is a live track as the duplicate checks see it.
type dupRow struct {
	ID       string  `db:"id"`
	AlbumID  string  `db:"album_id"`
	Path     string  `db:"path"`
	Artist   string  `db:"artist"`
	Title    string  `db:"title"`
	Duration float64 `db:"duration"`
	Disc     int     `db:"disc_number"`
	Track    int     `db:"track_number"`

	title, artist string // normalized (util.NormalizeSearch)
}

// dupRows loads the live tracks (every one, or with ids != nil those of ids) for the
// duplicate checks, normalized, in album sort-name, album, disc, track and path order.
func (s *Service) dupRows(ctx context.Context, ids []string) ([]dupRow, error) {
	q := `SELECT t.id, t.album_id, t.path, t.artist, t.title, t.duration, t.disc_number, t.track_number
		FROM ` + store.TracksFrom(ctx) + ` t LEFT JOIN albums a ON a.id = t.album_id WHERE t.missing = 0`
	const order = ` ORDER BY COALESCE(a.sort_name, ''), t.album_id, t.disc_number, t.track_number, t.path, t.id`
	r := s.st.DB().R
	var rows []dupRow
	if ids == nil {
		if err := r.SelectContext(ctx, &rows, q+order); err != nil {
			return nil, err
		}
	}
	for chunk := range slices.Chunk(ids, idChunk) {
		var part []dupRow
		if err := r.SelectContext(ctx, &part, q+` AND t.id IN (`+marks(len(chunk))+`)`+order, anyOf(chunk)...); err != nil {
			return nil, err
		}
		rows = append(rows, part...)
	}
	normalizeDupRows(rows)
	return rows, nil
}

// normalizeDupRows fills the normalized titles and artists, on several cores for large
// libraries (NormalizeSearch is the costly part of the duplicate checks).
func normalizeDupRows(rows []dupRow) {
	workers := 1
	if len(rows) >= 4096 {
		workers = min(runtime.NumCPU(), 8)
	}
	size := (len(rows) + workers - 1) / max(workers, 1)
	var wg sync.WaitGroup
	for part := range slices.Chunk(rows, max(size, 1)) {
		wg.Go(func() {
			for i := range part {
				part[i].title = util.NormalizeSearch(part[i].Title)
				part[i].artist = util.NormalizeSearch(part[i].Artist)
			}
		})
	}
	wg.Wait()
}

// duplicateClusters returns groups of ≥ 2 rows with the same normalized artist + title
// whose durations are within duplicateTolerance of each other, ordered by artist/title.
func duplicateClusters(rows []dupRow) [][]string {
	byKey := map[string][]dupRow{}
	for _, r := range rows {
		if r.title == "" {
			continue
		}
		k := r.artist + "\x00" + r.title
		byKey[k] = append(byKey[k], r)
	}
	keys := make([]string, 0, len(byKey))
	for k, g := range byKey {
		if len(g) > 1 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var groups [][]string
	for _, k := range keys {
		g := byKey[k]
		sort.Slice(g, func(i, j int) bool {
			if g[i].Duration != g[j].Duration {
				return g[i].Duration < g[j].Duration
			}
			return g[i].ID < g[j].ID
		})
		cluster := []string{g[0].ID}
		for i := 1; i <= len(g); i++ {
			if i < len(g) && g[i].Duration-g[i-1].Duration <= duplicateTolerance {
				cluster = append(cluster, g[i].ID)
				continue
			}
			if len(cluster) > 1 {
				groups = append(groups, cluster)
			}
			if i < len(g) {
				cluster = []string{g[i].ID}
			}
		}
	}
	return groups
}

// byID indexes rows by track id.
func byID(rows []dupRow) map[string]dupRow {
	m := make(map[string]dupRow, len(rows))
	for _, r := range rows {
		m[r.ID] = r
	}
	return m
}

func (s *Service) duplicateIssues(ctx context.Context, userID string, rep *doctorReport, offset, limit int) ([]Issue, int, error) {
	groups, total, err := prunePage(rep, &rep.dups, offset, limit, func(batch [][]string) ([][][]string, error) {
		rows, err := s.dupRows(ctx, slices.Concat(batch...))
		if err != nil {
			return nil, err
		}
		live := byID(rows)
		out := make([][][]string, len(batch))
		for i, g := range batch {
			var rs []dupRow
			for _, id := range g {
				if r, ok := live[id]; ok {
					rs = append(rs, r)
				}
			}
			out[i] = duplicateClusters(rs)
		}
		return out, nil
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Issue, 0, len(groups))
	for _, g := range groups {
		tracks, err := s.st.GetTracks(ctx, g, userID)
		if err != nil {
			return nil, 0, err
		}
		if len(tracks) < 2 {
			continue
		}
		msg := fmt.Sprintf("%d copies of \"%s\" by %s", len(tracks), tracks[0].Title, tracks[0].Artist)
		out = append(out, Issue{Key: IssueDuplicates + ":" + g[0], Type: IssueDuplicates, Message: msg, Tracks: tracks})
	}
	return out, total, nil
}

// ---- duplicates inside one album

// albumDupGroup is a set of ≥ 2 tracks of one album that look like the same song.
type albumDupGroup struct {
	albumID string
	ids     []string // in disc, track, path order
}

// dupIndex maps the tracks of duplicate groups to their group.
func dupIndex(dups [][]string) map[string]int {
	dupOf := map[string]int{}
	for i, g := range dups {
		for _, id := range g {
			dupOf[id] = i
		}
	}
	return dupOf
}

// albumDuplicates returns, per album, the tracks that share a normalized title with a
// duration within duplicateTolerance, or share a disc and track number (track number > 0),
// whatever their artists. Overlapping matches form one group. A group whose tracks all
// belong to one duplicate group (dupOf, see dupIndex) is left out: that check reports it
// already. rows are in dupRows order, so groups come by album sort name, then by their
// first track.
func albumDuplicates(rows []dupRow, dupOf map[string]int) []albumDupGroup {
	var out []albumDupGroup
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].AlbumID == rows[start].AlbumID {
			end++
		}
		if rows[start].AlbumID != "" {
			for _, ids := range albumGroups(rows[start:end]) {
				if !coveredByOne(ids, dupOf) {
					out = append(out, albumDupGroup{albumID: rows[start].AlbumID, ids: ids})
				}
			}
		}
		start = end
	}
	return out
}

// albumGroups clusters the rows of one album (in track order) and returns the clusters of
// ≥ 2 rows, ordered by their first row.
func albumGroups(rows []dupRow) [][]string {
	if len(rows) < 2 {
		return nil
	}
	parent := make([]int, len(rows))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	union := func(a, b int) {
		if ra, rb := find(a), find(b); ra != rb {
			parent[max(ra, rb)] = min(ra, rb)
		}
	}
	byTitle := map[string][]int{}
	byNumber := map[[2]int]int{}
	for i, r := range rows {
		if r.title != "" {
			byTitle[r.title] = append(byTitle[r.title], i)
		}
		if r.Track > 0 {
			k := [2]int{r.Disc, r.Track}
			if j, ok := byNumber[k]; ok {
				union(j, i)
			} else {
				byNumber[k] = i
			}
		}
	}
	for _, idx := range byTitle {
		if len(idx) < 2 {
			continue
		}
		sort.SliceStable(idx, func(a, b int) bool { return rows[idx[a]].Duration < rows[idx[b]].Duration })
		for k := 1; k < len(idx); k++ {
			if rows[idx[k]].Duration-rows[idx[k-1]].Duration <= duplicateTolerance {
				union(idx[k-1], idx[k])
			}
		}
	}
	members := map[int][]string{}
	var roots []int
	for i, r := range rows {
		root := find(i)
		if _, ok := members[root]; !ok {
			roots = append(roots, root)
		}
		members[root] = append(members[root], r.ID)
	}
	var out [][]string
	for _, root := range roots {
		if len(members[root]) > 1 {
			out = append(out, members[root])
		}
	}
	return out
}

// coveredByOne reports whether every id belongs to the same duplicate group.
func coveredByOne(ids []string, dupOf map[string]int) bool {
	first, ok := dupOf[ids[0]]
	if !ok {
		return false
	}
	for _, id := range ids[1:] {
		if g, ok := dupOf[id]; !ok || g != first {
			return false
		}
	}
	return true
}

func (s *Service) albumDuplicateIssues(ctx context.Context, userID string, rep *doctorReport, offset, limit int) ([]Issue, int, error) {
	rep.mu.Lock()
	dupOf := dupIndex(rep.dups)
	rep.mu.Unlock()
	groups, total, err := prunePage(rep, &rep.albumDups, offset, limit, func(batch []albumDupGroup) ([][]albumDupGroup, error) {
		var ids []string
		for _, g := range batch {
			ids = append(ids, g.ids...)
		}
		rows, err := s.dupRows(ctx, ids)
		if err != nil {
			return nil, err
		}
		live := byID(rows)
		out := make([][]albumDupGroup, len(batch))
		for i, g := range batch {
			var rs []dupRow
			for _, id := range g.ids {
				if r, ok := live[id]; ok && r.AlbumID == g.albumID {
					rs = append(rs, r)
				}
			}
			sort.Slice(rs, func(a, b int) bool { return trackOrder(rs[a], rs[b]) })
			for _, now := range albumGroups(rs) {
				if !coveredByOne(now, dupOf) {
					out[i] = append(out[i], albumDupGroup{albumID: g.albumID, ids: now})
				}
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Issue, 0, len(groups))
	for _, g := range groups {
		tracks, err := s.st.GetTracks(ctx, g.ids, userID)
		if err != nil {
			return nil, 0, err
		}
		if len(tracks) < 2 {
			continue
		}
		al, err := s.st.GetAlbum(ctx, g.albumID, userID)
		if err != nil {
			al = nil // the card falls back to the message
		}
		shared := sharedByAlbumDuplicates(tracks)
		out = append(out, Issue{Key: IssueAlbumDupes + ":" + g.ids[0], Type: IssueAlbumDupes,
			Message: albumDuplicateMessage(shared, tracks), Shared: shared, Tracks: tracks, Album: al})
	}
	return out, total, nil
}

// trackOrder orders the tracks of one album by disc, track number, path and id.
func trackOrder(a, b dupRow) bool {
	if a.Disc != b.Disc {
		return a.Disc < b.Disc
	}
	if a.Track != b.Track {
		return a.Track < b.Track
	}
	if a.Path != b.Path {
		return a.Path < b.Path
	}
	return a.ID < b.ID
}

// sharedByAlbumDuplicates tells what every track of an album group shares.
func sharedByAlbumDuplicates(tracks []model.Track) string {
	sameTitle, sameNumber := true, true
	title := util.NormalizeSearch(tracks[0].Title)
	for _, t := range tracks[1:] {
		sameTitle = sameTitle && util.NormalizeSearch(t.Title) == title
		sameNumber = sameNumber && t.DiscNumber == tracks[0].DiscNumber && t.TrackNumber == tracks[0].TrackNumber
	}
	switch {
	case sameTitle:
		return SharedTitle
	case sameNumber:
		return SharedNumber
	}
	return SharedEither
}

func albumDuplicateMessage(shared string, tracks []model.Track) string {
	n := len(tracks)
	switch {
	case shared == SharedTitle:
		return fmt.Sprintf("%d copies of \"%s\" on this album", n, tracks[0].Title)
	case shared == SharedNumber && tracks[0].DiscNumber > 0:
		return fmt.Sprintf("%d tracks numbered disc %d, track %d", n, tracks[0].DiscNumber, tracks[0].TrackNumber)
	case shared == SharedNumber:
		return fmt.Sprintf("%d tracks numbered track %d", n, tracks[0].TrackNumber)
	}
	return fmt.Sprintf("%d tracks share a title or a track number", n)
}

// ---- encoding (mojibake)

// encCacheEntry caches the raw-tag analysis of a file (keyed by path; valid while size
// and mtime are unchanged).
type encCacheEntry struct {
	size, mtime int64
	fix         *EncodingFix // nil = nothing to fix
}

// id3Suffixes are formats whose tags may carry legacy (non-UTF-8) text, i.e. ID3 / ID3v1
// capable containers. Other formats store UTF-8 by specification.
var id3Suffixes = map[string]bool{"mp3": true, "mp2": true, "aif": true, "aiff": true, "wav": true,
	"ape": true, "wv": true, "mpc": true, "tta": true}

// encRow holds the stored text fields of a track checked for mojibake.
type encRow struct {
	ID          string `db:"id"`
	LibraryID   int64  `db:"library_id"`
	Path        string `db:"path"`
	Suffix      string `db:"suffix"`
	Title       string `db:"title"`
	Artist      string `db:"artist"`
	Album       string `db:"album"`
	AlbumArtist string `db:"album_artist"`
	Composer    string `db:"composer"`
	Genre       string `db:"genre"`
}

func (r *encRow) fields() map[string]string {
	return map[string]string{"TITLE": r.Title, "ARTIST": r.Artist, "ALBUM": r.Album,
		"ALBUMARTIST": r.AlbumArtist, "COMPOSER": r.Composer, "GENRE": r.Genre}
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return true
		}
	}
	return false
}

// dbFix checks the stored text fields (these reflect raw tags when FixEncodingOnScan is
// off).
func (r *encRow) dbFix() *EncodingFix {
	fix := &EncodingFix{TrackID: r.ID, Path: r.Path, Changes: map[string]Change{}}
	for key, v := range r.fields() {
		if fixed, enc, changed := tags.FixMojibake(v); changed {
			fix.Changes[key] = Change{Old: []string{v}, New: []string{fixed}}
			if fix.Encoding == "" {
				fix.Encoding = enc
			}
		}
	}
	if len(fix.Changes) == 0 {
		return nil
	}
	return fix
}

// rawFix analyses the raw tags of a file (every value of every key).
func rawFix(raw map[string][]string) (map[string]Change, string) {
	changes := map[string]Change{}
	encoding := ""
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		vals := raw[k]
		nv := make([]string, len(vals))
		changedAny := false
		for i, v := range vals {
			fixed, enc, changed := tags.FixMojibake(v)
			nv[i] = fixed
			if changed {
				changedAny = true
				if encoding == "" {
					encoding = enc
				}
			}
		}
		if changedAny {
			changes[k] = Change{Old: append([]string{}, vals...), New: nv}
		}
	}
	return changes, encoding
}

// fileFix analyses the raw tags of the file of r in the library at root, using the cache.
// A file whose size and modification time match its cache entry is not read again; only a
// file that is read is first checked to resolve inside the library (util.EnsureWithinRoot,
// whose symlink resolution is the costly part of a check where most files are unchanged).
func (s *Service) fileFix(root string, r *encRow) (*EncodingFix, string, error) {
	abs, err := util.SafeJoin(root, r.Path)
	if err != nil {
		return nil, "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, abs, err
	}
	s.encMu.Lock()
	e, ok := s.encCache[abs]
	s.encMu.Unlock()
	if ok && e.size == fi.Size() && e.mtime == fi.ModTime().UnixNano() {
		return withTrack(e.fix, r), abs, nil
	}
	if err := util.EnsureWithinRoot(root, abs); err != nil {
		return nil, abs, err
	}
	raw, err := tags.ReadRaw(abs)
	if err != nil {
		return nil, abs, err
	}
	var fix *EncodingFix
	if changes, enc := rawFix(raw); len(changes) > 0 {
		fix = &EncodingFix{Encoding: enc, Changes: changes}
	}
	s.encMu.Lock()
	s.encCache[abs] = encCacheEntry{size: fi.Size(), mtime: fi.ModTime().UnixNano(), fix: fix}
	s.encMu.Unlock()
	return withTrack(fix, r), abs, nil
}

// withTrack returns a copy of a cached fix for the track of r (nil stays nil): the cache is
// keyed by file, and another track may have taken the file over since.
func withTrack(fix *EncodingFix, r *encRow) *EncodingFix {
	if fix == nil {
		return nil
	}
	out := *fix
	out.TrackID, out.Path = r.ID, r.Path
	return &out
}

// forgetEncoding drops the cached analysis of a file (after writing its tags).
func (s *Service) forgetEncoding(abs string) {
	s.encMu.Lock()
	delete(s.encCache, abs)
	s.encMu.Unlock()
}

// encRows loads the live tracks checked for mojibake: every one in path order, or with
// ids != nil those of ids.
func (s *Service) encRows(ctx context.Context, ids []string) ([]encRow, error) {
	q := `SELECT id, library_id, path, suffix, title, artist, album, album_artist, composer, genre
		FROM ` + store.TracksFrom(ctx) + ` tracks WHERE missing = 0`
	r := s.st.DB().R
	var rows []encRow
	if ids == nil {
		err := r.SelectContext(ctx, &rows, q+` ORDER BY path, id`)
		return rows, err
	}
	for chunk := range slices.Chunk(ids, idChunk) {
		var part []encRow
		if err := r.SelectContext(ctx, &part, q+` AND id IN (`+marks(len(chunk))+`)`, anyOf(chunk)...); err != nil {
			return nil, err
		}
		rows = append(rows, part...)
	}
	return rows, nil
}

// encodingFixes returns the mojibake repair of every row (nil: nothing to fix) and the files
// whose raw tags were analysed. Stored fields are checked directly; with FixEncodingOnScan
// on (stored fields already repaired) the raw tags of ID3-capable files with non-ASCII text
// are analysed, cached by path, size and mtime. Rows are checked on several cores.
func (s *Service) encodingFixes(ctx context.Context, rows []encRow) ([]*EncodingFix, map[string]bool, error) {
	checkRaw := s.settings(ctx).FixEncodingOnScan
	roots := map[int64]string{}
	if checkRaw {
		libs := s.libs()
		for i := range rows {
			id := rows[i].LibraryID
			if _, ok := roots[id]; ok {
				continue
			}
			roots[id] = ""
			if lib, err := libs.get(ctx, id); err == nil {
				roots[id] = lib.Path
			}
		}
	}
	results := make([]*EncodingFix, len(rows))
	files := make([]string, len(rows))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.NumCPU(), 8, max(len(rows)/256, 1)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= len(rows) || ctx.Err() != nil {
					return
				}
				r := &rows[i]
				if fix := r.dbFix(); fix != nil {
					results[i] = fix
					continue
				}
				if !checkRaw || !id3Suffixes[r.Suffix] || !r.nonASCII() || roots[r.LibraryID] == "" {
					continue
				}
				fix, abs, err := s.fileFix(roots[r.LibraryID], r)
				files[i] = abs
				if err != nil {
					slog.Debug("manage: reading raw tags for encoding check", "path", r.Path, "err", err)
					continue
				}
				results[i] = fix
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, f := range files {
		if f != "" {
			seen[f] = true
		}
	}
	return results, seen, nil
}

func (r *encRow) nonASCII() bool {
	for _, v := range r.fields() {
		if hasNonASCII(v) {
			return true
		}
	}
	return false
}

// encodingIssues finds every live track whose tags look like mojibake (see encodingFixes).
// Run over every library, it also drops the cache entries of files no track uses any more.
func (s *Service) encodingIssues(ctx context.Context) ([]EncodingFix, error) {
	rows, err := s.encRows(ctx, nil)
	if err != nil {
		return nil, err
	}
	fixes, seen, err := s.encodingFixes(ctx, rows)
	if err != nil {
		return nil, err
	}
	if _, scoped := store.LibraryScope(ctx); !scoped && s.settings(ctx).FixEncodingOnScan {
		s.encMu.Lock()
		for abs := range s.encCache {
			if !seen[abs] {
				delete(s.encCache, abs)
			}
		}
		s.encMu.Unlock()
	}
	out := []EncodingFix{}
	for _, f := range fixes {
		if f != nil {
			out = append(out, *f)
		}
	}
	return out, nil
}

func (s *Service) encodingIssuePage(ctx context.Context, userID string, rep *doctorReport, offset, limit int) ([]Issue, int, error) {
	fixes, total, err := prunePage(rep, &rep.encoding, offset, limit, func(batch []EncodingFix) ([][]EncodingFix, error) {
		ids := make([]string, len(batch))
		for i, f := range batch {
			ids[i] = f.TrackID
		}
		rows, err := s.encRows(ctx, ids)
		if err != nil {
			return nil, err
		}
		now, _, err := s.encodingFixes(ctx, rows)
		if err != nil {
			return nil, err
		}
		found := map[string]*EncodingFix{}
		for i, f := range now {
			if f != nil {
				found[rows[i].ID] = f
			}
		}
		out := make([][]EncodingFix, len(batch))
		for i, f := range batch {
			if nf := found[f.TrackID]; nf != nil {
				out[i] = []EncodingFix{*nf}
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, len(fixes))
	for i, f := range fixes {
		ids[i] = f.TrackID
	}
	tracks, err := s.st.GetTracks(ctx, ids, userID)
	if err != nil {
		return nil, 0, err
	}
	byID := map[string]model.Track{}
	for _, t := range tracks {
		byID[t.ID] = t
	}
	out := make([]Issue, 0, len(fixes))
	for _, f := range fixes {
		t, ok := byID[f.TrackID]
		if !ok {
			continue
		}
		keys := make([]string, 0, len(f.Changes))
		for k := range f.Changes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		encoding := strings.ToUpper(f.Encoding)
		msg := fmt.Sprintf("%s text shown as mojibake in %s", encoding, strings.Join(keys, ", "))
		out = append(out, Issue{Key: IssueEncoding + ":" + t.ID, Type: IssueEncoding, Message: msg,
			Fields: keys, Encoding: encoding, Tracks: []model.Track{t}})
	}
	return out, total, nil
}

// Encoding previews (apply=false) or applies mojibake repairs to the raw tags of tracks
// (written back as UTF-8). trackIDs == nil (omitted in the request) uses every encoding
// issue of the last doctor check, or of a fresh scan before the first; an empty non-nil
// list does nothing.
func (s *Service) Encoding(ctx context.Context, u *model.User, trackIDs []string, apply bool) (*EncodingResult, error) {
	all := trackIDs == nil
	trackIDs = dedupe(trackIDs)
	if len(trackIDs) == 0 && !all {
		out := &EncodingResult{Items: []EncodingFix{}}
		if apply {
			out.Result = newBatch()
		}
		return out, nil
	}
	if all {
		var fixes []EncodingFix
		if rep := s.report(ctx); rep != nil {
			rep.mu.Lock()
			fixes = slices.Clone(rep.encoding)
			rep.mu.Unlock()
		} else {
			var err error
			if fixes, err = s.encodingIssues(ctx); err != nil {
				return nil, err
			}
		}
		for _, f := range fixes {
			trackIDs = append(trackIDs, f.TrackID)
		}
		if len(trackIDs) == 0 {
			out := &EncodingResult{Items: []EncodingFix{}}
			if apply {
				out.Result = newBatch()
			}
			return out, nil
		}
	}
	if err := checkBatch(len(trackIDs), "trackIds"); err != nil {
		return nil, err
	}
	tracks, err := s.st.GetTracks(ctx, trackIDs, "")
	if err != nil {
		return nil, err
	}
	libs := s.libs()
	out := &EncodingResult{Items: []EncodingFix{}}
	res := newBatch()
	var todo []model.Track
	for _, t := range tracks {
		_, abs, err := s.trackFile(ctx, libs, &t)
		if err != nil {
			res.fail(t.ID, t.Path, err)
			continue
		}
		raw, err := tags.ReadRaw(abs)
		if err != nil {
			res.fail(t.ID, t.Path, fsErr(t.Path, err))
			continue
		}
		changes, enc := rawFix(raw)
		if len(changes) == 0 {
			continue
		}
		out.Items = append(out.Items, EncodingFix{TrackID: t.ID, Path: t.Path, Encoding: enc, Changes: changes})
		todo = append(todo, t)
	}
	if !apply {
		return out, nil
	}
	out.Result = res
	if len(todo) == 0 {
		return out, nil
	}

	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx)
	type done struct {
		t    model.Track
		diff map[string]Change
		enc  string
	}
	var ok []done
	for i, prev := range todo {
		// Re-load the track and re-analyse under the lock: it may have been renamed,
		// deleted or edited since the preview.
		fresh, err := s.st.GetTrack(ctx, prev.ID, "")
		if err != nil {
			res.fail(prev.ID, prev.Path, notFoundTrack(err))
			continue
		}
		t := *fresh
		enc := out.Items[i].Encoding
		write := TagMap{}
		if _, abs, err := s.trackFile(ctx, libs, &t); err == nil {
			if raw, err := tags.ReadRaw(abs); err == nil {
				var changes map[string]Change
				changes, enc = rawFix(raw)
				for k, c := range changes {
					write[k] = c.New
				}
			}
		}
		diff, err := s.writeTags(ctx, libs, &t, write)
		if err != nil {
			res.fail(t.ID, t.Path, err)
			continue
		}
		if len(diff) == 0 {
			continue // already fixed meanwhile
		}
		ok = append(ok, done{t, diff, enc})
	}

	byLib := map[int64][]string{}
	ids := make([]string, 0, len(ok))
	for _, d := range ok {
		byLib[d.t.LibraryID] = append(byLib[d.t.LibraryID], d.t.Path)
		ids = append(ids, d.t.ID)
	}
	for lib, paths := range byLib {
		s.rescan(ctx, lib, paths)
	}
	for _, d := range ok {
		s.logEdit(ctx, u, "encoding", d.t.ID, d.t.Path, map[string]any{"encoding": d.enc, "changes": d.diff})
	}
	res.Updated = s.tracksByID(ctx, ids, u.ID)
	if len(ok) > 0 {
		s.publish("encoding")
	}
	if err := res.failure(); err != nil {
		return nil, err
	}
	return out, nil
}

// EditLog returns a page of the edit log (optionally for one track), newest first.
func (s *Service) EditLog(ctx context.Context, trackID string, offset, limit int) ([]model.EditLogEntry, int, error) {
	entries, total, err := s.st.ListEditLog(ctx, trackID, offset, limit)
	if entries == nil {
		entries = []model.EditLogEntry{}
	}
	return entries, total, err
}

// missingFileIssues lists missing files, flagging those whose track carries user data.
func (s *Service) missingFileIssues(ctx context.Context, userID string, rep *doctorReport, offset, limit int) ([]Issue, int, error) {
	issues, total, err := s.trackIssues(ctx, userID, IssueMissingFiles, missingFilesWhere, rep, &rep.missingFiles, offset, limit, func(is *Issue, t *model.Track) {
		is.Message = "The file is missing: " + t.Path
	})
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(issues))
	for _, is := range issues {
		ids = append(ids, is.Tracks[0].ID)
	}
	used, err := s.st.TracksWithUserData(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range issues {
		issues[i].HasUserData = used[issues[i].Tracks[0].ID]
	}
	return issues, total, nil
}
