package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"rainy/internal/app"
	"rainy/internal/auth"
	"rainy/internal/config"
	"rainy/internal/db/dbtest"
	"rainy/internal/demo"
	"rainy/internal/model"
	"rainy/internal/scanner"
)

const testCredits = `{"albums":[{"title":"Blue Skies","artist":"The Rainy Days","license":{"name":"CC0 1.0"},
  "sources":[{"name":"Example Archive","url":"https://archive.example.org/blue-skies"}]}],
  "images":[{"subject":"The Rainy Days","author":"Ann Example","license":{"name":"CC0 1.0"},
  "sources":[{"name":"Example Archive","url":"https://archive.example.org/rainy-days"}]}]}`

// demoEnv is an app in RAINY_MODE=demo with an administrator "owner" and a session of its
// own, which demo mode must ignore.
type demoEnv struct {
	app      *app.App
	h        http.Handler
	ownerTok string
}

func newDemoEnv(t *testing.T) *demoEnv {
	t.Helper()
	music := filepath.Join(t.TempDir(), "music")
	if err := os.MkdirAll(music, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataDir = filepath.Join(t.TempDir(), "data")
	cfg.MusicDir = music
	cfg.Mode = config.ModeDemo
	cfg.DemoContact = "copyright@example.com"
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.DataDir, demo.CreditsFile), []byte(testCredits), 0o600); err != nil {
		t.Fatal(err)
	}
	dbtest.SeedFile(t, cfg.DBPath())
	a, err := app.New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	owner := &model.User{Username: "owner", Email: "owner@example.com", IsAdmin: true, CanManage: true, CanDownload: true}
	if err := a.Auth.CreateUser(context.Background(), owner, "secret-owner"); err != nil {
		t.Fatal(err)
	}
	tok, err := a.Auth.CreateSession(context.Background(), owner.ID, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	return &demoEnv{app: a, h: New(a).Routes(), ownerTok: tok}
}

// do sends a request carrying the owner's session, so every check also shows that a real
// administrator's credentials open nothing in demo mode.
func (e *demoEnv) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: e.ownerTok})
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

