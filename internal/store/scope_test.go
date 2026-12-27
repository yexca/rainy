package store_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

// Library access is stored per user and normalised: managers are never restricted, and
// deleting a library drops it from every grant.
func TestUserLibraryAccess(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, "/path/to/a"), newLibrary(t, s, "/path/to/b")

	u := &model.User{Username: "listener", PasswordEnc: "synthetic", RestrictLibraries: true, LibraryIDs: []int64{b.ID, a.ID, b.ID}}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUser(ctx, u.ID)
	if err != nil || !got.RestrictLibraries || !slices.Equal(got.LibraryIDs, []int64{a.ID, b.ID}) {
		t.Fatalf("created = %+v, %v", got, err)
	}
	open := &model.User{Username: "open", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, open); err != nil {
		t.Fatal(err)
	}
	users, err := s.ListUsers(ctx)
	if err != nil || len(users) != 2 || !slices.Equal(users[0].LibraryIDs, []int64{a.ID, b.ID}) ||
		users[1].RestrictLibraries || users[1].LibraryIDs == nil || len(users[1].LibraryIDs) != 0 {
		t.Fatalf("list = %+v, %v", users, err)
	}

	got.LibraryIDs = []int64{a.ID, 9999}
	if err := s.UpdateUser(ctx, got); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("unknown library: %v", err)
	}
	got.LibraryIDs = []int64{b.ID}
	got.CanManage = true
	if err := s.UpdateUser(ctx, got); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetUser(ctx, u.ID); got.RestrictLibraries || len(got.LibraryIDs) != 0 {
		t.Errorf("manager = %+v", got)
	}

	got.CanManage, got.RestrictLibraries, got.LibraryIDs = false, true, []int64{a.ID, b.ID}
	if err := s.UpdateUser(ctx, got); err != nil {
		t.Fatal(err)
	}
	purgeLibrary(t, s, a.ID)
	if got, _ = s.GetUser(ctx, u.ID); !got.RestrictLibraries || !slices.Equal(got.LibraryIDs, []int64{b.ID}) {
		t.Errorf("after purging a library = %+v", got)
	}
}

// A scoped context reads only its libraries; an unscoped one reads all of them.
func TestLibraryScopeReads(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, "/path/to/a"), newLibrary(t, s, "/path/to/b")
	ta := upsert(t, s, a.ID, trk{path: "x/1.mp3", title: "Here", artist: "Both", album: "Near", genre: "Folk"})[0]
	tb := upsert(t, s, b.ID, trk{path: "y/1.mp3", title: "There", artist: "Both", album: "Far", genre: "Noise"})[0]
	if err := s.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	scoped := store.WithLibraryScope(ctx, []int64{a.ID})
	if _, restricted := store.LibraryScope(ctx); restricted || !store.CanReadLibrary(scoped, a.ID) || store.CanReadLibrary(scoped, b.ID) {
		t.Fatal("scope reporting")
	}

	if libs, err := s.ListLibraries(scoped); err != nil || len(libs) != 1 || libs[0].ID != a.ID {
		t.Errorf("libraries = %+v, %v", libs, err)
	}
	if _, err := s.GetLibrary(scoped, b.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("other library: %v", err)
	}
	if _, err := s.GetTrack(scoped, tb.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("other track: %v", err)
	}
	if ts, err := s.GetTracks(scoped, []string{tb.ID, ta.ID}, ""); err != nil || len(ts) != 1 || ts[0].ID != ta.ID {
		t.Errorf("tracks = %+v, %v", ts, err)
	}
	if _, err := s.GetAlbum(scoped, tb.AlbumID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("other album: %v", err)
	}
	ar, err := s.GetArtist(scoped, ta.ArtistID, "")
	if err != nil || ar.AlbumCount != 1 || ar.SongCount != 1 {
		t.Errorf("artist in scope = %+v, %v", ar, err)
	}
	if ar, err = s.GetArtist(ctx, ta.ArtistID, ""); err != nil || ar.AlbumCount != 2 || ar.SongCount != 2 {
		t.Errorf("artist unscoped = %+v, %v", ar, err)
	}
	if gs, err := s.ListGenres(scoped); err != nil || len(gs) != 1 || gs[0].Name != "Folk" {
		t.Errorf("genres = %+v, %v", gs, err)
	}

	none := store.WithLibraryScope(ctx, nil)
	if _, n, err := s.ListTracks(none, store.TrackQuery{}); err != nil || n != 0 {
		t.Errorf("no library: %d tracks, %v", n, err)
	}

	// A play of a track outside the scope cannot be recorded; an earlier one keeps its
	// snapshot and carries no track.
	u := &model.User{Username: "listener", PasswordEnc: "synthetic"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPlay(scoped, u.ID, tb.ID, 1000, "web", ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("recording a play outside the scope: %v", err)
	}
	if err := s.RecordPlay(ctx, u.ID, tb.ID, 1000, "web", ""); err != nil {
		t.Fatal(err)
	}
	plays, _, err := s.ListPlays(scoped, u.ID, 0, 0, 0, 10)
	if err != nil || len(plays) != 1 || plays[0].Track != nil || plays[0].Title != "There" {
		t.Errorf("plays = %+v, %v", plays, err)
	}
}

