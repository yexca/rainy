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
// member of (by name). Each is the artist as the user sees it when it has songs the user can
// see, else only its stored id and name. Slices are never nil.
func (s *Store) ArtistMembers(ctx context.Context, artistID, userID string) (members, groups []model.ArtistMember, err error) {
	type ref struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	var memberRefs, groupRefs []ref
	if err := s.db.R.SelectContext(ctx, &memberRefs, `SELECT member_id AS id, member_name AS name FROM artist_members
		WHERE group_id = ? ORDER BY position, member_id`, artistID); err != nil {
		return nil, nil, err
	}
	if err := s.db.R.SelectContext(ctx, &groupRefs, `SELECT group_id AS id, group_name AS name FROM artist_members
		WHERE member_id = ? ORDER BY group_name COLLATE NOCASE, group_id`, artistID); err != nil {
		return nil, nil, err
	}
	ids := make([]string, 0, len(memberRefs)+len(groupRefs))
	for _, r := range append(append([]ref{}, memberRefs...), groupRefs...) {
		ids = append(ids, r.ID)
	}
	known := map[string]model.Artist{}
	for _, chunk := range chunks(dedupe(ids)) {
		var found []model.Artist
		if err := s.db.R.SelectContext(ctx, &found, artistSelect(ctx)+annotationJoin("artist", "ar.id")+
			` WHERE ar.id IN (`+placeholders(len(chunk))+`)`, append([]any{userID}, anys(chunk)...)...); err != nil {
			return nil, nil, err
		}
		for _, a := range fillArtists(found) {
			known[a.ID] = a
		}
	}
	resolve := func(refs []ref) []model.ArtistMember {
		out := make([]model.ArtistMember, 0, len(refs))
		for _, r := range refs {
			if a, ok := known[r.ID]; ok {
				out = append(out, model.ArtistMember{Artist: a, HasPage: true})
			} else {
				out = append(out, model.ArtistMember{Artist: model.Artist{ID: r.ID, Name: r.Name}})
			}
		}
		return out
	}
	return resolve(memberRefs), resolve(groupRefs), nil
}
