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

// Held for a whole purge snapshot: pruning would remove one that has no manifest yet.
var purgeMu sync.Mutex

const upgradeKeep = 3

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
		slog.Warn("pruning pre-migration backups", "err", err)
	}
	return name, pruned, nil
}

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

const purgeKeep = 3

const purgeNameTries = 60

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
		slog.Warn("pruning pre-purge backups", "err", err)
	}
	return name, nil
}