// Folder grants are stored cleaned and without redundant entries, invalid ones are
// rejected, and deleting a library drops its folders.
func TestUserFolderAccess(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, "/path/to/a"), newLibrary(t, s, "/path/to/b")
	u := &model.User{Username: "listener", PasswordEnc: "synthetic", RestrictLibraries: true,
		LibraryIDs: []int64{b.ID},
		LibraryFolders: []model.LibraryFolder{
			{LibraryID: a.ID, Path: "/Artist One/"}, {LibraryID: a.ID, Path: `Artist One\Album`}, // nested
			{LibraryID: b.ID, Path: "Anything"}, // the whole library is granted
			{LibraryID: a.ID, Path: "Artist Two"}, {LibraryID: a.ID, Path: "Artist Two"},
		}}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	want := []model.LibraryFolder{{LibraryID: a.ID, Path: "Artist One"}, {LibraryID: a.ID, Path: "Artist Two"}}
	got, err := s.GetUser(ctx, u.ID)
	if err != nil || !slices.Equal(got.LibraryIDs, []int64{b.ID}) || !slices.Equal(got.LibraryFolders, want) {
		t.Fatalf("created = %+v, %v", got, err)
	}
	if !slices.Equal(got.ReadableLibraries(), []int64{a.ID, b.ID}) {
		t.Errorf("readable = %v", got.ReadableLibraries())
	}
	for _, bad := range []model.LibraryFolder{{LibraryID: a.ID, Path: "x/../y"}, {LibraryID: a.ID, Path: "/"}, {LibraryID: 9999, Path: "x"}} {
		got.LibraryFolders = []model.LibraryFolder{bad}
		if err := s.UpdateUser(ctx, got); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("folder %+v: %v", bad, err)
		}
	}
	got.RestrictLibraries = false
	got.LibraryFolders = want
	if err := s.UpdateUser(ctx, got); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetUser(ctx, u.ID); len(got.LibraryFolders) != 0 || len(got.LibraryIDs) != 0 {
		t.Errorf("unrestricted user keeps grants: %+v", got)
	}
	got.RestrictLibraries, got.LibraryIDs, got.LibraryFolders = true, nil, want
	if err := s.UpdateUser(ctx, got); err != nil {
		t.Fatal(err)
	}
	purgeLibrary(t, s, a.ID)
	if got, _ = s.GetUser(ctx, u.ID); !got.RestrictLibraries || len(got.LibraryFolders) != 0 {
		t.Errorf("after purging the library = %+v", got)
	}
}

