// Package dbtest provides a migrated, file-backed SQLite database for tests.
package dbtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"rainy/internal/db"
)

var (
	seedOnce  sync.Once
	seedBytes []byte
	seedErr   error
)

func loadSeed() ([]byte, error) {
	seedOnce.Do(func() {
		dir, err := os.MkdirTemp("", "rainy-dbtest-seed-*")
		if err != nil {
			seedErr = fmt.Errorf("dbtest: seed temp dir: %w", err)
			return
		}
		defer func() { _ = os.RemoveAll(dir) }()

		path := filepath.Join(dir, "seed.db")
		d, err := db.Open(path)
		if err != nil {
			seedErr = fmt.Errorf("dbtest: seed open: %w", err)
			return
		}
		if err := d.Migrate(context.Background()); err != nil {
			_ = d.Close()
			seedErr = fmt.Errorf("dbtest: seed migrate: %w", err)
			return
		}
		// Close the reader pool first so the writer is the sole connection, then fold WAL
		// into the main file and leave WAL mode so the snapshot is a single self-contained
		// file. db.Open re-enables WAL when opening each test's copy.
		if err := d.R.Close(); err != nil {
			_ = d.W.Close()
			seedErr = fmt.Errorf("dbtest: seed close reader: %w", err)
			return
		}
		if _, err := d.W.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
			_ = d.W.Close()
			seedErr = fmt.Errorf("dbtest: seed checkpoint: %w", err)
			return
		}
		var mode string
		if err := d.W.QueryRow(`PRAGMA journal_mode=DELETE`).Scan(&mode); err != nil {
			_ = d.W.Close()
			seedErr = fmt.Errorf("dbtest: seed journal_mode: %w", err)
			return
		}
		if !strings.EqualFold(mode, "delete") {
			_ = d.W.Close()
			seedErr = fmt.Errorf("dbtest: seed journal_mode = %q, want delete", mode)
			return
		}
		if err := d.W.Close(); err != nil {
			seedErr = fmt.Errorf("dbtest: seed close writer: %w", err)
			return
		}
		b, err := os.ReadFile(path)
		if err != nil {
			seedErr = fmt.Errorf("dbtest: seed read: %w", err)
			return
		}
		seedBytes = b
	})
	return seedBytes, seedErr
}

// SeedFile writes a freshly migrated SQLite database file to path (creating parent
// directories as needed). Tests that boot through app.New can seed cfg.DBPath() first so
// each test does not re-run every migration from scratch.
func SeedFile(t testing.TB, path string) {
	t.Helper()
	b, err := loadSeed()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("dbtest: mkdir: %v", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatalf("dbtest: write seed: %v", err)
	}
}

// New returns a freshly migrated database in a temporary directory. It is closed
// automatically when the test finishes.
func New(t testing.TB) *db.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	SeedFile(t, path)
	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("dbtest: open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}
