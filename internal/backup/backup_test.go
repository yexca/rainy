package backup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rainy/internal/auth"
	"rainy/internal/db"
)

func fixture(t *testing.T) (string, *db.DB) {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "rainy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	key, err := auth.LoadOrCreateKey(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := auth.NewCrypto(key).Encrypt("synthetic-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.ExecContext(t.Context(), "INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES (?, ?, ?, 0, 0)", "example-user", "example-user", encrypted); err != nil {
		t.Fatal(err)
	}
	return dir, d
}

func TestSnapshotCapturesWALAndVerifiesWithoutChangingFiles(t *testing.T) {
	dir, d := fixture(t)
	if _, err := d.W.ExecContext(t.Context(), "INSERT INTO playlists (id, name, owner_id, created_at, updated_at) VALUES ('example-playlist', 'Example Playlist', 'example-user', 0, 0)"); err != nil {
		t.Fatal(err)
	}
	manifest, err := Create(t.Context(), dir, "example-backup", "test")
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Files["secret.key"].Size != 32 || manifest.Files["rainy.db"].Size == 0 {
		t.Fatalf("%+v", manifest)
	}
	if _, err := d.W.ExecContext(t.Context(), "UPDATE playlists SET name = 'Later edit'"); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "backups", "example-backup", "rainy.db")
	conn, err := openReadOnly(t.Context(), snapshot, true)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	err = conn.GetContext(t.Context(), &name, "SELECT name FROM playlists WHERE id = 'example-playlist'")
	_ = conn.Close()
	if err != nil || name != "Example Playlist" {
		t.Fatalf("snapshot name %q: %v", name, err)
	}
	if _, err := Verify(t.Context(), dir, "example-backup"); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(t.Context(), dir, "example-backup", "test"); err == nil {
		t.Fatal("overwrote backup")
	}
	after, err := checksum(t.Context(), snapshot)
	if err != nil || after != manifest.Files["rainy.db"] {
		t.Fatal("verification changed snapshot")
	}
	if err := os.WriteFile(filepath.Join(dir, "backups", "example-backup", "secret.key"), make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(t.Context(), dir, "example-backup"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tamper accepted: %v", err)
	}
}

func TestSnapshotRejectsUnsafeOrIncompleteInputs(t *testing.T) {
	dir, _ := fixture(t)
	for _, name := range []string{"", "..", "../escape", "/absolute", "C:\\absolute", "a/b"} {
		if _, err := Create(t.Context(), dir, name, "test"); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if err := os.Remove(filepath.Join(dir, "secret.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(t.Context(), dir, "missing-key", "test"); err == nil {
		t.Fatal("missing key accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "secret.key")); !os.IsNotExist(err) {
		t.Fatal("backup created a replacement key")
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.key"), make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(t.Context(), dir, "wrong-key", "test"); err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "backups", "wrong-key")); !os.IsNotExist(err) {
		t.Fatal("failed backup left behind")
	}
}

func TestSnapshotRejectsFutureSchemaAndCancellation(t *testing.T) {
	dir, d := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Create(ctx, dir, "canceled", "test"); err == nil {
		t.Fatal("cancellation ignored")
	}
	if _, err := os.Stat(filepath.Join(dir, "backups", "canceled")); !os.IsNotExist(err) {
		t.Fatal("canceled backup left behind")
	}
	if _, err := d.W.ExecContext(t.Context(), "INSERT INTO schema_migrations VALUES ('9999_future', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(t.Context(), dir, "future", "test"); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("future schema: %v", err)
	}
}

func TestBackupSymlinkCannotEscapeDataDirectory(t *testing.T) {
	dir, _ := fixture(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "backups")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Create(t.Context(), dir, "example", "test"); err == nil {
		t.Fatal("escaped through symlink")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal("wrote outside data directory")
	}
}

func TestSnapshotVerifiesJSONEncodedLastfmSecret(t *testing.T) {
	dir, d := fixture(t)
	key, err := auth.LoadOrCreateKey(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	enc, err := auth.NewCrypto(key).Encrypt("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	// store.SetValue stores strings JSON-encoded in settings.value.
	jsonVal, err := json.Marshal(enc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.ExecContext(t.Context(),
		"INSERT INTO settings (key, value) VALUES ('lastfm.secretEnc', ?)", string(jsonVal)); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(t.Context(), dir, "with-lastfm", "test"); err != nil {
		t.Fatalf("Create with JSON-encoded lastfm.secretEnc failed: %v", err)
	}
	if _, err := Verify(t.Context(), dir, "with-lastfm"); err != nil {
		t.Fatalf("Verify with JSON-encoded lastfm.secretEnc failed: %v", err)
	}
}

func TestBeforePurgeConcurrentDoesNotRacePrune(t *testing.T) {
	dir, _ := fixture(t)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := BeforePurge(t.Context(), dir, "test", now); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent BeforePurge failed: %v", err)
	}
}