// A user's own profile save writes only the name and email, so one based on a read taken
// before an administrator changed the user's roles and access does not restore them.
func TestUserProfileKeepsAccess(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, "/path/to/a"), newLibrary(t, s, "/path/to/b")
	u := &model.User{Username: "manager-b", PasswordEnc: "synthetic", DisplayName: "B", Email: "b@example.com",
		CanManage: true, CanDownload: true}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	stale, err := s.GetUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}

	// The administrator demotes B to a listener without downloads, limited to library a and
	// one folder of b.
	admin, _ := s.GetUser(ctx, u.ID)
	admin.CanManage, admin.CanDownload, admin.RestrictLibraries = false, false, true
	admin.LibraryIDs = []int64{a.ID}
	admin.LibraryFolders = []model.LibraryFolder{{LibraryID: b.ID, Path: "Artist One"}}
	if err := s.UpdateUser(ctx, admin); err != nil {
		t.Fatal(err)
	}

	name := stale.DisplayName + " (new)"
	if err := s.SetUserProfile(ctx, stale.ID, &name, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.DisplayName != name || got.Email != "b@example.com" || got.Username != "manager-b" {
		t.Errorf("profile = %q %q %q", got.DisplayName, got.Email, got.Username)
	}
	if got.IsAdmin || got.CanManage || got.CanDownload || !got.RestrictLibraries ||
		!slices.Equal(got.LibraryIDs, []int64{a.ID}) ||
		!slices.Equal(got.LibraryFolders, []model.LibraryFolder{{LibraryID: b.ID, Path: "Artist One"}}) {
		t.Errorf("profile save restored access: %+v", got)
	}

	empty := ""
	if err := s.SetUserProfile(ctx, u.ID, nil, &empty); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetUser(ctx, u.ID); got.DisplayName != name || got.Email != "" {
		t.Errorf("clearing the email = %q %q", got.DisplayName, got.Email)
	}
	if err := s.SetUserProfile(ctx, "missing", &name, nil); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}

// A folder scope reads the folder and everything below it, never a sibling whose name
// starts the same or the same folder of another library; it combines with whole libraries.
func TestLibraryFolderScopeReads(t *testing.T) {
	s := newStore(t)
	a, b := newLibrary(t, s, "/path/to/a"), newLibrary(t, s, "/path/to/b")
	in := upsert(t, s, a.ID,
		trk{path: "Artist/Album/1.mp3", title: "In", artist: "Artist", album: "Album"},
		trk{path: "Artist/Album/CD2/2.mp3", title: "Deeper", artist: "Artist", album: "Album"},
	)
	upsert(t, s, a.ID,
		trk{path: "Artist B/X/1.mp3", title: "Sibling", artist: "Artist B", album: "X"},
		trk{path: "Artists/1.mp3", title: "Prefix", artist: "Artists", album: "Y"},
		trk{path: "Root.mp3", title: "Root", artist: "Rooted", album: "Z"},
		trk{path: "O'Brien/1.mp3", title: "Quoted", artist: "O'Brien", album: "Q"},
	)
	other := upsert(t, s, b.ID, trk{path: "Artist/1.mp3", title: "Elsewhere", artist: "Far", album: "Away"})[0]

	scoped := store.WithLibraryScope(ctx, nil, model.LibraryFolder{LibraryID: a.ID, Path: "Artist"})
	if ids, restricted := store.LibraryScope(scoped); !restricted || !slices.Equal(ids, []int64{a.ID}) {
		t.Errorf("scope = %v %v", ids, restricted)
	}
	ts, n, err := s.ListTracks(scoped, store.TrackQuery{Sort: "title"})
	if err != nil || n != 2 || ts[0].ID != in[1].ID || ts[1].ID != in[0].ID {
		t.Errorf("tracks = %d %+v, %v", n, ts, err)
	}
	if libs, err := s.ListLibraries(scoped); err != nil || len(libs) != 1 || libs[0].ID != a.ID {
		t.Errorf("libraries = %+v, %v", libs, err)
	}
	if _, err := s.GetTrack(scoped, other.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("same folder of another library: %v", err)
	}
	if artists, n, err := s.ListArtists(scoped, store.ArtistQuery{}); err != nil || n != 1 || artists[0].Name != "Artist" || artists[0].SongCount != 2 {
		t.Errorf("artists = %d %+v, %v", n, artists, err)
	}
	if res, err := s.Search(scoped, store.SearchQuery{Q: "sibling", TrackLimit: 10, AlbumLimit: 10, ArtistLimit: 10}); err != nil ||
		len(res.Tracks)+len(res.Albums)+len(res.Artists) != 0 {
		t.Errorf("search outside the folder = %+v, %v", res, err)
	}

	quoted := store.WithLibraryScope(ctx, nil, model.LibraryFolder{LibraryID: a.ID, Path: "O'Brien"})
	if ts, n, err := s.ListTracks(quoted, store.TrackQuery{}); err != nil || n != 1 || ts[0].Title != "Quoted" {
		t.Errorf("quoted folder = %d %+v, %v", n, ts, err)
	}

	mixed := store.WithLibraryScope(ctx, []int64{b.ID}, model.LibraryFolder{LibraryID: a.ID, Path: "Artist/Album/CD2"})
	if ts, n, err := s.ListTracks(mixed, store.TrackQuery{Sort: "title"}); err != nil || n != 2 ||
		ts[0].Title != "Deeper" || ts[1].Title != "Elsewhere" {
		t.Errorf("mixed = %d %+v, %v", n, ts, err)
	}
}

