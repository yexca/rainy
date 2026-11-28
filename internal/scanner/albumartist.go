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

// Album-artist inference (docs/architecture/contract.md §5.8). A track without ALBUMARTIST
// that is not a compilation falls back to its own artist as album artist, which splits an
// album by several artists into one album per artist. inferAlbumArtists groups such tracks
// by album folder and album name and gives every track of a group with several artists one
// album artist.

// inferRow is a track whose album artist comes from the last fallback.
type inferRow struct {
	ID            string `db:"id"`
	Path          string `db:"path"`
	Dir           string `db:"dir"`
	Album         string `db:"album"`
	Artist        string `db:"artist"`
	ArtistID      string `db:"artist_id"`
	AlbumArtist   string `db:"album_artist"`
	AlbumArtistID string `db:"album_artist_id"`
	AlbumID       string `db:"album_id"`
	DiscNumber    int    `db:"disc_number"`
	TrackNumber   int    `db:"track_number"`
}

const inferRowSQL = `SELECT id, path, dir, album, artist, artist_id, album_artist, album_artist_id, album_id,
	disc_number, track_number FROM tracks WHERE library_id = ? AND missing = 0 AND album_artist_tag = '' AND compilation = 0`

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

// inferAlbumArtists returns the changes that give rows (tracks whose album artist comes from
// the last fallback) their inferred album artist. Rows are grouped by album folder and album
// name (case-insensitive). A group keeps each track's own artist as album artist when it has
// one artist, when the album is "[Unknown Album]", or when two different artists share a disc
// and track number (different albums with the same name in one folder). Otherwise every track
// gets the first artist all of them share (the first value of a multi-valued ARTIST), else
// "Various Artists".
func inferAlbumArtists(rows []inferRow) []store.AlbumArtistChange {
	type key struct{ dir, album string }
	groups := map[key][]*inferRow{}
	var order []key
	for i := range rows {
		r := &rows[i]
		k := key{albumDir(r.Dir), strings.ToLower(strings.TrimSpace(r.Album))}
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	var out []store.AlbumArtistChange
	for _, k := range order {
		g := groups[k]
		sort.Slice(g, func(i, j int) bool { return g[i].Path < g[j].Path })
		shared := groupAlbumArtist(g, k.album)
		for _, r := range g {
			name := shared
			if name == "" {
				name = r.Artist
			}
			c := store.AlbumArtistChange{TrackID: r.ID, AlbumArtist: name, AlbumArtistID: util.ArtistID(name),
				AlbumID: util.AlbumID(name, r.Album)}
			if r.AlbumArtist != c.AlbumArtist || r.AlbumArtistID != c.AlbumArtistID || r.AlbumID != c.AlbumID {
				out = append(out, c)
			}
		}
	}
	return out
}

// groupAlbumArtist is the album artist of a group sorted by path, or "" when each track keeps
// its own artist.
func groupAlbumArtist(g []*inferRow, album string) string {
	if len(g) < 2 || album == strings.ToLower(UnknownAlbum) {
		return ""
	}
	artists := map[string]bool{}
	type slot struct{ disc, track int }
	slots := map[slot]string{}
	for _, r := range g {
		artists[r.ArtistID] = true
		if r.TrackNumber > 0 {
			sl := slot{max(r.DiscNumber, 1), r.TrackNumber}
			if a, ok := slots[sl]; ok && a != r.ArtistID {
				return ""
			}
			slots[sl] = r.ArtistID
		}
	}
	if len(artists) < 2 {
		return ""
	}
	primary := ""
	for i, r := range g {
		first, _, _ := strings.Cut(r.Artist, tags.MultiValueJoiner)
		first = strings.TrimSpace(first)
		if i == 0 {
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

// inferAlbums runs album-artist inference over the album folders of res.dirs (all: every
// folder of the library), saves the changes and records them in res.
func (s *Scanner) inferAlbums(ctx context.Context, libraryID int64, res *scanResult, all bool) error {
	var rows []inferRow
	if all {
		if err := s.st.DB().R.SelectContext(ctx, &rows, inferRowSQL, libraryID); err != nil {
			return fmt.Errorf("loading tracks for album-artist inference: %w", err)
		}
	} else {
		targets := map[string]bool{}
		for d := range res.dirs {
			targets[albumDir(d)] = true
		}
		seen := map[string]bool{}
		for _, d := range keys(targets) {
			q, args := inferRowSQL, []any{libraryID}
			if d != "" {
				q += ` AND (dir = ? OR dir LIKE ? ESCAPE '\')`
				args = append(args, d, util.EscapeLike(d)+"/%")
			}
			var part []inferRow
			if err := s.st.DB().R.SelectContext(ctx, &part, q, args...); err != nil {
				return fmt.Errorf("loading tracks for album-artist inference: %w", err)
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
	changes := inferAlbumArtists(rows)
	if len(changes) == 0 {
		return nil
	}
	if err := s.st.SetAlbumArtists(ctx, changes); err != nil {
		return fmt.Errorf("inferring album artists: %w", err)
	}
	byID := make(map[string]*inferRow, len(rows))
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	for _, c := range changes {
		if r := byID[c.TrackID]; r != nil {
			res.touch(r.AlbumID, r.AlbumArtistID)
		}
		res.touch(c.AlbumID, c.AlbumArtistID)
	}
	res.updated += len(changes)
	return nil
}