// Every route that demoAllows rejects answers 403 demo_read_only before its handler runs,
// whatever credentials the request carries. Walking the router covers routes added later.
func TestDemoRefusesEveryWrite(t *testing.T) {
	e := newDemoEnv(t)
	routes, ok := e.h.(chi.Routes)
	if !ok {
		t.Fatal("the /api handler is not a chi router")
	}
	seenPosts := map[string]bool{}
	refused := 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		path := routeParam.ReplaceAllString(strings.TrimSuffix(route, "/*"), "x")
		if method == http.MethodPost && demoReadPosts[path] {
			seenPosts[path] = true
		}
		if demoAllows(method, path) {
			return nil
		}
		refused++
		if code := nativeErrorCode(t, e.do(method, path, "{}"), http.StatusForbidden); code != CodeDemoReadOnly {
			t.Errorf("%s %s: code %q, want %s", method, path, code, CodeDemoReadOnly)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if refused < 60 {
		t.Fatalf("only %d routes refused; the walk missed the router", refused)
	}
	for path := range demoReadPosts {
		if !seenPosts[path] {
			t.Errorf("demoReadPosts lists %s, which is not a POST route", path)
		}
	}
	for path := range demoOutboundReads {
		if w := e.do(http.MethodGet, path+"?q=x", ""); w.Code != http.StatusForbidden {
			t.Errorf("GET %s: %d, want 403", path, w.Code)
		}
	}
}

func TestDemoServesTheDemoAccount(t *testing.T) {
	e := newDemoEnv(t)
	// Stored settings that allow downloads do not let the demo download, nor show it can.
	set := e.app.Settings(context.Background())
	set.EnableDownloads = true
	if err := e.app.Store.SaveSettings(context.Background(), set); err != nil {
		t.Fatal(err)
	}

	w := e.do(http.MethodGet, "/auth/status", "")
	var status authStatusResponse
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil || w.Code != 200 {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	if !status.Demo || !status.Initialized || status.User == nil || status.User.Username != auth.DemoUsername ||
		!status.User.IsAdmin || status.User.CanDownload || status.MayDownload {
		t.Fatalf("status = %+v, user %+v", status, status.User)
	}

	// Signing in is a write like any other.
	if w := e.do(http.MethodPost, "/auth/login", `{"username":"owner","password":"secret-owner"}`); w.Code != http.StatusForbidden {
		t.Fatalf("login: %d, want 403", w.Code)
	}
	// A read POST reaches its handler.
	if w := e.do(http.MethodPost, "/recommend/mix", `{"seeds":[]}`); w.Code != http.StatusOK {
		t.Fatalf("mix: %d %s", w.Code, w.Body.String())
	}
	if w := e.do(http.MethodPost, "/recommend/next", `{"queue":[],"current":-1}`); w.Code != http.StatusOK {
		t.Fatalf("next: %d %s", w.Code, w.Body.String())
	}
	for _, path := range []string{"/admin/settings/rename-preview", "/admin/settings/split-preview"} {
		if w := e.do(http.MethodPost, path, `{}`); w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
}

// A demo server gives its visitors the copyright contact and the music credits from
// <data>/credits.json; any other server has no such page.
func TestDemoInfo(t *testing.T) {
	e := newDemoEnv(t)
	info := nativeJSON[demoInfoResponse](t, e.do(http.MethodGet, "/demo", ""), http.StatusOK)
	if info.Contact != "copyright@example.com" || info.Credits == nil || len(info.Credits.Albums) != 1 ||
		info.Credits.Albums[0].Sources[0].URL != "https://archive.example.org/blue-skies" {
		t.Fatalf("info = %+v", info)
	}

	e.app.Cfg.Mode = config.ModeProduction
	r := httptest.NewRequest(http.MethodGet, "/demo", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: e.ownerTok})
	w := httptest.NewRecorder()
	New(e.app).Routes().ServeHTTP(w, r)
	if code := nativeErrorCode(t, w, http.StatusNotFound); code != CodeNotFound {
		t.Fatalf("production: code %q", code)
	}
}

// Demo mode does not start without its credits file.
func TestDemoNeedsCredits(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = filepath.Join(t.TempDir(), "data")
	cfg.MusicDir = filepath.Join(t.TempDir(), "music")
	cfg.Mode = config.ModeDemo
	a, err := app.New(context.Background(), cfg)
	if err == nil {
		_ = a.Close()
		t.Fatal("demo mode started without credits.json")
	}
	if !strings.Contains(err.Error(), demo.CreditsFile) {
		t.Fatalf("err = %v", err)
	}
}

// Administration pages open, without host paths, email addresses or keys, and with every
// outbound feature and downloads shown as off.
func TestDemoAdministrationReads(t *testing.T) {
	e := newDemoEnv(t)
	ctx := context.Background()
	set := e.app.Settings(ctx)
	set.OnlineMetadata, set.LxSourcesEnabled, set.YtdlpEnabled, set.EnableDownloads = true, true, true, true
	if err := e.app.Store.SaveSettings(ctx, set); err != nil {
		t.Fatal(err)
	}

	var sys SystemInfo
	if w := e.do(http.MethodGet, "/admin/system", ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &sys) != nil {
		t.Fatalf("system: %d %s", w.Code, w.Body.String())
	}
	if sys.DataDir != "" || sys.FFmpeg.Path != "" || len(sys.Libraries) != 1 || sys.Libraries[0].Path != "" {
		t.Fatalf("system shows host paths: %+v", sys)
	}
	var libs []LibraryInfo
	if w := e.do(http.MethodGet, "/admin/libraries", ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &libs) != nil {
		t.Fatalf("libraries: %d %s", w.Code, w.Body.String())
	}
	if len(libs) != 1 || libs[0].Path != "" || libs[0].Name == "" {
		t.Fatalf("libraries = %+v", libs)
	}
	var users []model.User
	if w := e.do(http.MethodGet, "/admin/users", ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &users) != nil {
		t.Fatalf("users: %d %s", w.Code, w.Body.String())
	}
	for _, u := range users {
		if u.Email != "" {
			t.Fatalf("users list shows an email address: %+v", u)
		}
	}
	var got model.Settings
	if w := e.do(http.MethodGet, "/admin/settings", ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("settings: %d %s", w.Code, w.Body.String())
	}
	if got.OnlineMetadata || got.LxSourcesEnabled || got.YtdlpEnabled || got.EnableDownloads {
		t.Fatalf("demo settings keep outbound features or downloads on: %+v", got)
	}

	// A failed scan's error names the library's host path; the status shows only that it failed.
	if err := os.RemoveAll(e.app.Cfg.MusicDir); err != nil {
		t.Fatal(err)
	}
	_ = e.app.Scanner.Run(ctx, scanner.Options{})
	if raw := e.app.Scanner.Status().LastError; !strings.Contains(raw, e.app.Cfg.MusicDir) {
		t.Fatalf("scan error %q does not name the library path; the check below proves nothing", raw)
	}
	var scan scanner.Status
	if w := e.do(http.MethodGet, "/admin/scan", ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &scan) != nil {
		t.Fatalf("scan: %d %s", w.Code, w.Body.String())
	}
	if scan.LastError != "" || scan.Errors == 0 {
		t.Fatalf("scan status = %+v, want the error counted without its text", scan)
	}
}
