package backup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"rainy/internal/db"
)

// withPending removes the newest applied migration, so the database looks like one
// written by the previous release.
func withPending(t *testing.T, d *db.DB) []string {
	t.Helper()
	known, err := db.MigrationVersions()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.ExecContext(t.Context(), "DELETE FROM schema_migrations WHERE version = ?", known[len(known)-1]); err != nil {
		t.Fatal(err)
	}
	return known
}

func TestBeforeMigrateSkipsNewCurrentAndUnknownSchemas(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if name, _, err := BeforeMigrate(t.Context(), t.TempDir(), "test", now); err != nil || name != "" {
		t.Fatalf("missing database: %q %v", name, err)
	}
	empty := t.TempDir()
	d, err := db.Open(filepath.Join(empty, "rainy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if name, _, err := BeforeMigrate(t.Context(), empty, "test", now); err != nil || name != "" {
		t.Fatalf("new database: %q %v", name, err)
	}
	dir, current := fixture(t)
	if name, _, err := BeforeMigrate(t.Context(), dir, "test", now); err != nil || name != "" {
		t.Fatalf("up-to-date database: %q %v", name, err)
	}
	if _, err := current.W.ExecContext(t.Context(), "INSERT INTO schema_migrations VALUES ('9999_future', 0)"); err != nil {
		t.Fatal(err)
	}
	if name, _, err := BeforeMigrate(t.Context(), dir, "test", now); err != nil || name != "" {
		t.Fatalf("newer schema: %q %v", name, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "backups")); !os.IsNotExist(err) {
		t.Fatal("snapshot taken without pending migrations")
	}
}

func TestBeforeMigrateSnapshotsTheOldSchemaAndKeepsThree(t *testing.T) {
	dir, d := fixture(t)
	known := withPending(t, d)
	next, _, _ := strings.Cut(known[len(known)-1], "_")
	if _, err := Create(t.Context(), dir, "example-manual", "test"); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if name, _, err := RunDue(t.Context(), dir, "test", time.Hour, 1, start); err != nil || name == "" {
		t.Fatalf("scheduled snapshot: %q %v", name, err)
	}

	var names []string
	for i := range 4 {
		name, _, err := BeforeMigrate(t.Context(), dir, "test", start.Add(time.Duration(i+1)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if want := "auto-pre-" + next + "-20300101-000100"; names[0] != want {
		t.Fatalf("name %q, want %q", names[0], want)
	}
	m, err := Verify(t.Context(), dir, names[3])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Migrations, known[:len(known)-1]) {
		t.Fatalf("snapshot migrations %v", m.Migrations)
	}
	want := append([]string{"auto-20300101-000000"}, names[1:]...)
	want = append(want, "example-manual")
	if got := snapshotNames(t, dir); !slices.Equal(got, want) {
		t.Fatalf("after pruning: %v, want %v", got, want)
	}
	// Pre-migration snapshots neither count as recent for the schedule nor get pruned by it.
	if name, _, err := RunDue(t.Context(), dir, "test", time.Hour, 1, start.Add(2*time.Hour)); err != nil || name == "" {
		t.Fatalf("scheduled snapshot after upgrades: %q %v", name, err)
	}
	if got := snapshotNames(t, dir); len(got) != len(want) || !slices.Contains(got, names[1]) {
		t.Fatalf("scheduled pruning touched other snapshots: %v", got)
	}
}

func TestBeforeMigrateFailsWithoutAUsableKey(t *testing.T) {
	dir, d := fixture(t)
	withPending(t, d)
	if err := os.Remove(filepath.Join(dir, "secret.key")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := BeforeMigrate(t.Context(), dir, "test", time.Now()); err == nil {
		t.Fatal("snapshot without a key succeeded")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "backups")); len(entries) != 0 {
		t.Fatalf("failed snapshot left %v", entries)
	}
}

func TestBeforePurgeSnapshotsAndKeepsThree(t *testing.T) {
	dir, _ := fixture(t)
	start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if name, _, err := RunDue(t.Context(), dir, "test", time.Hour, 1, start); err != nil || name == "" {
		t.Fatalf("scheduled snapshot: %q %v", name, err)
	}
	var names []string
	for i := range 4 {
		name, err := BeforePurge(t.Context(), dir, "test", start.Add(time.Duration(i+1)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if names[0] != "auto-pre-purge-20300101-000100" {
		t.Fatalf("name %q", names[0])
	}
	if _, err := Verify(t.Context(), dir, names[3]); err != nil {
		t.Fatal(err)
	}
	want := append([]string{"auto-20300101-000000"}, names[1:]...)
	if got := snapshotNames(t, dir); !slices.Equal(got, want) {
		t.Fatalf("after pruning: %v, want %v", got, want)
	}
}

func TestBeforePurgeFailsWithoutASnapshot(t *testing.T) {
	dir, _ := fixture(t)
	if err := os.Remove(filepath.Join(dir, "secret.key")); err != nil {
		t.Fatal(err)
	}
	if name, err := BeforePurge(t.Context(), dir, "test", time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil || name != "" {
		t.Fatalf("snapshot without a key = %q, %v", name, err)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "backups")); err == nil && len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

// Two purges in the same second each get their own snapshot.
func TestBeforePurgeInTheSameSecond(t *testing.T) {
	dir, _ := fixture(t)
	now := time.Date(2030, 1, 1, 0, 0, 0, 500, time.UTC)
	first, err := BeforePurge(t.Context(), dir, "test", now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := BeforePurge(t.Context(), dir, "test", now)
	if err != nil {
		t.Fatalf("second purge in the same second: %v", err)
	}
	if first != "auto-pre-purge-20300101-000000" || second != "auto-pre-purge-20300101-000001" {
		t.Fatalf("names %q, %q", first, second)
	}
	if _, err := Verify(t.Context(), dir, second); err != nil {
		t.Fatal(err)
	}
}
