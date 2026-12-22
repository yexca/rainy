package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// Track artists (docs/architecture/contract.md §5.1): track_artists links every track to each
// of its artists (role 'artist') and album artists (role 'album_artist') in tag order. Artist
// aggregates, artist pages and artist filters go through it; tracks.artist_id and
// tracks.album_artist_id hold the first of each.

// Roles of track_artists rows.
const (
	RoleArtist      = "artist"
	RoleAlbumArtist = "album_artist"
)

// trackArtistLinks is the artist_links column of a track query over alias t.
var trackArtistLinks = ArtistLinksColumn("t")

// ArtistLinksColumn returns the artist_links column of a query over the tracks alias: the
// track's links as a JSON array of [role, artist id, name], by role and position, which
// DecodeArtistLinks reads.
func ArtistLinksColumn(alias string) string {
	return `COALESCE((SELECT json_group_array(json_array(ta.role, ta.artist_id, ta.name) ORDER BY ta.role, ta.position)
	FROM track_artists ta WHERE ta.track_id = ` + alias + `.id), '[]') AS artist_links`
}

// DecodeArtistLinks splits an artist_links value into the artist and album-artist lists
// (nil when the track has none in a role).
func DecodeArtistLinks(s string) (artists, albumArtists []model.ArtistRef) {
	var links [][3]string
	if s != "" {
		_ = json.Unmarshal([]byte(s), &links)
	}
	for _, l := range links {
		ref := model.ArtistRef{ID: l[1], Name: l[2]}
		switch l[0] {
		case RoleArtist:
			artists = append(artists, ref)
		case RoleAlbumArtist:
			albumArtists = append(albumArtists, ref)
		}
	}
	return artists, albumArtists
}

// albumArtistLinks is the artist_links column of an album query over alias al: the album
// artists of its present tracks as a JSON array of [artist id, name], the album's own album
// artist first, then by position and the first track they appear on.
const albumArtistLinks = `COALESCE((SELECT json_group_array(json_array(x.artist_id, x.name) ORDER BY x.own DESC, x.pos, x.first, x.artist_id)
	FROM (SELECT ta.artist_id, MIN(ta.name) AS name, ta.artist_id = al.album_artist_id AS own, MIN(ta.position) AS pos,
			MIN(xt.disc_number * 100000 + xt.track_number) AS first
		FROM tracks xt JOIN track_artists ta ON ta.track_id = xt.id AND ta.role = 'album_artist'
		WHERE xt.album_id = al.id AND xt.missing = 0 GROUP BY ta.artist_id) x), '[]') AS artist_links`

// fillTrackArtists decodes t.ArtistLinks into Artists and AlbumArtists; a track without
// links gets one artist from ArtistID / Artist (and AlbumArtistID / AlbumArtist).
func fillTrackArtists(t *model.Track) {
	t.Artists, t.AlbumArtists = DecodeArtistLinks(t.ArtistLinks)
	if len(t.Artists) == 0 {
		t.Artists = model.SingleArtist(t.ArtistID, t.Artist)
	}
	if len(t.AlbumArtists) == 0 {
		t.AlbumArtists = model.SingleArtist(t.AlbumArtistID, t.AlbumArtist)
	}
	t.ArtistLinks = ""
}

// fillAlbumArtists decodes a.ArtistLinks into Artists (Album.Fill falls back to the album
// artist).
func fillAlbumArtists(a *model.Album) {
	a.Artists = nil
	var links [][2]string
	if a.ArtistLinks != "" {
		_ = json.Unmarshal([]byte(a.ArtistLinks), &links)
	}
	for _, l := range links {
		a.Artists = append(a.Artists, model.ArtistRef{ID: l[0], Name: l[1]})
	}
	a.ArtistLinks = ""
}

// normalizeArtists makes refs a list of distinct names whose ids are the hashes of the
// names resolved through aliases (an alias links to the artist it is merged into, so two
// names can share an id); an empty list becomes one artist (id, name), or none when name is
// empty.
func normalizeArtists(refs []model.ArtistRef, id, name string, aliases aliasMap) []model.ArtistRef {
	out := make([]model.ArtistRef, 0, len(refs))
	seen := map[string]bool{}
	for _, r := range refs {
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			continue
		}
		own := util.ArtistID(r.Name)
		r.ID = aliases.resolve(own)
		if !seen[own] {
			seen[own] = true
			out = append(out, r)
		}
	}
	if len(out) == 0 && name != "" {
		if id == "" {
			id = util.ArtistID(name)
		}
		out = append(out, model.ArtistRef{ID: aliases.resolve(id), Name: name})
	}
	return out
}

