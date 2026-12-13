package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// Artist aliases (artist_aliases, docs/architecture/contract.md §5.4): a manager merges other
// names of an artist into it. Every write of track_artists resolves a name's id through the
// aliases (normalizeArtists), so a track credited to an alias links to the artist it is
// merged into while keeping the credited name; changing the aliases relinks the tracks
// already stored (relinkArtists). An alias is never itself merged into, and an artist with
// aliases is never an alias, so one lookup resolves any name.

// MaxArtistAliases is the most aliases an artist can have.
const MaxArtistAliases = 50

// aliasMap maps the id of every alias to the id of the artist it is merged into.
type aliasMap map[string]string

// resolve returns the id of the artist id is merged into, or id.
func (m aliasMap) resolve(id string) string {
	if to, ok := m[id]; ok {
		return to
	}
	return id
}

// loadAliasMap loads every alias.
func loadAliasMap(ctx context.Context, q sqlx.QueryerContext) (aliasMap, error) {
	var rows []struct {
		AliasID  string `db:"alias_id"`
		ArtistID string `db:"artist_id"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, `SELECT alias_id, artist_id FROM artist_aliases`); err != nil {
		return nil, fmt.Errorf("loading artist aliases: %w", err)
	}
	m := make(aliasMap, len(rows))
	for _, r := range rows {
		m[r.AliasID] = r.ArtistID
	}
	return m, nil
}

// aliasRow is one row of artist_aliases.
type aliasRow struct {
	AliasID    string `db:"alias_id"`
	AliasName  string `db:"alias_name"`
	ArtistID   string `db:"artist_id"`
	ArtistName string `db:"artist_name"`
	Display    bool   `db:"display"`
}

// loadArtistAliases returns the names of every merged artist, by artist id.
func loadArtistAliases(ctx context.Context, q sqlx.QueryerContext, cond string, args ...any) (map[string]*model.ArtistAliases, error) {
	var rows []aliasRow
	if err := sqlx.SelectContext(ctx, q, &rows, `SELECT alias_id, alias_name, artist_id, artist_name, display
		FROM artist_aliases`+cond+` ORDER BY artist_id, position, alias_id`, args...); err != nil {
		return nil, fmt.Errorf("loading artist aliases: %w", err)
	}
	out := map[string]*model.ArtistAliases{}
	for _, r := range rows {
		n := out[r.ArtistID]
		if n == nil {
			n = &model.ArtistAliases{Name: r.ArtistName, Display: r.ArtistName, Aliases: []string{}}
			out[r.ArtistID] = n
		}
		n.Aliases = append(n.Aliases, r.AliasName)
		if r.Display {
			n.Display = r.AliasName
		}
	}
	return out, nil
}

// ArtistAliases returns the names of the merged artist artistID, or nil when it has no aliases.
func (s *Store) ArtistAliases(ctx context.Context, artistID string) (*model.ArtistAliases, error) {
	names, err := loadArtistAliases(ctx, s.db.R, ` WHERE artist_id = ?`, artistID)
	if err != nil {
		return nil, err
	}
	return names[artistID], nil
}

// ListMergedArtists returns every artist with aliases, by shown name, each resolved as in
// ArtistMembers (an artist whose songs the user cannot see is left out). Never nil.
func (s *Store) ListMergedArtists(ctx context.Context, userID string) ([]model.MergedArtist, error) {
	names, err := loadArtistAliases(ctx, s.db.R, "")
	if err != nil {
		return nil, err
	}
	refs := make([]artistRef, 0, len(names))
	for id, n := range names {
		refs = append(refs, artistRef{ID: id, Name: n.Display})
	}
	sort.Slice(refs, func(i, j int) bool {
		a, b := strings.ToLower(refs[i].Name), strings.ToLower(refs[j].Name)
		if a != b {
			return a < b
		}
		return refs[i].ID < refs[j].ID
	})
	resolve, err := s.artistResolver(ctx, userID, refs)
	if err != nil {
		return nil, err
	}
	out := make([]model.MergedArtist, 0, len(refs))
	for _, m := range resolve(refs) {
		out = append(out, model.MergedArtist{ArtistMember: m, Names: *names[m.ID]})
	}
	return out, nil
}

// SetArtistAliases makes names, in order, the aliases of the artist (artistID, artistName),
// which is shown with display: "" or its own name, else one of the aliases. Names are
// trimmed; empty names and case-insensitive duplicates are dropped. The tracks credited to
// a name that becomes or stops being an alias are relinked, the favorite and rating of a
// new alias carry over to the artist (the alias keeps its own, for when it is split off
// again), and the aggregates of the touched albums and artists are refreshed. ErrInvalid
// when a name is the artist's own, too long, an alias of another artist or an artist with
// aliases of its own, when the artist is itself an alias, when display is not one of its
// names, or when there are too many names.
func (s *Store) SetArtistAliases(ctx context.Context, artistID, artistName string, names []string, display string) error {
	type alias struct{ id, name string }
	var aliases []alias
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if utf8.RuneCountInString(n) > MaxArtistNameLength {
			return fmt.Errorf("%w: a name is longer than %d characters", ErrInvalid, MaxArtistNameLength)
		}
		id := util.ArtistID(n)
		if id == artistID {
			return fmt.Errorf("%w: an artist cannot be another name of itself", ErrInvalid)
		}
		if !seen[id] {
			seen[id] = true
			aliases = append(aliases, alias{id, n})
		}
	}
	if len(aliases) > MaxArtistAliases {
		return fmt.Errorf("%w: an artist has at most %d other names", ErrInvalid, MaxArtistAliases)
	}
	displayID := ""
	if d := strings.TrimSpace(display); d != "" && util.ArtistID(d) != artistID {
		displayID = util.ArtistID(d)
		if !seen[displayID] {
			return fmt.Errorf("%w: the shown name must be one of the artist's names", ErrInvalid)
		}
	}

	var albums, artists []string
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var owner []string
		if err := tx.SelectContext(ctx, &owner, `SELECT artist_name FROM artist_aliases WHERE alias_id = ?`, artistID); err != nil {
			return err
		}
		if len(owner) > 0 {
			return fmt.Errorf("%w: %q is another name of %q", ErrInvalid, artistName, owner[0])
		}
		for _, a := range aliases {
			var other []string
			if err := tx.SelectContext(ctx, &other, `SELECT artist_name FROM artist_aliases WHERE alias_id = ? AND artist_id != ?`,
				a.id, artistID); err != nil {
				return err
			}
			if len(other) > 0 {
				return fmt.Errorf("%w: %q is already another name of %q", ErrInvalid, a.name, other[0])
			}
			var merged bool
			if err := tx.GetContext(ctx, &merged, `SELECT EXISTS (SELECT 1 FROM artist_aliases WHERE artist_id = ?)`, a.id); err != nil {
				return err
			}
			if merged {
				return fmt.Errorf("%w: %q has other names of its own", ErrInvalid, a.name)
			}
		}
		var old []string
		if err := tx.SelectContext(ctx, &old, `SELECT alias_id FROM artist_aliases WHERE artist_id = ?`, artistID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM artist_aliases WHERE artist_id = ?`, artistID); err != nil {
			return err
		}
		now := util.NowMs()
		wasAlias := map[string]bool{}
		for _, id := range old {
			wasAlias[id] = true
		}
		var added []string
		for i, a := range aliases {
			if _, err := tx.ExecContext(ctx, `INSERT INTO artist_aliases (alias_id, alias_name, artist_id, artist_name, position, display, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, a.id, a.name, artistID, artistName, i, a.id == displayID, now); err != nil {
				return fmt.Errorf("adding name %q: %w", a.name, err)
			}
			if !wasAlias[a.id] {
				added = append(added, a.id)
			}
		}
		if err := carryArtistAnnotations(ctx, tx, artistID, added); err != nil {
			return err
		}
		ids := append([]string{artistID}, old...)
		for _, a := range aliases {
			ids = append(ids, a.id)
		}
		var err error
		albums, artists, err = relinkArtists(ctx, tx, dedupe(ids))
		return err
	})
	if err != nil {
		return err
	}
	return s.refreshRelinked(ctx, albums, append(artists, artistID))
}

// DeleteArtistAliases splits every alias off the artist artistID again (relinking their
// tracks), whether or not the artist still has songs. ErrNotFound when it has no aliases.
func (s *Store) DeleteArtistAliases(ctx context.Context, artistID string) error {
	var albums, artists []string
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var old []string
		if err := tx.SelectContext(ctx, &old, `SELECT alias_id FROM artist_aliases WHERE artist_id = ?`, artistID); err != nil {
			return err
		}
		if len(old) == 0 {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM artist_aliases WHERE artist_id = ?`, artistID); err != nil {
			return err
		}
		var err error
		albums, artists, err = relinkArtists(ctx, tx, append([]string{artistID}, old...))
		return err
	})
	if err != nil {
		return err
	}
	return s.refreshRelinked(ctx, albums, append(artists, artistID))
}

