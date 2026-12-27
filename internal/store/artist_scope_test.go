package store_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// Every artist read of a restricted user returns what a plain walk over the readable present
// tracks gives, for each shape of grant: who is listed, the totals, both counts, every sort
// and filter, the pages, the index letters, search and single artists.
func TestArtistScopeMatchesReadableTracks(t *testing.T) {
	s := newStore(t)
	f := newArtistScopeFixture(t, s)

	many := []model.LibraryFolder{{LibraryID: f.a, Path: "Artist 3"}, {LibraryID: f.a, Path: "Artist 7/Album 0"}, {LibraryID: f.a, Path: "O'Artist"}}
	for i := range 40 {
		many = append(many, model.LibraryFolder{LibraryID: f.a, Path: fmt.Sprintf("Unused %d", i)})
	}
	folder := func(lib int64, path string) model.LibraryFolder {
		return model.LibraryFolder{LibraryID: lib, Path: path}
	}
	for _, sc := range []struct {
		name string
		ctx  context.Context
	}{
		{"every library", store.WithLibraryScope(ctx, []int64{f.a, f.b, f.removed})},
		{"large library", store.WithLibraryScope(ctx, []int64{f.a})},
		{"small library", store.WithLibraryScope(ctx, []int64{f.b})},
		{"removed library", store.WithLibraryScope(ctx, []int64{f.removed})},
		{"unknown library", store.WithLibraryScope(ctx, []int64{9999})},
		{"one folder", store.WithLibraryScope(ctx, nil, folder(f.a, "Artist 1"))},
		{"folders", store.WithLibraryScope(ctx, nil, folder(f.a, "Artist 1/Album 0"), folder(f.a, "Artist 4"), folder(f.b, "Artist 1"))},
		{"many folders", store.WithLibraryScope(ctx, nil, many...)},
		{"library and folder", store.WithLibraryScope(ctx, []int64{f.b}, folder(f.a, "Artist 2"))},
		{"library and many folders", store.WithLibraryScope(ctx, []int64{f.b}, many...)},
		{"nothing", store.WithLibraryScope(ctx, nil)},
	} {
		t.Run(sc.name, func(t *testing.T) { f.check(t, s, sc.ctx) })
	}
}

type artistScopeFixture struct {
	a, b, removed int64
	userID        string
	tracks        []model.Track           // every indexed track, Missing set
	artists       map[string]model.Artist // as an unrestricted reader sees them
	shuffled      []string                // artist ids in the order of seed 7
	alias         string                  // id of a name merged into the artist aliasOf
	aliasOf       string
	programs      context.Context // a scope covering the program folders
}

