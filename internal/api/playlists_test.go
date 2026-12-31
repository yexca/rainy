package api

import (
	"slices"
	"strings"
	"testing"

	"rainy/internal/model"
)

func TestNativePlaylists(t *testing.T) {
	e := newNativeEnv(t)
	nativeErrorCode(t, e.do("GET", "/playlists", "", nil), 401)

	// Create.
	nativeErrorCode(t, e.do("POST", "/playlists", e.aliceTok, map[string]any{"name": "   "}), 400)
	nativeErrorCode(t, e.do("POST", "/playlists", e.aliceTok, map[string]any{"name": strings.Repeat("x", maxPlaylistNameLen+1)}), 400)
	pl := nativeJSON[model.Playlist](t, e.do("POST", "/playlists", e.aliceTok, map[string]any{
		"name": " Road trip ", "comment": "summer", "trackIds": []string{e.id("one"), "unknown", e.id("tone"), e.id("one")},
	}), 201)
	if pl.ID == "" || pl.Name != "Road trip" || pl.OwnerID != e.alice.ID || pl.OwnerName != "alice" || pl.Public ||
		pl.SongCount != 3 || pl.Duration != 363 || !strings.HasPrefix(pl.CoverArt, "pl-"+pl.ID+"_") {
		t.Fatalf("created %+v", pl)
	}
	pub := nativeJSON[model.Playlist](t, e.do("POST", "/playlists", e.aliceTok, map[string]any{"name": "Shared", "public": true}), 201)

	// Listing: own + public.
	lists := nativeJSON[[]model.Playlist](t, e.do("GET", "/playlists", e.aliceTok, nil), 200)
	if len(lists) != 2 {
		t.Fatalf("alice lists %d", len(lists))
	}
	lists = nativeJSON[[]model.Playlist](t, e.do("GET", "/playlists", e.bobTok, nil), 200)
	if len(lists) != 1 || lists[0].ID != pub.ID {
		t.Fatalf("bob lists %+v", lists)
	}

	// Detail and visibility.
	d := nativeJSON[playlistDetail](t, e.do("GET", "/playlists/"+pl.ID, e.aliceTok, nil), 200)
	if d.Readonly || !slices.Equal(nativeTrackIDs(d.Tracks), []string{e.id("one"), e.id("tone"), e.id("one")}) {
		t.Fatalf("detail %+v", nativeTrackIDs(d.Tracks))
	}
	nativeErrorCode(t, e.do("GET", "/playlists/"+pl.ID, e.bobTok, nil), 404)
	if d = nativeJSON[playlistDetail](t, e.do("GET", "/playlists/"+pl.ID, e.adminTok, nil), 200); d.Readonly {
		t.Fatal("admins may edit any playlist")
	}
	if d = nativeJSON[playlistDetail](t, e.do("GET", "/playlists/"+pub.ID, e.bobTok, nil), 200); !d.Readonly || d.Tracks == nil {
		t.Fatalf("public playlist for bob: %+v", d)
	}
	nativeErrorCode(t, e.do("GET", "/playlists/nope", e.aliceTok, nil), 404)

	// Only the owner or an admin may modify.
	nativeErrorCode(t, e.do("PUT", "/playlists/"+pub.ID, e.bobTok, map[string]any{"name": "Mine now"}), 403)
	nativeErrorCode(t, e.do("DELETE", "/playlists/"+pub.ID, e.bobTok, nil), 403)
	nativeErrorCode(t, e.do("POST", "/playlists/"+pub.ID+"/tracks", e.bobTok, map[string]any{"trackIds": []string{e.id("one")}}), 403)
	nativeErrorCode(t, e.do("PUT", "/playlists/"+pub.ID+"/tracks", e.bobTok, map[string]any{"trackIds": []string{}}), 403)
	nativeErrorCode(t, e.do("DELETE", "/playlists/"+pub.ID+"/tracks", e.bobTok, map[string]any{"positions": []int{0}}), 403)
	nativeErrorCode(t, e.do("PUT", "/playlists/"+pl.ID, e.bobTok, map[string]any{"name": "x"}), 404) // private: not revealed

	// Update (partial).
	up := nativeJSON[model.Playlist](t, e.do("PUT", "/playlists/"+pl.ID, e.aliceTok, map[string]any{"public": true}), 200)
	if up.Name != "Road trip" || up.Comment != "summer" || !up.Public || up.UpdatedAt < pl.UpdatedAt {
		t.Fatalf("updated %+v", up)
	}
	up = nativeJSON[model.Playlist](t, e.do("PUT", "/playlists/"+pl.ID, e.adminTok, map[string]any{"name": "Renamed by admin", "comment": ""}), 200)
	if up.Name != "Renamed by admin" || up.Comment != "" || up.OwnerID != e.alice.ID {
		t.Fatalf("admin update %+v", up)
	}
	nativeErrorCode(t, e.do("PUT", "/playlists/"+pl.ID, e.aliceTok, map[string]any{"name": ""}), 400)

	// Tracks: append, remove positions, replace.
	up = nativeJSON[model.Playlist](t, e.do("POST", "/playlists/"+pl.ID+"/tracks", e.aliceTok, map[string]any{"trackIds": []string{e.id("puddles")}}), 200)
	if up.SongCount != 4 {
		t.Fatalf("append %+v", up)
	}
	up = nativeJSON[model.Playlist](t, e.do("DELETE", "/playlists/"+pl.ID+"/tracks", e.aliceTok, map[string]any{"positions": []int{0, 2, 99}}), 200)
	d = nativeJSON[playlistDetail](t, e.do("GET", "/playlists/"+pl.ID, e.aliceTok, nil), 200)
	if up.SongCount != 2 || !slices.Equal(nativeTrackIDs(d.Tracks), []string{e.id("tone"), e.id("puddles")}) {
		t.Fatalf("remove: %v", nativeTrackIDs(d.Tracks))
	}
	nativeJSON[model.Playlist](t, e.do("PUT", "/playlists/"+pl.ID+"/tracks", e.aliceTok, map[string]any{"trackIds": []string{e.id("feature"), e.id("tone")}}), 200)
	d = nativeJSON[playlistDetail](t, e.do("GET", "/playlists/"+pl.ID, e.aliceTok, nil), 200)
	if !slices.Equal(nativeTrackIDs(d.Tracks), []string{e.id("feature"), e.id("tone")}) {
		t.Fatalf("replace: %v", nativeTrackIDs(d.Tracks))
	}
	up = nativeJSON[model.Playlist](t, e.do("PUT", "/playlists/"+pl.ID+"/tracks", e.aliceTok, map[string]any{"trackIds": nil}), 200)
	if up.SongCount != 0 {
		t.Fatal("clear")
	}
	nativeErrorCode(t, e.do("POST", "/playlists/nope/tracks", e.aliceTok, map[string]any{"trackIds": []string{}}), 404)

	// Delete.
	nativeExpect(t, e.do("DELETE", "/playlists/"+pub.ID, e.adminTok, nil), 204)
	nativeExpect(t, e.do("DELETE", "/playlists/"+pl.ID, e.aliceTok, nil), 204)
	nativeErrorCode(t, e.do("DELETE", "/playlists/"+pl.ID, e.aliceTok, nil), 404)
	if lists = nativeJSON[[]model.Playlist](t, e.do("GET", "/playlists", e.aliceTok, nil), 200); len(lists) != 0 || lists == nil {
		t.Fatalf("after delete %+v", lists)
	}
}