// RelinkArtistAliases relinks the tracks of every alias and merged artist whose links do not
// follow the aliases (a write that raced a change of them) and refreshes what changed.
// RefreshAll runs it first.
func (s *Store) RelinkArtistAliases(ctx context.Context) error {
	var ids []string
	if err := s.db.R.SelectContext(ctx, &ids, `SELECT alias_id FROM artist_aliases UNION SELECT artist_id FROM artist_aliases`); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	var albums, artists []string
	if err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		var err error
		albums, artists, err = relinkArtists(ctx, tx, ids)
		return err
	}); err != nil {
		return err
	}
	if len(artists) == 0 {
		return nil
	}
	return s.refreshRelinked(ctx, albums, artists)
}

func (s *Store) refreshRelinked(ctx context.Context, albums, artists []string) error {
	if err := s.RefreshAlbums(ctx, dedupe(albums)); err != nil {
		return fmt.Errorf("refreshing albums: %w", err)
	}
	if err := s.RefreshArtists(ctx, dedupe(artists)); err != nil {
		return fmt.Errorf("refreshing artists: %w", err)
	}
	return nil
}

// relinkArtists points every track_artists row linked to one of ids at the artist its name
// resolves to, then sets artist_id and album_artist_id of the tracks it changed to their
// first links and bumps their updated_at. It returns the albums of those tracks and the
// artists their rows left or joined.
func relinkArtists(ctx context.Context, tx *sqlx.Tx, ids []string) (albums, artists []string, err error) {
	aliases, err := loadAliasMap(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	type linkRow struct {
		TrackID  string `db:"track_id"`
		Role     string `db:"role"`
		Position int    `db:"position"`
		ArtistID string `db:"artist_id"`
		Name     string `db:"name"`
	}
	tracks := map[string]bool{}
	touched := map[string]bool{}
	for _, chunk := range chunks(dedupe(ids)) {
		var rows []linkRow
		if err := tx.SelectContext(ctx, &rows, `SELECT track_id, role, position, artist_id, name FROM track_artists
			WHERE artist_id IN (`+placeholders(len(chunk))+`)`, anys(chunk)...); err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			want := aliases.resolve(util.ArtistID(r.Name))
			if want == r.ArtistID {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE track_artists SET artist_id = ? WHERE track_id = ? AND role = ? AND position = ?`,
				want, r.TrackID, r.Role, r.Position); err != nil {
				return nil, nil, fmt.Errorf("relinking %q: %w", r.Name, err)
			}
			tracks[r.TrackID] = true
			touched[r.ArtistID], touched[want] = true, true
		}
	}
	if len(tracks) == 0 {
		return nil, nil, nil
	}
	now := util.NowMs()
	ids = sortedKeys(tracks)
	for _, chunk := range chunks(ids) {
		ph, args := placeholders(len(chunk)), anys(chunk)
		if _, err := tx.ExecContext(ctx, `UPDATE tracks SET
			artist_id = COALESCE((SELECT artist_id FROM track_artists WHERE track_id = tracks.id AND role = 'artist' ORDER BY position LIMIT 1), artist_id),
			album_artist_id = COALESCE((SELECT artist_id FROM track_artists WHERE track_id = tracks.id AND role = 'album_artist' ORDER BY position LIMIT 1), album_artist_id),
			updated_at = `+bumpVersion+` WHERE id IN (`+ph+`)`, append([]any{now, now}, args...)...); err != nil {
			return nil, nil, fmt.Errorf("relinking tracks: %w", err)
		}
		var part []string
		if err := tx.SelectContext(ctx, &part, `SELECT DISTINCT album_id FROM tracks WHERE id IN (`+ph+`)`, args...); err != nil {
			return nil, nil, err
		}
		albums = append(albums, part...)
	}
	return albums, sortedKeys(touched), nil
}

// carryArtistAnnotations gives the artist each user's earliest favorite, highest rating,
// most plays and latest play among it and the aliases. The aliases keep their own rows, so
// repeating this changes nothing.
func carryArtistAnnotations(ctx context.Context, tx *sqlx.Tx, artistID string, aliasIDs []string) error {
	for _, chunk := range chunks(aliasIDs) {
		args := append([]any{artistID}, anys(chunk)...)
		if _, err := tx.ExecContext(ctx, `INSERT INTO annotations (user_id, item_type, item_id, starred_at, rating, play_count, played_at)
			SELECT user_id, 'artist', ?, MIN(starred_at), MAX(rating), MAX(play_count), MAX(played_at)
			FROM annotations WHERE item_type = 'artist' AND item_id IN (`+placeholders(len(chunk))+`) GROUP BY user_id
			ON CONFLICT (user_id, item_type, item_id) DO UPDATE SET
				starred_at = CASE WHEN annotations.starred_at IS NULL THEN excluded.starred_at
					WHEN excluded.starred_at IS NULL THEN annotations.starred_at
					ELSE MIN(annotations.starred_at, excluded.starred_at) END,
				rating = MAX(annotations.rating, excluded.rating),
				play_count = MAX(annotations.play_count, excluded.play_count),
				played_at = MAX(annotations.played_at, excluded.played_at)`, args...); err != nil {
			return fmt.Errorf("carrying artist annotations: %w", err)
		}
	}
	return nil
}

// ResolveArtistID returns the id of the artist the alias id is merged into, or id.
func (s *Store) ResolveArtistID(ctx context.Context, id string) (string, error) {
	var to []string
	if err := s.db.R.SelectContext(ctx, &to, `SELECT artist_id FROM artist_aliases WHERE alias_id = ?`, id); err != nil {
		return "", err
	}
	if len(to) > 0 {
		return to[0], nil
	}
	return id, nil
}
