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
)

func testConfig(t *testing.T, music string) *config.Config {
	c := config.Default()
	c.DataDir = filepath.Join(t.TempDir(), "data")
	c.MusicDir = music
	return c
}

func TestNewCreatesDefaultLibrary(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	cfg := testConfig(t, music)
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	libs, err := a.Store.ListLibraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].Path != music {
		t.Fatalf("libraries %+v %v", libs, err)
	}
	for _, p := range []string{cfg.DBPath(), cfg.SecretKeyPath(), cfg.ArtworkCacheDir(), cfg.TrashDir(), cfg.TmpDir()} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if s := a.Settings(ctx); s.ScanInterval != "1h" || s.TranscodeBitrate != 192 {
		t.Fatalf("settings %+v", s)
	}
	if a.Scanner.Status().Phase != "idle" {
		t.Fatal("scanner status")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}

	// Re-opening keeps the key and does not add another library.
	key1, _ := os.ReadFile(cfg.SecretKeyPath())
	cfg.ScanInterval = 30 * time.Minute
	a, err = New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	key2, _ := os.ReadFile(cfg.SecretKeyPath())
	if string(key1) != string(key2) {
		t.Fatal("secret key changed")
	}
	if libs, _ := a.Store.ListLibraries(ctx); len(libs) != 1 {
		t.Fatal("library duplicated")
	}
	if s := a.Settings(ctx); s.ScanInterval != "30m" {
		t.Fatalf("default scan interval follows config: %q", s.ScanInterval)
	}
}

func TestNewWithoutMusicDir(t *testing.T) {
	ctx := context.Background()
	a, err := New(ctx, testConfig(t, filepath.Join(t.TempDir(), "nope")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if libs, _ := a.Store.ListLibraries(ctx); len(libs) != 0 {
		t.Fatal("no library expected")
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

// A removed default library stays removed after a restart, and BeforePurge takes a snapshot.
func TestRemovedDefaultLibraryIsNotRecreated(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig(t, t.TempDir())
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	libs, _ := a.Store.ListLibraries(ctx)
	if len(libs) != 1 {
		t.Fatalf("libraries %+v", libs)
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
	if len(all) != 1 || !all[0].Removed() {
		t.Fatalf("libraries after restart %+v", all)
	}
}
