package store_test

import (
	"strings"
	"testing"

	"rainy/internal/store"
	"rainy/internal/util"
)

// Tracks whose embedded pictures are identical share one cover-art id, versioned by the
// picture, so clients load an album's picture once; the id only names a live track the
// reader can see.
func TestSharedCoverArtIDs(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	other := newLibrary(t, s, t.TempDir())
	same := strings.Repeat("ab", 32)
	diff := strings.Repeat("cd", 32)
	ts := upsert(t, s, lib.ID,
		trk{path: "A/1.flac", title: "One", artist: "X", album: "A", track: 1, cover: true},
		trk{path: "A/2.flac", title: "Two", artist: "X", album: "A", track: 2, cover: true},
		trk{path: "A/3.flac", title: "Three", artist: "X", album: "A", track: 3, cover: true},
		trk{path: "A/4.flac", title: "Four", artist: "X", album: "A", track: 4, cover: true},
		trk{path: "A/5.flac", title: "Five", artist: "X", album: "A", track: 5, cover: true},
	)
	hashes := map[string]string{ts[0].ID: same, ts[1].ID: same, ts[2].ID: diff, ts[3].ID: "-", ts[4].ID: "-"}
	if err := s.SetCoverHashes(ctx, hashes); err != nil {
		t.Fatal(err)
	}
	elsewhere := upsert(t, s, other.ID, trk{path: "B/1.flac", title: "Six", artist: "Y", album: "B", track: 1, cover: true})
	if err := s.SetCoverHashes(ctx, map[string]string{elsewhere[0].ID: same}); err != nil {
		t.Fatal(err)
	}

	get := func(scope []int64, id string) string {
		t.Helper()
		c := ctx
		if scope != nil {
			c = store.WithLibraryScope(ctx, scope)
		}
		tr, err := s.GetTrack(c, id, "")
		if err != nil {
			t.Fatal(err)
		}
		return tr.CoverArt
	}
	canon := min(ts[0].ID, ts[1].ID, elsewhere[0].ID)
	want := util.CoverArtID(util.CoverKindTrack, canon, 0xabababababab)
	for _, id := range []string{ts[0].ID, ts[1].ID, elsewhere[0].ID} {
		if got := get(nil, id); got != want {
			t.Errorf("same picture: %s → %q, want %q", id, got, want)
		}
	}
	if got := get(nil, ts[2].ID); got != util.CoverArtID(util.CoverKindTrack, ts[2].ID, 0xcdcdcdcdcdcd) {
		t.Errorf("own picture: %q", got)
	}
	// An unreadable picture is never shared.
	if a, b := get(nil, ts[3].ID), get(nil, ts[4].ID); a == b || !strings.HasPrefix(a, "tr-"+ts[3].ID+"_") {
		t.Errorf("unreadable pictures: %q, %q", a, b)
	}

	// A reader limited to one library gets an id it can load.
	scoped := min(ts[0].ID, ts[1].ID)
	if got := get([]int64{lib.ID}, ts[0].ID); got != util.CoverArtID(util.CoverKindTrack, scoped, 0xabababababab) {
		t.Errorf("scoped: %q", got)
	}
	if got := get([]int64{other.ID}, elsewhere[0].ID); got != util.CoverArtID(util.CoverKindTrack, elsewhere[0].ID, 0xabababababab) {
		t.Errorf("other library: %q", got)
	}

	// A missing track no longer names the picture.
	if err := s.MarkTracksMissing(ctx, []string{canon}, true); err != nil {
		t.Fatal(err)
	}
	var rest []string
	for _, id := range []string{ts[0].ID, ts[1].ID, elsewhere[0].ID} {
		if id != canon {
			rest = append(rest, id)
		}
	}
	next := util.CoverArtID(util.CoverKindTrack, min(rest[0], rest[1]), 0xabababababab)
	for _, id := range rest {
		if got := get(nil, id); got != next {
			t.Errorf("after %s went missing: %s → %q, want %q", canon, id, got, next)
		}
	}

	// Lists carry the same ids.
	list, _ := listTracks(t, s, store.TrackQuery{IDs: rest})
	for _, tr := range list {
		if tr.CoverArt != next {
			t.Errorf("list: %s → %q", tr.ID, tr.CoverArt)
		}
	}

	// SetCoverHashes leaves updated_at alone: the hash versions the id.
	before, err := s.GetTrack(ctx, ts[2].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetCoverHashes(ctx, map[string]string{ts[2].ID: same}); err != nil {
		t.Fatal(err)
	}
	after, err := s.GetTrack(ctx, ts[2].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	joined := util.CoverArtID(util.CoverKindTrack, min(rest[0], rest[1], ts[2].ID), 0xabababababab)
	if after.UpdatedAt != before.UpdatedAt || after.CoverHash != same || after.CoverArt != joined {
		t.Errorf("SetCoverHashes: updated %d → %d, hash %q, cover %q, want %q", before.UpdatedAt, after.UpdatedAt, after.CoverHash, after.CoverArt, joined)
	}
}

// A changed picture gives the albums showing it, and their album artists, a new cover-art
// id; hashing an already indexed picture for the first time does not. A shared id's
// version finds a readable track that still has the picture.
func TestCoverHashChangeVersionsAlbums(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	red, green := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	ts := upsert(t, s, lib.ID,
		trk{path: "A/1.flac", title: "One", artist: "X", album: "A", track: 1, cover: true},
		trk{path: "A/2.flac", title: "Two", artist: "X", album: "A", track: 2, cover: true},
	)
	versions := func() (int64, int64) {
		t.Helper()
		tr, err := s.GetTrack(ctx, ts[0].ID, "")
		if err != nil {
			t.Fatal(err)
		}
		al, err := s.GetAlbum(ctx, tr.AlbumID, "")
		if err != nil {
			t.Fatal(err)
		}
		ar, err := s.GetArtist(ctx, al.AlbumArtistID, "")
		if err != nil {
			t.Fatal(err)
		}
		return al.UpdatedAt, ar.UpdatedAt
	}
	al0, ar0 := versions()
	if err := s.SetCoverHashes(ctx, map[string]string{ts[0].ID: red, ts[1].ID: red}); err != nil {
		t.Fatal(err)
	}
	if al, ar := versions(); al != al0 || ar != ar0 {
		t.Errorf("first hash bumped versions: album %d → %d, artist %d → %d", al0, al, ar0, ar)
	}
	if err := s.SetCoverHashes(ctx, map[string]string{ts[0].ID: green}); err != nil {
		t.Fatal(err)
	}
	if al, ar := versions(); al <= al0 || ar <= ar0 {
		t.Errorf("changed picture kept versions: album %d → %d, artist %d → %d", al0, al, ar0, ar)
	}

	if id, err := s.TrackIDByCoverVersion(ctx, 0xabababababab); err != nil || id != ts[1].ID {
		t.Errorf("red version: %q, %v", id, err)
	}
	if _, err := s.TrackIDByCoverVersion(store.WithLibraryScope(ctx, []int64{lib.ID + 1}), 0xabababababab); err != store.ErrNotFound {
		t.Errorf("unreadable track found: %v", err)
	}
	if _, err := s.TrackIDByCoverVersion(ctx, 0x123456789abc); err != store.ErrNotFound {
		t.Errorf("unknown version: %v", err)
	}
}