// writeTrackArtists replaces the track_artists rows of one track and role.
func writeTrackArtists(ctx context.Context, tx *sqlx.Tx, trackID, role string, refs []model.ArtistRef) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM track_artists WHERE track_id = ? AND role = ?`, trackID, role); err != nil {
		return err
	}
	for i, r := range refs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO track_artists (track_id, role, position, artist_id, name) VALUES (?, ?, ?, ?, ?)`,
			trackID, role, i, r.ID, r.Name); err != nil {
			return fmt.Errorf("linking artist %q: %w", r.Name, err)
		}
	}
	return nil
}

// LinkedToArtists returns a condition that holds for the tracks (column <prefix>id) linked
// to one of n artist ids bound in order, in role ("" = either role).
func LinkedToArtists(prefix, role string, n int) string {
	if n == 1 {
		return linkedTo(prefix, role, "?")
	}
	return prefix + `id IN (SELECT track_id FROM track_artists WHERE artist_id IN (` + placeholders(n) + `)` + roleCond(role) + `)`
}

// linkedTo returns a condition that holds for the tracks (column <prefix>id) linked to the
// artist id expr in role ("" = either role).
func linkedTo(prefix, role, expr string) string {
	return prefix + `id IN (SELECT track_id FROM track_artists WHERE artist_id = ` + expr + roleCond(role) + `)`
}

func roleCond(role string) string { return roleCondOf("", role) }

// roleCondOf is " AND <prefix>role = '<role>'", or "" for either role.
func roleCondOf(prefix, role string) string {
	if role == "" {
		return ""
	}
	return ` AND ` + prefix + `role = '` + role + `'`
}

// albumArtistAlbums selects the ids of the albums with a present track linked to the artist
// id expr as album artist.
func albumArtistAlbums(expr string) string {
	return `SELECT xt.album_id FROM track_artists xa JOIN tracks xt ON xt.id = xa.track_id
		WHERE xa.artist_id = ` + expr + ` AND xa.role = 'album_artist' AND xt.missing = 0`
}

// trackArtistIDs returns the artist ids every role links to the given tracks, with their
// artist_id and album_artist_id columns.
func trackArtistIDs(ctx context.Context, q sqlx.QueryerContext, ids []string) ([]string, error) {
	var out []string
	for _, chunk := range chunks(dedupe(ids)) {
		ph, args := placeholders(len(chunk)), anys(chunk)
		var got []string
		if err := sqlx.SelectContext(ctx, q, &got, `SELECT artist_id FROM track_artists WHERE track_id IN (`+ph+`)
			UNION SELECT artist_id FROM tracks WHERE id IN (`+ph+`)
			UNION SELECT album_artist_id FROM tracks WHERE id IN (`+ph+`)`, append(append(args, args...), args...)...); err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return dedupe(out), nil
}

// artistHasTrack returns a condition over the artists alias ar that holds when a present
// track readable by ctx (alias t) is linked to the artist in role ("" = either role) and
// matches cond ("" = any; without bind parameters, as it may appear twice). narrow only
// picks how it is evaluated: true collects the artists of the matching tracks once, which
// costs time for each of those tracks; false looks for one matching track per artist, first
// among those it is the first artist of (tracks.artist_id or album_artist_id, always the id
// of the first link), which takes fewer index lookups than going through track_artists. The
// index is named because, without statistics (a database not analyzed yet), SQLite may walk
// the whole library for every artist instead.
func artistHasTrack(ctx context.Context, narrow bool, role, cond string) string {
	match := ` AND t.missing = 0`
	if c := trackSetCond(ctx, "t."); c != "" {
		match += ` AND ` + c
	}
	if cond != "" {
		match += ` AND ` + cond
	}
	if narrow {
		return `ar.id IN (SELECT ta.artist_id FROM tracks t CROSS JOIN track_artists ta ON ta.track_id = t.id
			WHERE 1` + roleCondOf("ta.", role) + match + `)`
	}
	first, index := "artist_id", "idx_tracks_artist"
	if role == RoleAlbumArtist {
		first, index = "album_artist_id", "idx_tracks_album_artist"
	}
	return `(EXISTS (SELECT 1 FROM tracks t INDEXED BY ` + index + ` WHERE t.` + first + ` = ar.id` + match + `)
		OR EXISTS (SELECT 1 FROM track_artists ta CROSS JOIN tracks t ON t.id = ta.track_id
			WHERE ta.artist_id = ar.id` + roleCondOf("ta.", role) + match + `))`
}
