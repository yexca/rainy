package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rainy/internal/model"
)

// Managers pick upload and folder targets from the real active libraries: a removed library
// (here #1, the first one ever added) is never offered, host paths stay admin-only, and an
// instance without libraries answers an empty list. Listeners cannot list them.
func TestManageLibrariesListsActiveLibraries(t *testing.T) {
	e := newMgEnv(t)
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "example-second")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	second := &model.Library{Name: "Second", Path: dir}
	if err := e.app.Store.CreateLibrary(ctx, second); err != nil {
		t.Fatal(err)
	}
	libs, err := e.app.Store.ListLibraries(ctx)
	if err != nil || len(libs) != 2 {
		t.Fatalf("libraries: %v %v", libs, err)
	}
	if _, err := e.app.Store.RemoveLibrary(ctx, libs[0].ID); err != nil {
		t.Fatal(err)
	}

	for _, tok := range []string{e.mgrTok, e.adminTok} {
		got := nativeJSON[[]LibraryInfo](t, e.do(http.MethodGet, "/manage/libraries", tok, nil), http.StatusOK)
		if len(got) != 1 || got[0].ID != second.ID || got[0].Name != "Second" {
			t.Fatalf("libraries = %+v, want only #%d", got, second.ID)
		}
		if got[0].Path != "" || !got[0].Exists || got[0].Removed() {
			t.Fatalf("library = %+v, want no path, existing, active", got[0])
		}
	}
	nativeExpect(t, e.do(http.MethodGet, "/manage/libraries", e.userTok, nil), http.StatusForbidden)

	if _, err := e.app.Store.RemoveLibrary(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	rec := e.do(http.MethodGet, "/manage/libraries", e.mgrTok, nil)
	nativeExpect(t, rec, http.StatusOK)
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("no libraries: body %s, want []", body)
	}
}