func newArtistScopeFixture(t *testing.T, s *store.Store) *artistScopeFixture {
	t.Helper()
	f := &artistScopeFixture{
		a: newLibrary(t, s, "/path/to/a").ID, b: newLibrary(t, s, "/path/to/b").ID, removed: newLibrary(t, s, "/path/to/c").ID,
		artists: map[string]model.Artist{},
	}
	add := func(lib int64, dir, artist, albumArtist, album string) *model.Track {
		n := len(f.tracks)
		x := trk{path: fmt.Sprintf("%s/%03d.mp3", dir, n), title: fmt.Sprintf("Song %d", n), artist: artist, albumArtist: albumArtist,
			album: album, created: int64(1000 + n*37%50)}
		f.tracks = append(f.tracks, x.build(lib))
		return &f.tracks[n]
	}
	for i := range 12 {
		artist := fmt.Sprintf("Artist %d", i)
		if i%4 == 3 {
			artist = fmt.Sprintf("%c Artist %d", 'B'+i, i) // other index letters
		}
		for al := range 1 + i%3 {
			dir, album := fmt.Sprintf("Artist %d/Album %d", i, al), fmt.Sprintf("Album %d", al)
			for range 1 + (i+al)%3 {
				add(f.a, dir, artist, "", album)
			}
			add(f.a, dir+"/CD2", fmt.Sprintf("Guest %d", i%5), artist, album)
		}
	}
	// The same artists and albums in another library, the same folder names in both.
	for i := range 4 {
		add(f.b, fmt.Sprintf("Artist %d", i), fmt.Sprintf("Artist %d", i), "", "Album 0")
		add(f.b, fmt.Sprintf("Artist %d", i), fmt.Sprintf("Artist %d", i), "", "Elsewhere")
	}
	add(f.b, "Only", "Only B", "", "Album B")
	add(f.a, "Artist 1x", "Sibling", "", "Prefix")
	add(f.a, "Artist 3x/Album 0", "Sibling", "", "Prefix")
	add(f.a, "Artist 7/Album 0 Live", "Sibling", "", "Prefix")
	add(f.a, "O'Artist", "O'Artist", "", "Quoted")
	add(f.a, "99", "99 Artist", "", "Digits")
	add(f.a, "Shows/One", "Host", "", "Show")
	add(f.a, "Shows/One", "Guest 1", "Host", "Show")
	add(f.removed, "Artist 0", "Artist 0", "", "Gone")
	add(f.removed, "Gone", "Gone", "", "Gone")
	// Several artists on one track, one of them its artist and album artist at once.
	duo := add(f.a, "Artist 4/Duo", "Artist 4", "", "Duo")
	duo.Artists = []model.ArtistRef{{ID: util.ArtistID("Artist 4"), Name: "Artist 4"}, {ID: util.ArtistID("Guest 9"), Name: "Guest 9"}}
	duo.AlbumArtists = []model.ArtistRef{{ID: util.ArtistID("Artist 4"), Name: "Artist 4"}, {ID: util.ArtistID("Artist 5"), Name: "Artist 5"}}
	// An artist merged into another: its tracks link to that one.
	f.alias, f.aliasOf = util.ArtistID("Guest 3"), util.ArtistID("Artist 10")
	missing := []string{add(f.a, "Artist 1/Album 0", "Lost", "", "Lost").ID, add(f.a, "Artist 4", "Artist 4", "", "Lost").ID}

	if err := s.UpsertTracks(ctx, f.tracks); err != nil {
		t.Fatal(err)
	}
	if err := s.SetArtistAliases(ctx, f.aliasOf, "Artist 10", []string{"Guest 3"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProgramFolder(ctx, f.a, "Shows"); err != nil {
		t.Fatal(err)
	}
	f.programs = store.WithLibraryScope(ctx, nil, model.LibraryFolder{LibraryID: f.a, Path: "Shows"})
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}

	u := &model.User{Username: "listener", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	f.userID = u.ID
	for i, name := range []string{"Artist 1", "Artist 2", "Guest 1", "Only B", "Artist 0"} {
		if err := s.SetStarred(ctx, u.ID, "artist", []string{util.ArtistID(name)}, true); err != nil {
			t.Fatal(err)
		}
		if err := s.SetRating(ctx, u.ID, "artist", util.ArtistID(name), 1+i%3); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < len(f.tracks); i += 5 {
		if err := s.RecordPlay(ctx, u.ID, f.tracks[i].ID, int64(1_000_000+i), "web", ""); err != nil {
			t.Fatal(err)
		}
	}

	// Tracks go missing without an aggregate refresh: the artists table still lists artists
	// that have no present track left, which a restricted reader must not see.
	if err := s.MarkTracksMissing(ctx, missing, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveLibrary(ctx, f.removed); err != nil {
		t.Fatal(err)
	}
	for i := range f.tracks {
		tr := &f.tracks[i]
		tr.Missing = tr.LibraryID == f.removed || slices.Contains(missing, tr.ID)
	}

	list, _, err := s.ListArtists(ctx, store.ArtistQuery{UserID: u.ID, Sort: "random", Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		f.artists[a.ID] = a
		f.shuffled = append(f.shuffled, a.ID)
	}
	return f
}

// want returns the artists c may read that match q, in q's order, ignoring its paging.
func (f *artistScopeFixture) want(c context.Context, q store.ArtistQuery) []model.Artist {
	type sums struct {
		songs, albums               map[string]bool
		inLibrary, music, ownsMusic bool
	}
	byArtist := map[string]*sums{}
	for i := range f.tracks {
		tr := &f.tracks[i]
		if tr.Missing || !store.CanReadPath(c, tr.LibraryID, tr.Path) {
			continue
		}
		link := func(refs []model.ArtistRef, first string, own bool) {
			if len(refs) == 0 {
				refs = []model.ArtistRef{{ID: first}}
			}
			for _, r := range refs {
				if r.ID == f.alias {
					r.ID = f.aliasOf
				}
				g := byArtist[r.ID]
				if g == nil {
					g = &sums{songs: map[string]bool{}, albums: map[string]bool{}}
					byArtist[r.ID] = g
				}
				g.songs[tr.ID] = true
				g.inLibrary = g.inLibrary || tr.LibraryID == q.LibraryID
				music := !store.CanReadPath(f.programs, tr.LibraryID, tr.Path)
				g.music = g.music || music
				if own {
					g.albums[tr.AlbumID] = true
					g.ownsMusic = g.ownsMusic || music
				}
			}
		}
		link(tr.Artists, tr.ArtistID, false)
		link(tr.AlbumArtists, tr.AlbumArtistID, true)
	}
	out := []model.Artist{}
	for id, g := range byArtist {
		a := f.artists[id]
		a.SongCount, a.AlbumCount = len(g.songs), len(g.albums)
		if q.LibraryID > 0 && !g.inLibrary || q.AlbumArtistsOnly && a.AlbumCount == 0 || q.Starred && !a.Starred ||
			q.ExcludePrograms && (!g.music || q.AlbumArtistsOnly && !g.ownsMusic) ||
			!strings.Contains(a.SearchText, q.Q) {
			continue
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(x, y model.Artist) int { return f.compare(q, x, y) })
	return out
}

// compare orders two artists as the q.Sort of ListArtists documents it, ties by id.
func (f *artistScopeFixture) compare(q store.ArtistQuery, x, y model.Artist) int {
	bySort := cmp.Compare(x.SortName, y.SortName)
	var c int
	desc := true // the natural direction of every sort but the name
	switch q.Sort {
	case "albumCount":
		c = cmp.Compare(x.AlbumCount, y.AlbumCount)
	case "songCount":
		c = cmp.Compare(x.SongCount, y.SongCount)
	case "played":
		c, bySort = cmp.Compare(x.PlayedAt, y.PlayedAt), 0
	case "frequent":
		c = cmp.Compare(x.PlayCount, y.PlayCount)
	case "recent":
		c, bySort = cmp.Compare(x.CreatedAt, y.CreatedAt), 0
	case "starred":
		if x.StarredAt == nil || y.StarredAt == nil { // never starred: last in both directions
			return cmp.Or(cmp.Compare(b2i(x.StarredAt == nil), b2i(y.StarredAt == nil)), cmp.Compare(x.ID, y.ID))
		}
		c, bySort = cmp.Compare(*x.StarredAt, *y.StarredAt), 0
	case "rating":
		c = cmp.Compare(x.Rating, y.Rating)
	case "random":
		return cmp.Compare(slices.Index(f.shuffled, x.ID), slices.Index(f.shuffled, y.ID))
	default:
		// "#" sorts before the letters; the sort name follows the letter in its direction.
		c, bySort, desc = cmp.Or(cmp.Compare(x.IndexKey, y.IndexKey), bySort), 0, false
	}
	if q.Order != "" {
		desc = q.Order == "desc"
	}
	if desc {
		c = -c
	}
	return cmp.Or(c, bySort, cmp.Compare(x.ID, y.ID))
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (f *artistScopeFixture) check(t *testing.T, s *store.Store, c context.Context) {
	names := func(as []model.Artist) []string {
		return ids(as, func(a model.Artist) string { return fmt.Sprintf("%s (%d, %d)", a.Name, a.AlbumCount, a.SongCount) })
	}
	var queries []store.ArtistQuery
	for _, sort := range []string{"", "name", "albumCount", "songCount", "played", "frequent", "recent", "starred", "rating", "random"} {
		for _, order := range []string{"", "asc", "desc"} {
			queries = append(queries, store.ArtistQuery{Sort: sort, Order: order}, store.ArtistQuery{Sort: sort, Order: order, AlbumArtistsOnly: true})
		}
	}
	for _, sort := range []string{"name", "songCount"} {
		for _, q := range []store.ArtistQuery{
			{ExcludePrograms: true}, {LibraryID: f.a}, {LibraryID: f.b}, {LibraryID: f.removed}, {Starred: true}, {Q: "guest"}, {Q: "nothing matches"},
		} {
			q.Sort = sort
			queries = append(queries, q)
			q.AlbumArtistsOnly = true
			queries = append(queries, q)
		}
	}
	for _, q := range queries {
		q.UserID, q.Seed = f.userID, 7
		want := f.want(c, q)
		got, total, err := s.ListArtists(c, q)
		if err != nil {
			t.Fatalf("%+v: %v", q, err)
		}
		if total != len(want) || !reflect.DeepEqual(got, want) {
			t.Errorf("%+v: total %d\n got %q\nwant %q", q, total, names(got), names(want))
			continue
		}
		var paged []model.Artist
		q.Limit = 4
		for ; q.Offset <= len(want); q.Offset += q.Limit {
			page, total, err := s.ListArtists(c, q)
			if err != nil || total != len(want) || len(page) > q.Limit {
				t.Fatalf("page %+v: %d of %d, %v", q, len(page), total, err)
			}
			paged = append(paged, page...)
		}
		if len(paged) != len(want) || len(want) > 0 && !reflect.DeepEqual(paged, want) {
			t.Errorf("pages of %+v\n got %q\nwant %q", q, names(paged), names(want))
		}

		if q.Sort != "name" {
			continue
		}
		letters := []model.ArtistLetter{}
		for i, a := range want {
			if len(letters) == 0 || letters[len(letters)-1].Key != a.IndexKey {
				letters = append(letters, model.ArtistLetter{Key: a.IndexKey, Offset: i})
			}
			letters[len(letters)-1].Count++
		}
		if got, err := s.ArtistIndex(c, q); err != nil || !reflect.DeepEqual(got, letters) {
			t.Errorf("index %+v = %+v, %v; want %+v", q, got, err, letters)
		}
	}

	for _, sq := range []store.SearchQuery{{}, {Q: "guest"}, {Q: "artist", LibraryID: f.a}, {LibraryID: f.b}} {
		sq.UserID = f.userID
		want := f.want(c, store.ArtistQuery{Q: sq.Q, LibraryID: sq.LibraryID})
		slices.SortFunc(want, func(x, y model.Artist) int {
			return cmp.Or(cmp.Compare(x.SortName, y.SortName), cmp.Compare(x.ID, y.ID))
		})
		got := []model.Artist{}
		sq.ArtistLimit = 5
		for ; sq.ArtistOffset <= len(want); sq.ArtistOffset += sq.ArtistLimit {
			res, err := s.Search(c, sq)
			if err != nil || len(res.Artists) > sq.ArtistLimit {
				t.Fatalf("search %+v: %v", sq, err)
			}
			got = append(got, res.Artists...)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("search %+v\n got %q\nwant %q", sq, names(got), names(want))
		}
	}

	readable := map[string]model.Artist{}
	for _, a := range f.want(c, store.ArtistQuery{}) {
		readable[a.ID] = a
	}
	for id, a := range f.artists {
		got, err := s.GetArtist(c, id, f.userID)
		if want, ok := readable[id]; ok {
			if err != nil || !reflect.DeepEqual(*got, want) {
				t.Errorf("artist %q = %+v, %v; want %+v", a.Name, got, err, want)
			}
		} else if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("unreadable artist %q = %+v, %v", a.Name, got, err)
		}
	}
}
