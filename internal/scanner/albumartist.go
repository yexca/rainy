package scanner

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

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
	ArtistLinks    string `db:"artist_links"`

	Artists, AlbumArtists []model.ArtistRef `db:"-"`
}

var groupRowSQL = `SELECT id, path, dir, album, artist, artist_id, album_artist, album_artist_id, album_id,
	album_artist_tag, compilation, mbz_album_id, disc_number, track_number, ` + store.ArtistLinksColumn("tracks") + `
	FROM tracks WHERE missing = 0`

var (
	inferableSQL = groupRowSQL + ` AND library_id = ? AND album_artist_tag = '' AND compilation = 0 AND mbz_album_id = ''`
	mbzSQL       = groupRowSQL + ` AND mbz_album_id != ''`
)

func albumDir(dir string) string {
	if dir == "" || !discDirRe.MatchString(path.Base(dir)) {
		return dir
	}
	if p := path.Dir(dir); p != "." {
		return p
	}
	return ""
}

type groupTarget struct {
	albumArtist, album, mbz string
	artists                 []model.ArtistRef
}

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
		var artists []model.ArtistRef
		switch {
		case albumArtist != "":
			for _, i := range g {
				if strings.EqualFold(explicitAlbumArtist(&rows[i]), albumArtist) {
					artists = explicitAlbumArtists(&rows[i])
					break
				}
			}
		case severalArtists(rows, g):
			albumArtist = sharedAlbumArtist(rows, g)
		default:
			albumArtist, artists = rows[g[0]].Artist, artistsOf(&rows[g[0]])
		}
		album := names.top()
		for _, i := range g {
			targets[i] = groupTarget{albumArtist, album, mbz, artists}
		}
	}

	for _, k := range folderOrder {
		g := folderGroups[k]
		shared := ""
		if k.album != strings.ToLower(UnknownAlbum) && severalArtists(rows, g) && !slotClash(rows, g) {
			shared = sharedAlbumArtist(rows, g)
		}
		for _, i := range g {
			if shared != "" {
				targets[i] = groupTarget{shared, rows[i].Album, "", nil}
			} else {
				targets[i] = groupTarget{rows[i].Artist, rows[i].Album, "", artistsOf(&rows[i])}
			}
		}
	}

	releases := map[string]map[string]bool{}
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
		artists := t.artists
		if len(artists) == 0 {
			artists = []model.ArtistRef{{ID: util.ArtistID(t.albumArtist), Name: t.albumArtist}}
		}
		c := store.AlbumArtistChange{TrackID: r.ID, AlbumArtist: t.albumArtist, AlbumArtistID: artists[0].ID, AlbumID: albumID,
			AlbumArtists: artists}
		if r.AlbumArtist != c.AlbumArtist || r.AlbumArtistID != c.AlbumArtistID || r.AlbumID != c.AlbumID ||
			!sameNames(albumArtistsOf(r), artists) {
			out = append(out, c)
		}
	}
	return out
}

func explicitAlbumArtist(r *groupRow) string {
	if r.AlbumArtistTag != "" {
		return r.AlbumArtistTag
	}
	if r.Compilation {
		return VariousArtist
	}
	return ""
}

// AlbumArtists belong to AlbumArtist, which an earlier grouping may have changed from the tag.
func explicitAlbumArtists(r *groupRow) []model.ArtistRef {
	if r.AlbumArtistTag == "" {
		return []model.ArtistRef{{ID: util.ArtistID(VariousArtist), Name: VariousArtist}}
	}
	if r.AlbumArtist == r.AlbumArtistTag && len(r.AlbumArtists) > 0 {
		return r.AlbumArtists
	}
	return artistRefs(util.SplitArtists(strings.Split(r.AlbumArtistTag, tags.MultiValueJoiner), nil, nil))
}

func artistsOf(r *groupRow) []model.ArtistRef {
	if len(r.Artists) > 0 {
		return r.Artists
	}
	return []model.ArtistRef{{ID: r.ArtistID, Name: r.Artist}}
}

func albumArtistsOf(r *groupRow) []model.ArtistRef {
	if len(r.AlbumArtists) > 0 {
		return r.AlbumArtists
	}
	return []model.ArtistRef{{ID: r.AlbumArtistID, Name: r.AlbumArtist}}
}

func artistKey(r *groupRow) string { return util.ArtistID(r.Artist) }

func severalArtists(rows []groupRow, g []int) bool {
	for _, i := range g[1:] {
		if artistKey(&rows[i]) != artistKey(&rows[g[0]]) {
			return true
		}
	}
	return false
}

func slotClash(rows []groupRow, g []int) bool {
	type slot struct{ disc, track int }
	slots := map[slot]string{}
	for _, i := range g {
		r := &rows[i]
		if r.TrackNumber <= 0 {
			continue
		}
		sl := slot{max(r.DiscNumber, 1), r.TrackNumber}
		if a, ok := slots[sl]; ok && a != artistKey(r) {
			return true
		}
		slots[sl] = artistKey(r)
	}
	return false
}

func sharedAlbumArtist(rows []groupRow, g []int) string {
	primary := ""
	for n, i := range g {
		first := rows[i].Artist
		if len(rows[i].Artists) > 0 {
			first = rows[i].Artists[0].Name
		}
		first, _, _ = strings.Cut(first, tags.MultiValueJoiner)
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
				// LIKE also matches deeper and differently cased folders.
				if targets[albumDir(r.Dir)] && !seen[r.ID] {
					seen[r.ID] = true
					rows = append(rows, r)
				}
			}
		}
	}
	stored := make(map[string]groupRow, len(rows))
	for i := range rows {
		rows[i].Artists, rows[i].AlbumArtists = store.DecodeArtistLinks(rows[i].ArtistLinks)
		stored[rows[i].ID] = rows[i]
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
			// Its own artists too: they carry the version (updated_at) of their newest track.
			for _, a := range append(slices.Clone(r.AlbumArtists), r.Artists...) {
				res.touch("", a.ID)
			}
		}
		res.touch(c.AlbumID, c.AlbumArtistID)
		for _, a := range c.AlbumArtists {
			res.touch("", a.ID)
		}
	}
	res.updated += len(changes)
	return nil
}
