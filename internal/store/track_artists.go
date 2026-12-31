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

const (
	RoleArtist      = "artist"
	RoleAlbumArtist = "album_artist"
)

var trackArtistLinks = ArtistLinksColumn("t")

func ArtistLinksColumn(alias string) string {
	return `COALESCE((SELECT json_group_array(json_array(ta.role, ta.artist_id, ta.name) ORDER BY ta.role, ta.position)
	FROM track_artists ta WHERE ta.track_id = ` + alias + `.id), '[]') AS artist_links`
}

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

const albumArtistLinks = `COALESCE((SELECT json_group_array(json_array(x.artist_id, x.name) ORDER BY x.own DESC, x.pos, x.first, x.artist_id)
	FROM (SELECT ta.artist_id, MIN(ta.name) AS name, ta.artist_id = al.album_artist_id AS own, MIN(ta.position) AS pos,
			MIN(xt.disc_number * 100000 + xt.track_number) AS first
		FROM tracks xt JOIN track_artists ta ON ta.track_id = xt.id AND ta.role = 'album_artist'
		WHERE xt.album_id = al.id AND xt.missing = 0 GROUP BY ta.artist_id) x), '[]') AS artist_links`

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

func LinkedToArtists(prefix, role string, n int) string {
	if n == 1 {
		return linkedTo(prefix, role, "?")
	}
	return prefix + `id IN (SELECT track_id FROM track_artists WHERE artist_id IN (` + placeholders(n) + `)` + roleCond(role) + `)`
}

func linkedTo(prefix, role, expr string) string {
	return prefix + `id IN (SELECT track_id FROM track_artists WHERE artist_id = ` + expr + roleCond(role) + `)`
}

func roleCond(role string) string { return roleCondOf("", role) }

func roleCondOf(prefix, role string) string {
	if role == "" {
		return ""
	}
	return ` AND ` + prefix + `role = '` + role + `'`
}

func albumArtistAlbums(expr string) string {
	return `SELECT xt.album_id FROM track_artists xa JOIN tracks xt ON xt.id = xa.track_id
		WHERE xa.artist_id = ` + expr + ` AND xa.role = 'album_artist' AND xt.missing = 0`
}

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

// cond is used twice, so it must not bind parameters. narrow only picks the plan. The index is named because without
// statistics SQLite may walk the whole library for every artist.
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
