package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"rainy/internal/config"
	"rainy/internal/db"
	"rainy/internal/demo"
	"rainy/internal/model"
	"rainy/internal/store"
)

func testConfig(t *testing.T, music string) *config.Config {
	c := config.Default()
	c.DataDir = filepath.Join(t.TempDir(), "data")
	c.MusicDir = music
	return c
}

// Outside demo mode New creates no library: an administrator adds one. Startup and periodic
// scans are off unless the configuration sets their defaults.
func TestNewCreatesNoLibrary(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig(t, t.TempDir())
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if libs, err := a.Store.ListLibrariesWithRemoved(ctx); err != nil || len(libs) != 0 {
		t.Fatalf("libraries %+v %v", libs, err)
	}
	for _, p := range []string{cfg.DBPath(), cfg.SecretKeyPath(), cfg.ArtworkCacheDir(), cfg.TrashDir(), cfg.TmpDir()} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if s := a.Settings(ctx); s.ScanInterval != "0" || s.ScanOnStart || s.TranscodeBitrate != 192 {
		t.Fatalf("settings %+v", s)
	}
	if a.Scanner.Status().Phase != "idle" {
		t.Fatal("scanner status")
	}
	serverID := a.ServerID
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}

	// Re-opening keeps the key and the server id, and the scan defaults follow the configuration.
	key1, _ := os.ReadFile(cfg.SecretKeyPath())
	cfg.ScanInterval = 30 * time.Minute
	cfg.ScanOnStart = true
	a, err = New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	key2, _ := os.ReadFile(cfg.SecretKeyPath())
	if string(key1) != string(key2) {
		t.Fatal("secret key changed")
	}
	if serverID == "" || a.ServerID != serverID {
		t.Fatalf("server id %q, then %q", serverID, a.ServerID)
	}
	if libs, _ := a.Store.ListLibraries(ctx); len(libs) != 0 {
		t.Fatal("library created")
	}
	if s := a.Settings(ctx); s.ScanInterval != "30m" || !s.ScanOnStart {
		t.Fatalf("scan defaults follow config: %+v", s)
	}
}

func TestFailedPreMigrationBackupStopsTheUpgrade(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig(t, t.TempDir())
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	known, err := db.MigrationVersions()
	if err != nil {
		t.Fatal(err)
	}
	last := known[len(known)-1]
	if _, err := a.DB.W.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = ?", last); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	// Without its key the database cannot be snapshotted, so it must not be migrated either.
	if err := os.Remove(cfg.SecretKeyPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := New(ctx, cfg); err == nil || !strings.Contains(err.Error(), "RAINY_BACKUP_ON_UPGRADE") {
		t.Fatalf("upgrade without a backup: %v", err)
	}
	d, err := db.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if versions, err := d.Versions(ctx); err != nil || slices.Contains(versions, last) {
		t.Fatalf("migration %s ran after the backup failed: %v %v", last, versions, err)
	}
	if _, err := os.Stat(cfg.SecretKeyPath()); !os.IsNotExist(err) {
		t.Fatal("a replacement key was created before the upgrade stopped")
	}
}

// demoConfig is testConfig in RAINY_MODE=demo, with the credits file demo mode requires.
func demoConfig(t *testing.T, music string) *config.Config {
	t.Helper()
	c := testConfig(t, music)
	c.Mode = config.ModeDemo
	if err := os.MkdirAll(c.DataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	credits := `{"albums":[{"title":"Example Album","artist":"Example Artist","license":{"name":"CC0 1.0"},
  "sources":[{"name":"Example Archive","url":"https://archive.example.org/example-album"}]}]}`
	if err := os.WriteFile(filepath.Join(c.DataDir, demo.CreditsFile), []byte(credits), 0o600); err != nil {
		t.Fatal(err)
	}
	return c
}

// Demo mode creates its library from the music directory, but only when no library exists:
// one removed on purpose stays removed after a restart instead of being created again.
// BeforePurge takes a snapshot.
func TestRemovedLibraryStaysRemoved(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	cfg := demoConfig(t, music)
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	libs, err := a.Store.ListLibraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].Path != music {
		_ = a.Close()
		t.Fatalf("demo library %+v %v", libs, err)
	}
	if _, err := a.Store.RemoveLibrary(ctx, libs[0].ID); err != nil {
		t.Fatal(err)
	}
	name, err := a.BeforePurge(ctx)
	if err != nil || !strings.HasPrefix(name, "auto-pre-purge-") {
		t.Fatalf("snapshot %q, %v", name, err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a, err = New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	all, _ := a.Store.ListLibrariesWithRemoved(ctx)
	if len(all) != 1 || all[0].ID != libs[0].ID || !all[0].Removed() {
		t.Fatalf("libraries after restart %+v", all)
	}
}

// The bilibili sign-in is renewed in the background only while both yt-dlp and the renewal
// setting are on: never by default, and never in demo mode, whatever is stored.
func TestBilibiliRefreshNeedsBothSettings(t *testing.T) {
	ctx := context.Background()
	set := func(a *App, enabled, refresh bool) {
		t.Helper()
		s, err := a.Store.GetSettings(ctx, a.DefaultSettings())
		if err != nil {
			t.Fatal(err)
		}
		s.YtdlpEnabled, s.YtdlpBilibiliRefresh = enabled, refresh
		if err := a.Store.SaveSettings(ctx, s); err != nil {
			t.Fatal(err)
		}
	}

	a, err := New(ctx, testConfig(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if a.bilibiliRefreshAllowed(ctx) {
		t.Fatal("renewal on by default")
	}
	for _, c := range []struct{ enabled, refresh, want bool }{
		{false, false, false}, {true, false, false}, {false, true, false}, {true, true, true},
	} {
		set(a, c.enabled, c.refresh)
		if got := a.bilibiliRefreshAllowed(ctx); got != c.want {
			t.Errorf("ytdlpEnabled=%v ytdlpBilibiliRefresh=%v: renewal %v, want %v", c.enabled, c.refresh, got, c.want)
		}
	}

	d, err := New(ctx, demoConfig(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	set(d, true, true)
	if d.bilibiliRefreshAllowed(ctx) {
		t.Fatal("renewal allowed in demo mode")
	}
}

// Starting after an upgrade fills the search columns of tracks no scan would write again.
func TestStartRefreshesSearch(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig(t, t.TempDir())
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	lib := &model.Library{Name: "Music", Path: t.TempDir()}
	if err := a.Store.CreateLibrary(ctx, lib); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.UpsertTracks(ctx, []model.Track{{LibraryID: lib.ID, Path: "1.mp3", Title: "音乐", Artist: "示例", ArtistID: "ar", AlbumID: "al"}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`UPDATE tracks SET search_readings = ''`, `DELETE FROM settings WHERE key = 'search.version'`} {
		if _, err := a.DB.W.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if a, err = New(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if res, err := a.Store.Search(ctx, store.SearchQuery{Q: "yinyue shili", TrackLimit: 5, ArtistLimit: 5}); err != nil || len(res.Tracks) != 1 {
		t.Fatalf("search after the upgrade: %+v, %v", res, err)
	}
}
