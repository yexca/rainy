package store_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

func memberNames(ms []model.ArtistMember) string {
	var out []string
	for _, m := range ms {
		name := m.Name
		if m.HasPage {
			name += "*"
		}
		out = append(out, name)
	}
	return strings.Join(out, ", ")
}

// A group's member list keeps its order, links the members that have songs the reader can
// see, lists the others by name, outlives a rescan of the artists and is shown from both
// sides; invalid lists are refused.
func TestArtistMembers(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, "/path/to/a"), newLibrary(t, s, "/path/to/b")
	upsert(t, s, a.ID,
		trk{path: "Group/1.mp3", title: "One", artist: "Example Group", album: "Debut"},
		trk{path: "Solo/1.mp3", title: "Two", artist: "Member B", album: "Solo"},
	)
	upsert(t, s, b.ID, trk{path: "Solo/1.mp3", title: "Three", artist: "Member A", album: "Elsewhere"})
	group := util.ArtistID("Example Group")

	if err := s.SetArtistMembers(ctx, group, "Example Group", []string{" Member A ", "", "member a", "Member B", "Member C"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	members, groups, err := s.ArtistMembers(ctx, group, "")
	if err != nil || memberNames(members) != "Member A*, Member B*, Member C" || len(groups) != 0 {
		t.Fatalf("members = %q, groups = %q, %v", memberNames(members), memberNames(groups), err)
	}
	if members[1].ID != util.ArtistID("Member B") || members[1].SongCount != 1 || members[1].CoverArt == "" || members[2].ID != util.ArtistID("Member C") {
		t.Fatalf("member b, c = %+v", members[1:])
	}

	// A reader limited to library a does not see Member A, whose songs are all in library b,
	// and a reader limited to library b does not see the group from Member A's page; a member
	// without songs anywhere is still listed by name.
	scoped := store.WithLibraryScope(ctx, []int64{a.ID})
	if members, _, err := s.ArtistMembers(scoped, group, ""); err != nil || memberNames(members) != "Member B*, Member C" {
		t.Fatalf("scoped members = %q, %v", memberNames(members), err)
	}
	if _, groups, err := s.ArtistMembers(store.WithLibraryScope(ctx, []int64{b.ID}), util.ArtistID("Member A"), ""); err != nil || len(groups) != 0 {
		t.Fatalf("scoped groups of member a = %q, %v", memberNames(groups), err)
	}
	if _, groups, err := s.ArtistMembers(ctx, util.ArtistID("member c"), ""); err != nil || memberNames(groups) != "Example Group*" {
		t.Fatalf("groups of member c = %q, %v", memberNames(groups), err)
	}

	if err := s.SetArtistMembers(ctx, group, "Example Group", []string{"Member B"}); err != nil {
		t.Fatal(err)
	}
	if members, _, _ := s.ArtistMembers(ctx, group, ""); memberNames(members) != "Member B*" {
		t.Fatalf("replaced = %q", memberNames(members))
	}

	for _, names := range [][]string{
		{"example group"},
		{strings.Repeat("x", store.MaxArtistNameLength+1)},
		manyNames(store.MaxArtistMembers + 1),
	} {
		if err := s.SetArtistMembers(ctx, group, "Example Group", names); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%d names: %v", len(names), err)
		}
	}
	if err := s.SetArtistMembers(ctx, group, "Example Group", nil); err != nil {
		t.Fatal(err)
	}
	if members, _, _ := s.ArtistMembers(ctx, group, ""); len(members) != 0 || members == nil {
		t.Fatalf("cleared = %+v", members)
	}
}

// The groups list shows every group with members by name, also one without songs, and a
// removed list is gone from it.
func TestArtistGroups(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, "/path/to/a")
	upsert(t, s, lib.ID,
		trk{path: "Group/1.mp3", title: "One", artist: "Example Group", album: "Debut"},
		trk{path: "Solo/1.mp3", title: "Two", artist: "Member B", album: "Solo"},
	)
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	if groups, err := s.ArtistGroups(ctx, ""); err != nil || groups == nil || len(groups) != 0 {
		t.Fatalf("no groups = %+v, %v", groups, err)
	}
	for name, members := range map[string][]string{
		"Example Group": {"Member B", "Member A"},
		"another band":  {"Member B"},
	} {
		if err := s.SetArtistMembers(ctx, util.ArtistID(name), name, members); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := s.ArtistGroups(ctx, "")
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups = %+v, %v", groups, err)
	}
	if g := groups[0]; g.Name != "another band" || g.HasPage || memberNames(g.Members) != "Member B*" {
		t.Fatalf("first group = %q %v %q", g.Name, g.HasPage, memberNames(g.Members))
	}
	if g := groups[1]; g.Name != "Example Group" || !g.HasPage || g.SongCount != 1 || memberNames(g.Members) != "Member B*, Member A" {
		t.Fatalf("second group = %q %v %q", g.Name, g.HasPage, memberNames(g.Members))
	}

	if err := s.DeleteArtistMembers(ctx, util.ArtistID("another band")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteArtistMembers(ctx, util.ArtistID("another band")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if groups, _ := s.ArtistGroups(ctx, ""); len(groups) != 1 || groups[0].Name != "Example Group" {
		t.Fatalf("after delete = %+v", groups)
	}
}

func manyNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "Member " + strconv.Itoa(i)
	}
	return out
}
