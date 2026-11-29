package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"rainy/internal/db"
)

// purgeMu serialises BeforePurge so a concurrent purge cannot prune an in-progress
// pre-purge snapshot before its manifest.json is written.
var purgeMu sync.Mutex

// upgradeKeep bounds the snapshots taken before schema upgrades; each is a full copy.
const upgradeKeep = 3

// BeforeMigrate snapshots an existing database whose migrations are pending, before they
// run, as backups/auto-pre-<first pending migration number>-<UTC yyyymmdd-hhmmss>, and
// keeps the newest three such snapshots. It takes no snapshot and returns "" for a new
// database, an up-to-date one, or one whose schema this binary does not know, which
// Migrate then rejects. A failed snapshot returns an error, and nothing is migrated.
func BeforeMigrate(ctx context.Context, dataDir, version string, now time.Time) (name string, pruned int, err error) {
	source, err := safePath(dataDir, "rainy.db")
	if err != nil {
		return "", 0, err
	}
	if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
		return "", 0, nil
	}
	applied, err := appliedMigrations(ctx, source)
	if err != nil {
		return "", 0, fmt.Errorf("reading applied migrations: %w", err)
	}
	known, err := db.MigrationVersions()
	if err != nil {
		return "", 0, err
	}
	if len(applied) == 0 || len(applied) >= len(known) || !slices.Equal(applied, known[:len(applied)]) {
		return "", 0, nil
	}
	number, _, _ := strings.Cut(known[len(applied)], "_")
	name = "auto-pre-" + number + "-" + now.UTC().Format(scheduledLayout)
	if !upgradeName.MatchString(name) {
		return "", 0, fmt.Errorf("unexpected migration name %q", known[len(applied)])
	}
	slog.Info("backing up the database before migrating", "name", name, "next", known[len(applied)])
	if _, err := create(ctx, dataDir, name, version); err != nil {
		return "", 0, fmt.Errorf("creating %s: %w", name, err)
	}
	pruned, err = prune(dataDir, upgradeName, upgradeKeep)
	if err != nil {
		// The snapshot exists; a leftover older one must not block the upgrade.
		slog.Warn("pruning pre-migration backups", "err", err)
	}
	return name, pruned, nil
}

// appliedMigrations reads schema_migrations from the live database without changing it;
// a database without that table has none.
func appliedMigrations(ctx context.Context, p string) ([]string, error) {
	conn, err := openReadOnly(ctx, p, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	var tables int
	if err := conn.GetContext(ctx, &tables, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'"); err != nil {
		return nil, err
	}
	if tables == 0 {
		return nil, nil
	}
	var versions []string
	err = conn.SelectContext(ctx, &versions, "SELECT version FROM schema_migrations ORDER BY version")
	return versions, err
}

// purgeKeep bounds the snapshots taken before library purges; each is a full copy.
const purgeKeep = 3

// purgeNameTries bounds the seconds BeforePurge tries for a snapshot name not taken yet.
const purgeNameTries = 60

// BeforePurge snapshots the database before an administrator permanently deletes a removed
// library, as backups/auto-pre-purge-<UTC yyyymmdd-hhmmss>, and keeps the newest three such
// snapshots. A purge in the same second as an earlier one takes the next free second, so
// purges in quick succession each get their own snapshot. A failed snapshot returns an error,
// and the caller must not purge.
func BeforePurge(ctx context.Context, dataDir, version string, now time.Time) (string, error) {
	purgeMu.Lock()
	defer purgeMu.Unlock()
	var name string
	for i := range purgeNameTries {
		name = "auto-pre-purge-" + now.Add(time.Duration(i)*time.Second).UTC().Format(scheduledLayout)
		_, err := create(ctx, dataDir, name, version)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || i == purgeNameTries-1 {
			return "", fmt.Errorf("creating %s: %w", name, err)
		}
	}
	if _, err := prune(dataDir, purgeName, purgeKeep); err != nil {
		// The snapshot exists; a leftover older one must not block the purge.
		slog.Warn("pruning pre-purge backups", "err", err)
	}
	return name, nil
}