// A listener may hold as many folders as the admin API accepts (1000): every scoped read
// still works and still sees only the granted folders (including nested subfolders and
// paths containing SQL quotes, while excluding similarly-prefixed siblings).
func TestLibraryFolderScopeManyFolders(t *testing.T) {
	s := newStore(t)
	a := newLibrary(t, s, "/path/to/a")
	upsert(t, s, a.ID,
		trk{path: "F0500/1.mp3", title: "Granted", artist: "In", album: "Kept"},
		trk{path: "F0500/Sub/2.mp3", title: "Nested", artist: "In", album: "Kept"},
		trk{path: "O'Hara/3.mp3", title: "Quoted", artist: "In", album: "Kept"},
		trk{path: "F0500x/4.mp3", title: "Sibling", artist: "Out", album: "Away"},
		trk{path: "F0500 Extra/5.mp3", title: "SiblingSpace", artist: "Out", album: "Away"},
		trk{path: "Other/6.mp3", title: "Hidden", artist: "Out", album: "Away"},
	)
	folders := make([]model.LibraryFolder, 1000)
	for i := range folders {
		folders[i] = model.LibraryFolder{LibraryID: a.ID, Path: fmt.Sprintf("F%04d", i)}
	}
	folders[999] = model.LibraryFolder{LibraryID: a.ID, Path: "O'Hara"}
	scoped := store.WithLibraryScope(ctx, nil, folders...)
	if ts, n, err := s.ListTracks(scoped, store.TrackQuery{Sort: "title"}); err != nil || n != 3 ||
		ts[0].Title != "Granted" || ts[1].Title != "Nested" || ts[2].Title != "Quoted" {
		t.Errorf("tracks = %d %+v, %v", n, ts, err)
	}
	if albums, n, err := s.ListAlbums(scoped, store.AlbumQuery{}); err != nil || n != 1 || albums[0].Name != "Kept" {
		t.Errorf("albums = %d %+v, %v", n, albums, err)
	}
	if artists, n, err := s.ListArtists(scoped, store.ArtistQuery{}); err != nil || n != 1 || artists[0].Name != "In" {
		t.Errorf("artists = %d %+v, %v", n, artists, err)
	}
	if res, err := s.Search(scoped, store.SearchQuery{Q: "hidden", TrackLimit: 10, AlbumLimit: 10, ArtistLimit: 10}); err != nil ||
		len(res.Tracks)+len(res.Albums)+len(res.Artists) != 0 {
		t.Errorf("search = %+v, %v", res, err)
	}
}

// The genre filter of an album list only looks at readable tracks: an album split between
// a granted and a hidden folder does not match the genre of its hidden track.
func TestLibraryFolderScopeAlbumGenre(t *testing.T) {
	s := newStore(t)
	a := newLibrary(t, s, "/path/to/a")
	upsert(t, s, a.ID,
		trk{path: "Shown/1.mp3", title: "Shown", artist: "Band", album: "Split", genre: "Rock"},
		trk{path: "Hidden/2.mp3", title: "Hidden", artist: "Band", album: "Split", genre: "Jazz"},
	)
	scoped := store.WithLibraryScope(ctx, nil, model.LibraryFolder{LibraryID: a.ID, Path: "Shown"})
	if albums, n, err := s.ListAlbums(scoped, store.AlbumQuery{Genre: "Rock"}); err != nil || n != 1 || albums[0].Name != "Split" {
		t.Errorf("rock = %d %+v, %v", n, albums, err)
	}
	if albums, n, err := s.ListAlbums(scoped, store.AlbumQuery{Genre: "Jazz"}); err != nil || n != 0 {
		t.Errorf("jazz = %d %+v, %v", n, albums, err)
	}
	if _, n, err := s.ListAlbums(ctx, store.AlbumQuery{Genre: "Jazz"}); err != nil || n != 1 {
		t.Errorf("unscoped jazz = %d, %v", n, err)
	}
}