// A list sent back with the version it was read with is not written over another change, and a
// removal sent twice removes one song.
func TestNativePlaylistVersion(t *testing.T) {
	e := newNativeEnv(t)
	one, tone, feature := e.id("one"), e.id("tone"), e.id("feature")
	created := nativeJSON[model.Playlist](t, e.do("POST", "/playlists", e.aliceTok, map[string]any{"name": "Mix", "trackIds": []string{one, one, tone, one}}), 201)
	path := "/playlists/" + created.ID
	read := func() playlistDetail {
		t.Helper()
		return nativeJSON[playlistDetail](t, e.do("GET", path, e.aliceTok, nil), 200)
	}
	write := func(method, sub string, body map[string]any) string {
		t.Helper()
		p := nativeJSON[model.Playlist](t, e.do(method, path+sub, e.aliceTok, body), 200)
		if p.Version == "" || p.Version != read().Version {
			t.Fatalf("%s %s answers version %q, the playlist has %q", method, sub, p.Version, read().Version)
		}
		return p.Version
	}
	outdated := func(method string, body map[string]any) {
		t.Helper()
		before := read()
		if code := nativeErrorCode(t, e.do(method, path+"/tracks", e.aliceTok, body), 409); code != CodeOutdated {
			t.Fatalf("%s: %s", method, code)
		}
		if after := read(); after.Version != before.Version || after.UpdatedAt != before.UpdatedAt {
			t.Fatalf("a refused %s changed the playlist", method)
		}
	}
	if created.Version == "" || created.Version != read().Version {
		t.Fatalf("created with version %q, read %q", created.Version, read().Version)
	}
	if body := e.do("GET", "/playlists", e.aliceTok, nil).Body.String(); strings.Contains(body, `"version"`) {
		t.Fatalf("the list of playlists has versions: %s", body)
	}

	remove := map[string]any{"positions": []int{1}, "ifVersion": created.Version}
	removed := write("DELETE", "/tracks", remove)
	outdated("DELETE", remove)
	if got := nativeTrackIDs(read().Tracks); !slices.Equal(got, []string{one, tone, one}) {
		t.Fatalf("removed twice: %v", got)
	}
	replaced := write("PUT", "/tracks", map[string]any{"trackIds": []string{tone, one}, "ifVersion": removed})
	outdated("PUT", map[string]any{"trackIds": []string{one}, "ifVersion": removed})

	if got := write("PUT", "", map[string]any{"name": "Renamed"}); got != replaced {
		t.Fatal("renaming changes the version")
	}
	if got := write("PUT", "", map[string]any{"public": true}); got != replaced || read().Name != "Renamed" {
		t.Fatalf("sharing: version %s, name %s", got, read().Name)
	}
	// Adding ignores a version; without one, the other changes are made as well.
	write("POST", "/tracks", map[string]any{"trackIds": []string{feature}, "ifVersion": "old"})
	write("DELETE", "/tracks", map[string]any{"positions": []int{0}})
	write("PUT", "/tracks", map[string]any{"trackIds": []string{one}})
}
