package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"rainy/internal/manage"
	"rainy/internal/scanner"
	"rainy/internal/store"
)

// Relinking a missing track through the API: managers and admins only, the documented
// status codes, and the missing track keeps its id and star.
func TestManageRelink(t *testing.T) {
	e := newMgEnv(t)
	ctx := context.Background()
	for _, dir := range []string{"Old", "New"} {
		if err := os.MkdirAll(filepath.Join(e.music, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(e.music, dir, "Song.wav"), mgWAV(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e.waitScan()
	if err := e.app.Scanner.Run(ctx, scanner.Options{}); err != nil {
		t.Fatal(err)
	}
	old, err := e.app.Store.GetTrackByPath(ctx, 1, "Old/Song.wav")
	if err != nil {
		t.Fatal(err)
	}
	live, err := e.app.Store.GetTrackByPath(ctx, 1, "New/Song.wav")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.app.Store.SetStarred(ctx, e.listener.ID, "track", []string{old.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(e.music, "Old")); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Scanner.Run(ctx, scanner.Options{}); err != nil {
		t.Fatal(err)
	}

	mgDecode[manage.IssueReport](t, e.do("POST", "/manage/issues/check", e.mgrTok, nil), 200)
	issues := mgDecode[struct{ Items []manage.Issue }](t, e.do("GET", "/manage/issues?type=missing_files", e.mgrTok, nil), 200)
	if len(issues.Items) != 1 || issues.Items[0].Tracks[0].ID != old.ID || !issues.Items[0].HasUserData {
		t.Fatalf("missing files = %+v", issues.Items)
	}
	cands := "/manage/tracks/" + old.ID + "/relink-candidates"
	relink := "/manage/tracks/" + old.ID + "/relink"
	if rec := e.do("GET", cands, e.userTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("listener candidates %d", rec.Code)
	}
	if rec := e.do("POST", relink, e.userTok, map[string]string{"fileTrackId": live.ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("listener relink %d", rec.Code)
	}
	got := mgDecode[[]store.RelinkCandidate](t, e.do("GET", cands, e.mgrTok, nil), 200)
	if len(got) != 1 || got[0].Track.ID != live.ID || got[0].LibraryName == "" {
		t.Fatalf("candidates = %+v", got)
	}
	for _, c := range []struct {
		path, file string
		status     int
		code       string
	}{
		{relink, old.ID, 400, CodeBadRequest},
		{relink, "", 400, CodeBadRequest},
		{relink, "unknown", 404, CodeNotFound},
		{"/manage/tracks/unknown/relink", live.ID, 404, CodeNotFound},
		{"/manage/tracks/" + live.ID + "/relink", old.ID, 409, CodeConflict},
		{"/manage/tracks/" + live.ID + "/relink-candidates", "", 409, CodeConflict},
	} {
		method, body := "POST", any(map[string]string{"fileTrackId": c.file})
		if c.file == "" && c.status == 409 {
			method, body = "GET", nil
		}
		if code := mgCode(t, e.do(method, c.path, e.mgrTok, body), c.status); code != c.code {
			t.Errorf("%s %s %q: %s", method, c.path, c.file, code)
		}
	}
	res := mgDecode[struct {
		ID      string `json:"id"`
		Path    string `json:"path"`
		Missing bool   `json:"missing"`
	}](t, e.do("POST", relink, e.adminTok, map[string]string{"fileTrackId": live.ID}), 200)
	if res.ID != old.ID || res.Path != "New/Song.wav" || res.Missing {
		t.Fatalf("relinked = %+v", res)
	}
	tr, err := e.app.Store.GetTrack(ctx, old.ID, e.listener.ID)
	if err != nil || !tr.Starred {
		t.Fatalf("kept track = %+v, %v", tr, err)
	}
	if _, err := e.app.Store.GetTrack(ctx, live.ID, ""); err == nil {
		t.Fatal("the adopted row is still there")
	}
}
