// Package dbtest gives tests a migrated database: docs/architecture/contract.md §5.1.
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
		// The reader closes first and WAL mode ends, so that the main file alone holds everything;
		// db.Open turns WAL on again for each copy.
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
