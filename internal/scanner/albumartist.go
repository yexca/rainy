package scanner

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

// Album grouping (docs/architecture/contract.md §5.8). buildTrack derives each track's album
// from its own tags. groupAlbums then settles what needs the other tracks of an album:
//   - tracks with a MusicBrainz album id form one album per id, wherever they are;
//   - a track without ALBUMARTIST, compilation flag or MusicBrainz album id falls back to its
//     own artist as album artist, which splits an album by several artists, so such tracks are
//     grouped by album folder and album name and every track of a group with several artists
//     gets one album artist.

// groupRow is a track whose album groupAlbums may change.
type groupRow struct {
	ID             string `db:"id"`
	Path           string `db:"path"`
	Dir            string `db:"dir"`
	Album          string `db:"album"`
	Artist         string `db:"artist"`
	ArtistID       string `db:"artist_id"`
	AlbumArtist    string `db:"album_artist"`
	AlbumArtistID  string `db:"album_artist_id"`
	AlbumID        string `db:"album_id"`
	AlbumArtistTag string `db:"album_artist_tag"`
	Compilation    bool   `db:"compilation"`
	MbzAlbumID     string `db:"mbz_album_id"`
	DiscNumber     int    `db:"disc_number"`
	TrackNumber    int    `db:"track_number"`
}

const groupRowSQL = `SELECT id, path, dir, album, artist, artist_id, album_artist, album_artist_id, album_id,
	album_artist_tag, compilation, mbz_album_id, disc_number, track_number FROM tracks WHERE missing = 0`

// Inferable tracks (grouped by folder) and tracks with a MusicBrainz album id (grouped by id,
// across libraries: album ids are global).
const (
	inferableSQL = groupRowSQL + ` AND library_id = ? AND album_artist_tag = '' AND compilation = 0 AND mbz_album_id = ''`
	mbzSQL       = groupRowSQL + ` AND mbz_album_id != ''`
)

// albumDir is the folder an album is grouped by: the track's folder, or its parent for
// per-disc folders such as "CD1" or "Disc 2".
func albumDir(dir string) string {
	if dir == "" || !discDirRe.MatchString(path.Base(dir)) {
		return dir
	}
	if p := path.Dir(dir); p != "." {
		return p
	}
	return ""
}

// groupTarget is the album a row belongs to: its effective album artist, the album name its
// id hashes and the MusicBrainz album id ("" for folder groups).
type groupTarget struct{ albumArtist, album, mbz string }

// groupAlbums returns the changes that put rows into their albums. rows must hold every
// non-missing track with a MusicBrainz album id, and the inferable tracks (no ALBUMARTIST, no
// compilation flag, no MusicBrainz album id) of whole album folders.
//
// A MusicBrainz group (tracks with the same id, case-insensitive) takes the most common
// explicit album artist of its tracks (ALBUMARTIST, else "Various Artists" for a compilation)
// and the most common album name; without explicit album artists it takes its artist, or
// sharedAlbumArtist when it has several. Its album id is util.AlbumID(album artist, album) unless another MusicBrainz group
// has the same album artist and name (another release of the album): then each of them gets
// util.HashID("album", album artist, album, MusicBrainz id).
//
// Inferable tracks are grouped by album folder and album name (case-insensitive). A group keeps
// each track's own artist as album artist when it has one artist, when the album is
// "[Unknown Album]", or when two different artists share a disc and track number (different
// albums with the same name in one folder); otherwise every track gets sharedAlbumArtist.
func groupAlbums(rows []groupRow) []store.AlbumArtistChange {
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Path < rows[j].Path || (rows[i].Path == rows[j].Path && rows[i].ID < rows[j].ID)
	})
	targets := make([]groupTarget, len(rows))

	type folderKey struct{ dir, album string }
	mbzGroups := map[string][]int{}
	folderGroups := map[folderKey][]int{}
	var mbzOrder []string
	var folderOrder []folderKey
	for i := range rows {
		r := &rows[i]
		if mbz := strings.ToLower(strings.TrimSpace(r.MbzAlbumID)); mbz != "" {
			if mbzGroups[mbz] == nil {
				mbzOrder = append(mbzOrder, mbz)
			}
			mbzGroups[mbz] = append(mbzGroups[mbz], i)
			continue
		}
		k := folderKey{albumDir(r.Dir), strings.ToLower(strings.TrimSpace(r.Album))}
		if folderGroups[k] == nil {
			folderOrder = append(folderOrder, k)
		}
		folderGroups[k] = append(folderGroups[k], i)
	}

	for _, mbz := range mbzOrder {
		g := mbzGroups[mbz]
		var explicit, names counter
		for _, i := range g {
			explicit.add(explicitAlbumArtist(&rows[i]))
			names.add(rows[i].Album)
		}
		albumArtist := explicit.top()
		switch {
		case albumArtist != "":
		case severalArtists(rows, g):
			albumArtist = sharedAlbumArtist(rows, g)
		default:
			albumArtist = rows[g[0]].Artist
		}
		album := names.top()
		for _, i := range g {
			targets[i] = groupTarget{albumArtist, album, mbz}
		}
	}

	for _, k := range folderOrder {
		g := folderGroups[k]
		shared := ""
		if k.album != strings.ToLower(UnknownAlbum) && severalArtists(rows, g) && !slotClash(rows, g) {
			shared = sharedAlbumArtist(rows, g)
		}
		for _, i := range g {
			name := shared
			if name == "" {
				name = rows[i].Artist
			}
			targets[i] = groupTarget{name, rows[i].Album, ""}
		}
	}

	// Releases sharing an album artist and name keep apart through their MusicBrainz ids.
	releases := map[string]map[string]bool{} // plain album id → MusicBrainz ids
	for _, t := range targets {
		if t.mbz != "" {
			id := util.AlbumID(t.albumArtist, t.album)
			if releases[id] == nil {
				releases[id] = map[string]bool{}
			}
			releases[id][t.mbz] = true
		}
	}
	var out []store.AlbumArtistChange
	for i := range rows {
		r, t := &rows[i], targets[i]
		albumID := util.AlbumID(t.albumArtist, t.album)
		if t.mbz != "" && len(releases[albumID]) > 1 {
			albumID = util.HashID("album", t.albumArtist, t.album, t.mbz)
		}
		c := store.AlbumArtistChange{TrackID: r.ID, AlbumArtist: t.albumArtist, AlbumArtistID: util.ArtistID(t.albumArtist), AlbumID: albumID}
		if r.AlbumArtist != c.AlbumArtist || r.AlbumArtistID != c.AlbumArtistID || r.AlbumID != c.AlbumID {
			out = append(out, c)
		}
	}
	return out
}

