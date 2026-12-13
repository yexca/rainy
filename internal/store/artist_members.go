package store

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

// Group members (artist_members, docs/architecture/contract.md §5.4): a manager lists the
// members of a group; the group's page shows them and each member's page shows the group.
// Rows key on artist ids (hashes of the names) and keep the names, so they outlive rescans
// and list members that have no songs.

// Limits of SetArtistMembers.
const (
	MaxArtistMembers    = 50
	MaxArtistNameLength = 200 // runes
)

// SetArtistMembers replaces the member list of the group (groupID, groupName) with names, in
// order: trimmed, empty names dropped, case-insensitive duplicates dropped. ErrInvalid when
// a name is the group's own, too long, or there are too many.
func (s *Store) SetArtistMembers(ctx context.Context, groupID, groupName string, names []string) error {
	type member struct{ id, name string }
	var members []member
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if utf8.RuneCountInString(n) > MaxArtistNameLength {
			return fmt.Errorf("%w: a member name is longer than %d characters", ErrInvalid, MaxArtistNameLength)
		}
		id := util.ArtistID(n)
		if id == groupID {
			return fmt.Errorf("%w: an artist cannot be a member of itself", ErrInvalid)
		}
		if !seen[id] {
			seen[id] = true
			members = append(members, member{id, n})
		}
	}
	if len(members) > MaxArtistMembers {
		return fmt.Errorf("%w: a group has at most %d members", ErrInvalid, MaxArtistMembers)
	}
	now := util.NowMs()
	return s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM artist_members WHERE group_id = ?`, groupID); err != nil {
			return err
		}
		for i, m := range members {
			if _, err := tx.ExecContext(ctx, `INSERT INTO artist_members (group_id, group_name, member_id, member_name, position, created_at)
				VALUES (?, ?, ?, ?, ?, ?)`, groupID, groupName, m.id, m.name, i, now); err != nil {
				return fmt.Errorf("adding member %q: %w", m.name, err)
			}
		}
		return nil
	})
}

// ArtistMembers returns the members of the artist (in list order) and the groups it is a
// member of (by name), also those listed under the artist's aliases. Each is the artist as the
// user sees it when it has songs the user can see, else only its stored id and name; an
// artist whose songs are all in libraries or folders the user cannot read is left out.
// Slices are never nil.
func (s *Store) ArtistMembers(ctx context.Context, artistID, userID string) (members, groups []model.ArtistMember, err error) {
	var memberRefs, groupRefs []artistRef
	if err := s.db.R.SelectContext(ctx, &memberRefs, `SELECT member_id AS id, member_name AS name FROM artist_members
		WHERE group_id IN (`+ownNames+`) ORDER BY group_id != ?, group_id, position, member_id`, artistID, artistID, artistID); err != nil {
		return nil, nil, err
	}
	if err := s.db.R.SelectContext(ctx, &groupRefs, `SELECT group_id AS id, group_name AS name FROM artist_members
		WHERE member_id IN (`+ownNames+`) ORDER BY group_name COLLATE NOCASE, group_id`, artistID, artistID); err != nil {
		return nil, nil, err
	}
	resolve, err := s.artistResolver(ctx, userID, append(append([]artistRef{}, memberRefs...), groupRefs...))
	if err != nil {
		return nil, nil, err
	}
	return resolve(memberRefs), resolve(groupRefs), nil
}

// GroupAlbums returns the albums of the groups the artist is a member of (as album artist)
// that are neither the artist's own albums nor albums it appears on (a readable track linked
// to it as artist), outside program folders, newest first. Never nil.
func (s *Store) GroupAlbums(ctx context.Context, artistID, userID string) ([]model.Album, error) {
	w := &where{}
	// The groups of the artist and of its aliases, each as the artist it may be merged into.
	groups := `SELECT COALESCE(ga.artist_id, m.group_id) FROM artist_members m LEFT JOIN artist_aliases ga ON ga.alias_id = m.group_id
		WHERE m.member_id IN (` + ownNames + `)`
	w.add(`(al.album_artist_id IN (`+groups+`)
		OR al.id IN (SELECT xt.album_id FROM track_artists xa JOIN tracks xt ON xt.id = xa.track_id
			WHERE xa.artist_id IN (`+groups+`) AND xa.role = 'album_artist' AND xt.missing = 0))`,
		artistID, artistID, artistID, artistID)
	w.add(`al.album_artist_id != ? AND al.id NOT IN (`+albumArtistAlbums("?")+`)`, artistID, artistID)
	w.add(`NOT EXISTS (SELECT 1 FROM track_artists ta JOIN `+TracksFrom(ctx)+` t ON t.id = ta.track_id
		WHERE ta.artist_id = ? AND ta.role = 'artist' AND t.album_id = al.id AND t.missing = 0)`, artistID)
	programsFilter(w, ProgramsExclude, s.albumProgram(ctx, "al"))
	var albums []model.Album
	if err := s.db.R.SelectContext(ctx, &albums, s.albumSelect(ctx)+annotationJoin("album", "al.id")+w.sql()+
		` ORDER BY al.year DESC, `+albumDate+` DESC NULLS LAST, al.sort_name, al.id`, append([]any{userID}, w.args...)...); err != nil {
		return nil, fmt.Errorf("listing group albums: %w", err)
	}
	return fillAlbums(albums), nil
}

// ArtistGroups returns every group with members, by name, each with its members in list
// order; groups and members are resolved as in ArtistMembers. Never nil.
func (s *Store) ArtistGroups(ctx context.Context, userID string) ([]model.ArtistGroup, error) {
	var rows []struct {
		GroupID    string `db:"group_id"`
		GroupName  string `db:"group_name"`
		MemberID   string `db:"member_id"`
		MemberName string `db:"member_name"`
	}
	if err := s.db.R.SelectContext(ctx, &rows, `SELECT group_id, group_name, member_id, member_name FROM artist_members
		ORDER BY group_name COLLATE NOCASE, group_id, position, member_id`); err != nil {
		return nil, err
	}
	var groupRefs []artistRef
	memberRefs := map[string][]artistRef{}
	all := make([]artistRef, 0, 2*len(rows))
	for _, r := range rows {
		if len(groupRefs) == 0 || groupRefs[len(groupRefs)-1].ID != r.GroupID {
			groupRefs = append(groupRefs, artistRef{r.GroupID, r.GroupName})
			all = append(all, artistRef{r.GroupID, r.GroupName})
		}
		memberRefs[r.GroupID] = append(memberRefs[r.GroupID], artistRef{r.MemberID, r.MemberName})
		all = append(all, artistRef{r.MemberID, r.MemberName})
	}
	resolve, err := s.artistResolver(ctx, userID, all)
	if err != nil {
		return nil, err
	}
	out := make([]model.ArtistGroup, 0, len(groupRefs))
	for _, ref := range groupRefs {
		if g := resolve([]artistRef{ref}); len(g) == 1 {
			out = append(out, model.ArtistGroup{ArtistMember: g[0], Members: resolve(memberRefs[ref.ID])})
		}
	}
	return out, nil
}

// DeleteArtistMembers removes the member list of the group groupID, whether or not the group
// still has songs. ErrNotFound when it has no members.
func (s *Store) DeleteArtistMembers(ctx context.Context, groupID string) error {
	return requireAffected(s.db.W.ExecContext(ctx, `DELETE FROM artist_members WHERE group_id = ?`, groupID))
}

// ownNames is the list of an artist id bound twice and the ids of its aliases.
const ownNames = `SELECT ? UNION SELECT alias_id FROM artist_aliases WHERE artist_id = ?`

// artistRef is an artist id with the name artist_members stores for it.
type artistRef struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

// artistResolver loads the artists of refs that have songs the user can see and returns a
// function that turns refs into members: the artist as the user sees it (an alias as the
// artist it is merged into, listed once), else only its stored id and name. For a reader
// limited to some libraries, an artist with songs only in libraries or folders it cannot
// read is left out, so its name does not leak.
func (s *Store) artistResolver(ctx context.Context, userID string, refs []artistRef) (func([]artistRef) []model.ArtistMember, error) {
	aliases, err := loadAliasMap(ctx, s.db.R)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, aliases.resolve(r.ID))
	}
	known := map[string]model.Artist{}
	hidden := map[string]bool{}
	_, scoped := LibraryScope(ctx)
	for _, chunk := range chunks(dedupe(ids)) {
		var found []model.Artist
		if err := s.db.R.SelectContext(ctx, &found, artistSelect(ctx)+annotationJoin("artist", "ar.id")+
			` WHERE ar.id IN (`+placeholders(len(chunk))+`)`, append([]any{userID}, anys(chunk)...)...); err != nil {
			return nil, err
		}
		for _, a := range fillArtists(found) {
			known[a.ID] = a
		}
		if !scoped {
			continue
		}
		var withSongs []string
		if err := s.db.R.SelectContext(ctx, &withSongs, `SELECT DISTINCT artist_id FROM track_artists
			WHERE artist_id IN (`+placeholders(len(chunk))+`)`, anys(chunk)...); err != nil {
			return nil, err
		}
		for _, id := range withSongs {
			if _, ok := known[id]; !ok {
				hidden[id] = true
			}
		}
	}
	return func(refs []artistRef) []model.ArtistMember {
		out := make([]model.ArtistMember, 0, len(refs))
		listed := map[string]bool{}
		for _, r := range refs {
			id := aliases.resolve(r.ID)
			if listed[id] {
				continue
			}
			listed[id] = true
			if a, ok := known[id]; ok {
				out = append(out, model.ArtistMember{Artist: a, HasPage: true})
			} else if !hidden[id] {
				out = append(out, model.ArtistMember{Artist: model.Artist{ID: r.ID, Name: r.Name}})
			}
		}
		return out
	}, nil
}