// explicitAlbumArtist is the album artist a track's tags name: ALBUMARTIST, else "Various
// Artists" for a compilation, else "".
func explicitAlbumArtist(r *groupRow) string {
	if r.AlbumArtistTag != "" {
		return r.AlbumArtistTag
	}
	if r.Compilation {
		return VariousArtist
	}
	return ""
}

// severalArtists reports whether the rows g (indexes into rows) have more than one artist.
func severalArtists(rows []groupRow, g []int) bool {
	for _, i := range g[1:] {
		if rows[i].ArtistID != rows[g[0]].ArtistID {
			return true
		}
	}
	return false
}

// slotClash reports whether two different artists share a disc and track number in g.
func slotClash(rows []groupRow, g []int) bool {
	type slot struct{ disc, track int }
	slots := map[slot]string{}
	for _, i := range g {
		r := &rows[i]
		if r.TrackNumber <= 0 {
			continue
		}
		sl := slot{max(r.DiscNumber, 1), r.TrackNumber}
		if a, ok := slots[sl]; ok && a != r.ArtistID {
			return true
		}
		slots[sl] = r.ArtistID
	}
	return false
}

// sharedAlbumArtist is the first artist every track of g starts with (the first value of a
// multi-valued ARTIST, spelled as on the first track by path), else "Various Artists".
func sharedAlbumArtist(rows []groupRow, g []int) string {
	primary := ""
	for n, i := range g {
		first, _, _ := strings.Cut(rows[i].Artist, tags.MultiValueJoiner)
		first = strings.TrimSpace(first)
		if n == 0 {
			primary = first
		} else if !strings.EqualFold(first, primary) {
			return VariousArtist
		}
	}
	if primary == "" {
		return VariousArtist
	}
	return primary
}

// counter returns the most common non-empty value (case-insensitive), spelled as first seen;
// ties go to the value seen first.
type counter struct {
	order    []string
	n        map[string]int
	spelling map[string]string
}

func (c *counter) add(v string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	k := strings.ToLower(v)
	if c.n == nil {
		c.n, c.spelling = map[string]int{}, map[string]string{}
	}
	if _, ok := c.n[k]; !ok {
		c.order = append(c.order, k)
		c.spelling[k] = v
	}
	c.n[k]++
}

func (c *counter) top() string {
	best, bestN := "", 0
	for _, k := range c.order {
		if c.n[k] > bestN {
			best, bestN = k, c.n[k]
		}
	}
	return c.spelling[best]
}

// inferAlbums runs groupAlbums over every track with a MusicBrainz album id and the inferable
// tracks of the album folders of res.dirs (all: every folder of the library), saves the
// changes and records them in res.
func (s *Scanner) inferAlbums(ctx context.Context, libraryID int64, res *scanResult, all bool) error {
	var rows []groupRow
	if err := s.st.DB().R.SelectContext(ctx, &rows, mbzSQL); err != nil {
		return fmt.Errorf("loading tracks for album grouping: %w", err)
	}
	if all {
		var part []groupRow
		if err := s.st.DB().R.SelectContext(ctx, &part, inferableSQL, libraryID); err != nil {
			return fmt.Errorf("loading tracks for album grouping: %w", err)
		}
		rows = append(rows, part...)
	} else {
		targets := map[string]bool{}
		for d := range res.dirs {
			targets[albumDir(d)] = true
		}
		seen := map[string]bool{}
		for _, d := range keys(targets) {
			q, args := inferableSQL, []any{libraryID}
			if d != "" {
				q += ` AND (dir = ? OR dir LIKE ? ESCAPE '\')`
				args = append(args, d, util.EscapeLike(d)+"/%")
			}
			var part []groupRow
			if err := s.st.DB().R.SelectContext(ctx, &part, q, args...); err != nil {
				return fmt.Errorf("loading tracks for album grouping: %w", err)
			}
			for _, r := range part {
				// LIKE also matches deeper and differently cased folders; keep the groups asked for.
				if targets[albumDir(r.Dir)] && !seen[r.ID] {
					seen[r.ID] = true
					rows = append(rows, r)
				}
			}
		}
	}
	stored := make(map[string]groupRow, len(rows))
	for _, r := range rows {
		stored[r.ID] = r
	}
	changes := groupAlbums(rows)
	if len(changes) == 0 {
		return nil
	}
	if err := s.st.SetAlbumArtists(ctx, changes); err != nil {
		return fmt.Errorf("grouping albums: %w", err)
	}
	for _, c := range changes {
		if r, ok := stored[c.TrackID]; ok {
			res.touch(r.AlbumID, r.AlbumArtistID)
		}
		res.touch(c.AlbumID, c.AlbumArtistID)
	}
	res.updated += len(changes)
	return nil
}
