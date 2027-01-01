package db_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"

	"rainy/internal/db"
	"rainy/internal/db/dbtest"
)

func TestOpenMigrate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "x.db")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Migrate(ctx); err != nil { // idempotent
		t.Fatalf("second migrate: %v", err)
	}
	v, err := d.Versions(ctx)
	if err != nil || len(v) != 30 || v[0] != "0001_init" || v[1] != "0002_play_queue_index" || v[2] != "0003_lx_sources" ||
		v[3] != "0004_listening" || v[4] != "0005_daily_mixes" || v[5] != "0006_weekly_mixes" ||
		v[6] != "0007_user_libraries" || v[7] != "0008_user_folders" || v[8] != "0009_program_folders" || v[9] != "0010_album_artist_tag" ||
		v[10] != "0011_track_segments" || v[11] != "0012_removed_libraries" || v[12] != "0013_track_artists" ||
		v[13] != "0014_album_release_date" || v[14] != "0015_album_discs" ||
		v[15] != "0016_tracks_size_index" || v[16] != "0017_track_cover_hash" || v[17] != "0018_track_loudness" || v[18] != "0019_user_two_factor" ||
		v[19] != "0020_artist_members" || v[20] != "0021_default_artist_separators" || v[21] != "0022_artist_aliases" || v[22] != "0023_play_origin_and_skips" || v[23] != "0024_search_readings" || v[24] != "0025_track_sound_span" ||
		v[25] != "0026_play_reports" || v[26] != "0027_bookmark_deletions" || v[27] != "0028_session_device" || v[28] != "0029_user_preferences" ||
		v[29] != "0030_annotation_changes" {
		t.Fatalf("versions = %v, %v", v, err)
	}
	var mode string
	if err := d.W.Get(&mode, "PRAGMA journal_mode"); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v", mode, err)
	}
	var fk int
	if err := d.R.Get(&fk, "PRAGMA foreign_keys"); err != nil || fk != 1 {
		t.Fatalf("reader foreign_keys = %d, %v", fk, err)
	}
	// Reader is query-only.
	if _, err := d.R.Exec(`INSERT INTO settings (key, value) VALUES ('a', '1')`); err == nil {
		t.Fatal("reader must be read-only")
	}
}

func TestTx(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	sentinel := errors.New("boom")
	err := d.Tx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('k', 'v')`); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("got %v", err)
	}
	var n int
	_ = d.R.Get(&n, `SELECT COUNT(*) FROM settings`)
	if n != 0 {
		t.Fatal("rollback failed")
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic not re-raised")
			}
		}()
		_ = d.Tx(ctx, func(tx *sqlx.Tx) error {
			_, _ = tx.Exec(`INSERT INTO settings (key, value) VALUES ('k', 'v')`)
			panic("x")
		})
	}()
	_ = d.R.Get(&n, `SELECT COUNT(*) FROM settings`)
	if n != 0 {
		t.Fatal("rollback after panic failed")
	}

	if err := d.Tx(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('k', 'v')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_ = d.R.Get(&n, `SELECT COUNT(*) FROM settings`)
	if n != 1 {
		t.Fatal("commit failed")
	}
}

func TestConcurrentWrites(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	var wg sync.WaitGroup
	errs := make(chan error, 50)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- d.Tx(ctx, func(tx *sqlx.Tx) error {
				_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES (?, 'v')`, i)
				return err
			})
		}(i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			var n int
			_ = d.R.Get(&n, `SELECT COUNT(*) FROM settings`)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Upgrading to 0004_listening backfills the play-history snapshot from the tracks that still
// exist; plays of tracks purged before the upgrade keep blank snapshots.
func TestListeningMigrationBackfill(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	// Turn the migrated database back into a 0003 one.
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_loudness`, `DROP INDEX idx_tracks_cover_hash`, `ALTER TABLE tracks DROP COLUMN cover_hash`,
		`DROP TABLE album_discs`, `DROP INDEX idx_tracks_size_missing`, `CREATE INDEX idx_tracks_missing ON tracks (missing)`,
		`ALTER TABLE albums DROP COLUMN release_date`, `DROP TABLE track_artists`, `ALTER TABLE libraries DROP COLUMN removed_at`,
		`DROP TABLE track_segments`, `ALTER TABLE tracks DROP COLUMN segment_count`, `ALTER TABLE tracks DROP COLUMN segments_sig`,
		`ALTER TABLE play_queues DROP COLUMN segments`,
		`ALTER TABLE tracks DROP COLUMN album_artist_tag`, `DROP TABLE program_folders`, `ALTER TABLE libraries DROP COLUMN program`, `DROP TABLE user_folders`, `DROP TABLE user_libraries`, `ALTER TABLE users DROP COLUMN restrict_libraries`,
		`DROP TABLE weekly_mixes`, `DROP TABLE daily_mixes`,
		`DROP TABLE scrobble_queue`, `DROP TABLE scrobble_accounts`, `DROP INDEX idx_play_history_user_track`,
		`ALTER TABLE play_history DROP COLUMN title`, `ALTER TABLE play_history DROP COLUMN artist`,
		`ALTER TABLE play_history DROP COLUMN album`, `ALTER TABLE play_history DROP COLUMN album_artist`,
		`ALTER TABLE play_history DROP COLUMN artist_id`, `ALTER TABLE play_history DROP COLUMN album_id`,
		`ALTER TABLE play_history DROP COLUMN duration`,
		`ALTER TABLE users DROP COLUMN totp_secret_enc`, `ALTER TABLE users DROP COLUMN totp_last_step`, `ALTER TABLE users DROP COLUMN app_password_enc`,
		`DROP TABLE artist_members`, `DROP TABLE artist_aliases`, `DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0004_listening', '0005_daily_mixes', '0006_weekly_mixes', '0007_user_libraries', '0008_user_folders', '0009_program_folders', '0010_album_artist_tag', '0011_track_segments', '0012_removed_libraries', '0013_track_artists', '0014_album_release_date', '0015_album_discs', '0016_tracks_size_index', '0017_track_cover_hash', '0018_track_loudness', '0019_user_two_factor', '0020_artist_members', '0021_default_artist_separators', '0022_artist_aliases', '0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
		`INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1)`,
		`INSERT INTO tracks (id, library_id, path, dir, filename, suffix, size, mtime, title, album, artist, album_artist,
			album_id, artist_id, album_artist_id, duration, created_at, updated_at)
			VALUES ('t1', 1, 'a/1.flac', 'a', '1.flac', 'flac', 1, 1, 'One', 'First', 'Alpha', 'Alpha', 'al', 'ar', 'ar', 201.5, 1, 1)`,
		`INSERT INTO play_history (user_id, track_id, played_at, client) VALUES ('u', 't1', 1000, 'web'), ('u', 'gone', 2000, 'web')`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		TrackID  string  `db:"track_id"`
		Title    string  `db:"title"`
		Artist   string  `db:"artist"`
		Album    string  `db:"album"`
		ArtistID string  `db:"artist_id"`
		AlbumID  string  `db:"album_id"`
		Duration float64 `db:"duration"`
	}
	if err := d.R.SelectContext(ctx, &rows, `SELECT track_id, title, artist, album, artist_id, album_id, duration
		FROM play_history ORDER BY played_at`); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Title != "One" || rows[0].Artist != "Alpha" || rows[0].Album != "First" ||
		rows[0].ArtistID != "ar" || rows[0].AlbumID != "al" || rows[0].Duration != 201.5 {
		t.Fatalf("backfilled %+v", rows)
	}
	if rows[1].Title != "" || rows[1].Duration != 0 {
		t.Fatalf("purged track got a snapshot: %+v", rows[1])
	}
}

// Upgrading to 0010_album_artist_tag keeps the tag empty only where the effective album
// artist is the fallback to the track artist, so album-artist inference may regroup those.
func TestAlbumArtistTagMigrationBackfill(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	insert := `INSERT INTO tracks (id, library_id, path, dir, filename, suffix, size, mtime, title, album, artist, album_artist,
		album_id, artist_id, album_artist_id, compilation, created_at, updated_at) VALUES `
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_loudness`, `DROP INDEX idx_tracks_cover_hash`, `ALTER TABLE tracks DROP COLUMN cover_hash`,
		`DROP TABLE album_discs`, `DROP INDEX idx_tracks_size_missing`, `CREATE INDEX idx_tracks_missing ON tracks (missing)`,
		`ALTER TABLE albums DROP COLUMN release_date`, `DROP TABLE track_artists`, `ALTER TABLE libraries DROP COLUMN removed_at`,
		`DROP TABLE track_segments`, `ALTER TABLE tracks DROP COLUMN segment_count`, `ALTER TABLE tracks DROP COLUMN segments_sig`,
		`ALTER TABLE play_queues DROP COLUMN segments`,
		`ALTER TABLE tracks DROP COLUMN album_artist_tag`,
		`ALTER TABLE users DROP COLUMN totp_secret_enc`, `ALTER TABLE users DROP COLUMN totp_last_step`, `ALTER TABLE users DROP COLUMN app_password_enc`,
		`DROP TABLE artist_members`, `DROP TABLE artist_aliases`, `DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0010_album_artist_tag', '0011_track_segments', '0012_removed_libraries', '0013_track_artists', '0014_album_release_date', '0015_album_discs', '0016_tracks_size_index', '0017_track_cover_hash', '0018_track_loudness', '0019_user_two_factor', '0020_artist_members', '0021_default_artist_separators', '0022_artist_aliases', '0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
		`INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`,
		insert + `('own', 1, 'a/1.flac', 'a', '1.flac', 'flac', 1, 1, 'One', 'X', 'Alpha', 'Alpha', 'al', 'ar', 'ar', 0, 1, 1),
			('tag', 1, 'a/2.flac', 'a', '2.flac', 'flac', 1, 1, 'Two', 'X', 'Beta', 'Alpha', 'al', 'br', 'ar', 0, 1, 1),
			('va', 1, 'c/1.flac', 'c', '1.flac', 'flac', 1, 1, 'Three', 'Y', 'Gamma', 'Various Artists', 'va', 'gr', 'vr', 1, 1, 1)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, err := d.R.QueryxContext(ctx, `SELECT id, album_artist_tag FROM tracks`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, tag string
		if err := rows.Scan(&id, &tag); err != nil {
			t.Fatal(err)
		}
		got[id] = tag
	}
	if got["own"] != "" || got["tag"] != "Alpha" || got["va"] != "Various Artists" {
		t.Fatalf("album_artist_tag = %v", got)
	}
}

func TestMigrateRejectsNonPrefixSchema(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	if _, err := d.W.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version = '0005_daily_mixes'`); err != nil {
		t.Fatal(err)
	}
	if err := d.Migrate(ctx); err == nil {
		t.Fatal("Migrate accepted a schema with a missing migration")
	}
}

// Upgrading to 0012_removed_libraries keeps every existing library active.
func TestRemovedLibrariesMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_loudness`, `DROP INDEX idx_tracks_cover_hash`, `ALTER TABLE tracks DROP COLUMN cover_hash`,
		`DROP TABLE album_discs`, `DROP INDEX idx_tracks_size_missing`, `CREATE INDEX idx_tracks_missing ON tracks (missing)`,
		`ALTER TABLE albums DROP COLUMN release_date`, `DROP TABLE track_artists`, `ALTER TABLE libraries DROP COLUMN removed_at`,
		`ALTER TABLE users DROP COLUMN totp_secret_enc`, `ALTER TABLE users DROP COLUMN totp_last_step`, `ALTER TABLE users DROP COLUMN app_password_enc`,
		`DROP TABLE artist_members`, `DROP TABLE artist_aliases`, `DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0012_removed_libraries', '0013_track_artists', '0014_album_release_date', '0015_album_discs', '0016_tracks_size_index', '0017_track_cover_hash', '0018_track_loudness', '0019_user_two_factor', '0020_artist_members', '0021_default_artist_separators', '0022_artist_aliases', '0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
		`INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var removedAt int64
	if err := d.R.GetContext(ctx, &removedAt, `SELECT removed_at FROM libraries WHERE id = 1`); err != nil || removedAt != 0 {
		t.Fatalf("removed_at = %d, %v", removedAt, err)
	}
}

// Upgrading to 0016_tracks_size_index replaces the indexes that lead with "missing", so an
// album's tracks are found through idx_tracks_album even before any ANALYZE, and the
// moved-file lookups by size keep an index.
func TestTracksSizeIndexMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_loudness`, `DROP INDEX idx_tracks_cover_hash`, `ALTER TABLE tracks DROP COLUMN cover_hash`,
		`DROP INDEX idx_tracks_size_missing`, `CREATE INDEX idx_tracks_missing ON tracks (missing)`, `CREATE INDEX idx_tracks_missing_size ON tracks (missing, size)`,
		`ALTER TABLE users DROP COLUMN totp_secret_enc`, `ALTER TABLE users DROP COLUMN totp_last_step`, `ALTER TABLE users DROP COLUMN app_password_enc`,
		`DROP TABLE artist_members`, `DROP TABLE artist_aliases`, `DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0016_tracks_size_index', '0017_track_cover_hash', '0018_track_loudness', '0019_user_two_factor', '0020_artist_members', '0021_default_artist_separators', '0022_artist_aliases', '0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var indexes []string
	if err := d.R.SelectContext(ctx, &indexes, `SELECT name FROM sqlite_master
		WHERE type = 'index' AND tbl_name = 'tracks' AND name LIKE 'idx_tracks_%missing%' ORDER BY name`); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(indexes, []string{"idx_tracks_size_missing"}) {
		t.Fatalf("indexes = %v", indexes)
	}
	plan := func(query string) string {
		t.Helper()
		var steps []struct {
			ID      int    `db:"id"`
			Parent  int    `db:"parent"`
			NotUsed int    `db:"notused"`
			Detail  string `db:"detail"`
		}
		if err := d.R.SelectContext(ctx, &steps, `EXPLAIN QUERY PLAN `+query); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range steps {
			out = append(out, s.Detail)
		}
		return strings.Join(out, "; ")
	}
	if p := plan(`SELECT 1 FROM tracks WHERE album_id = 'al' AND missing = 0`); !strings.Contains(p, "USING INDEX idx_tracks_album") {
		t.Errorf("album tracks plan: %s", p)
	}
	if p := plan(`SELECT id FROM tracks WHERE missing = 1 AND size IN (1, 2)`); !strings.Contains(p, "USING INDEX idx_tracks_size_missing (size=? AND missing=?)") {
		t.Errorf("moved-file plan: %s", p)
	}
}

// Optimize gathers planner statistics for the tracks table.
func TestOptimize(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	if _, err := d.W.ExecContext(ctx, `INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		if _, err := d.W.ExecContext(ctx, `INSERT INTO tracks (id, library_id, path, dir, filename, suffix, size, mtime,
			title, album, artist, album_artist, album_id, artist_id, album_artist_id, created_at, updated_at)
			VALUES (?, 1, ?, 'a', 'f', 'flac', ?, 1, 'T', 'X', 'Alpha', 'Alpha', ?, 'ar', 'ar', 1, 1)`,
			fmt.Sprint("t", i), fmt.Sprint("a/", i, ".flac"), i, fmt.Sprint("al", i/10)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Optimize(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.R.GetContext(ctx, &n, `SELECT COUNT(*) FROM sqlite_stat1 WHERE tbl = 'tracks' AND idx = 'idx_tracks_album'`); err != nil || n != 1 {
		t.Fatalf("idx_tracks_album statistics = %d, %v", n, err)
	}
}

// Upgrading to 0013_track_artists links every track to its current artist and album artist,
// so artist pages keep their songs until the next full scan splits multi-valued tags.
func TestTrackArtistsMigrationBackfill(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_loudness`, `DROP INDEX idx_tracks_cover_hash`, `ALTER TABLE tracks DROP COLUMN cover_hash`,
		`DROP TABLE album_discs`, `DROP INDEX idx_tracks_size_missing`, `CREATE INDEX idx_tracks_missing ON tracks (missing)`, `CREATE INDEX idx_tracks_missing_size ON tracks (missing, size)`,
		`ALTER TABLE albums DROP COLUMN release_date`, `DROP TABLE track_artists`,
		`ALTER TABLE users DROP COLUMN totp_secret_enc`, `ALTER TABLE users DROP COLUMN totp_last_step`, `ALTER TABLE users DROP COLUMN app_password_enc`,
		`DROP TABLE artist_members`, `DROP TABLE artist_aliases`, `DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0013_track_artists', '0014_album_release_date', '0015_album_discs', '0016_tracks_size_index', '0017_track_cover_hash', '0018_track_loudness', '0019_user_two_factor', '0020_artist_members', '0021_default_artist_separators', '0022_artist_aliases', '0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
		`INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`,
		`INSERT INTO tracks (id, library_id, path, dir, filename, suffix, size, mtime, title, album, artist, album_artist,
			album_id, artist_id, album_artist_id, created_at, updated_at) VALUES
			('duet', 1, 'a/1.flac', 'a', '1.flac', 'flac', 1, 1, 'One', 'X', 'Alpha / Beta', 'Circle', 'al', 'ab', 'ci', 1, 1)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var links []struct {
		Role     string `db:"role"`
		Position int    `db:"position"`
		ArtistID string `db:"artist_id"`
		Name     string `db:"name"`
	}
	if err := d.R.SelectContext(ctx, &links, `SELECT role, position, artist_id, name FROM track_artists
		WHERE track_id = 'duet' ORDER BY role`); err != nil {
		t.Fatal(err)
	}
	if len(links) != 2 || links[0].Role != "album_artist" || links[0].ArtistID != "ci" || links[0].Name != "Circle" ||
		links[1].Role != "artist" || links[1].ArtistID != "ab" || links[1].Name != "Alpha / Beta" || links[1].Position != 0 {
		t.Fatalf("links = %+v", links)
	}
}

// Upgrading to 0017_track_cover_hash leaves existing tracks without a picture hash (the next
// scan reads it) and indexes the hash for the shared cover-art id lookup.
func TestTrackCoverHashMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_loudness`, `DROP INDEX idx_tracks_cover_hash`, `ALTER TABLE tracks DROP COLUMN cover_hash`,
		`ALTER TABLE users DROP COLUMN totp_secret_enc`, `ALTER TABLE users DROP COLUMN totp_last_step`, `ALTER TABLE users DROP COLUMN app_password_enc`,
		`DROP TABLE artist_members`, `DROP TABLE artist_aliases`, `DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0017_track_cover_hash', '0018_track_loudness', '0019_user_two_factor', '0020_artist_members', '0021_default_artist_separators', '0022_artist_aliases', '0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
		`INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`,
		`INSERT INTO tracks (id, library_id, path, dir, filename, suffix, size, mtime, title, album, artist, album_artist,
			album_id, artist_id, album_artist_id, has_cover, created_at, updated_at) VALUES
			('t1', 1, 'a/1.flac', 'a', '1.flac', 'flac', 1, 1, 'One', 'X', 'Alpha', 'Alpha', 'al', 'ar', 'ar', 1, 1, 1)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := d.R.GetContext(ctx, &hash, `SELECT cover_hash FROM tracks WHERE id = 't1'`); err != nil || hash != "" {
		t.Fatalf("cover_hash = %q, %v", hash, err)
	}
	var n int
	if err := d.R.GetContext(ctx, &n, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_tracks_cover_hash'`); err != nil || n != 1 {
		t.Fatalf("idx_tracks_cover_hash: %d, %v", n, err)
	}
}

// Upgrading to 0027_bookmark_deletions keeps bookmarks, queues and playlists as they are and
// starts without deletions, which go with their track and user.
func TestBookmarkDeletionsMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	exec := func(stmts ...string) {
		t.Helper()
		for _, stmt := range stmts {
			if _, err := d.W.ExecContext(ctx, stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
	}
	exec(`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`INSERT INTO libraries (id, name, path, created_at, updated_at) VALUES (1, 'Music', '/path/to/music', 1, 1)`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1), ('v', 'v', 'x', 1, 1)`,
		`INSERT INTO tracks (id, library_id, path, dir, filename, suffix, size, mtime, title, album, artist, album_artist,
			album_id, artist_id, album_artist_id, created_at, updated_at) VALUES
			('t1', 1, 'a/1.mp3', 'a', '1.mp3', 'mp3', 1, 1, 'One', 'X', 'Alpha', 'Alpha', 'al', 'ar', 'ar', 1, 1)`,
		`INSERT INTO bookmarks (user_id, track_id, position_ms, comment, created_at, updated_at) VALUES ('u', 't1', 61000, 'note', 5, 6)`,
		`INSERT INTO play_queues (user_id, track_ids, segments, current_id, current_index, position_ms, changed_by, updated_at)
			VALUES ('u', '["t1"]', '[0]', 't1', 0, 42000, 'phone', 7)`,
		`INSERT INTO playlists (id, name, owner_id, created_at, updated_at) VALUES ('p', 'Mix', 'u', 1, 8)`,
		`INSERT INTO playlist_tracks (playlist_id, position, track_id) VALUES ('p', 0, 't1'), ('p', 1, 't1')`)
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		`SELECT position_ms || ' ' || comment || ' ' || created_at || ' ' || updated_at FROM bookmarks`:                          "61000 note 5 6",
		`SELECT track_ids || ' ' || current_id || ' ' || position_ms || ' ' || changed_by || ' ' || updated_at FROM play_queues`: `["t1"] t1 42000 phone 7`,
		`SELECT name || ' ' || updated_at || ' ' || (SELECT COUNT(*) FROM playlist_tracks) FROM playlists`:                       "Mix 8 2",
		`SELECT COUNT(*) || '' FROM bookmark_deletions`:                                                                          "0",
	} {
		var got string
		if err := d.R.GetContext(ctx, &got, query); err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", query, got, err, want)
		}
	}

	exec(`INSERT INTO bookmark_deletions (user_id, track_id, deleted_at) VALUES ('u', 't1', 9), ('v', 't1', 9)`,
		`DELETE FROM users WHERE id = 'v'`)
	var left []string
	if err := d.R.SelectContext(ctx, &left, `SELECT user_id FROM bookmark_deletions`); err != nil || !slices.Equal(left, []string{"u"}) {
		t.Fatalf("after deleting a user: %v, %v", left, err)
	}
	exec(`DELETE FROM tracks WHERE id = 't1'`)
	if err := d.R.SelectContext(ctx, &left, `SELECT user_id FROM bookmark_deletions`); err != nil || len(left) != 0 {
		t.Fatalf("after deleting the track: %v, %v", left, err)
	}
}

// Upgrading to 0028_session_device keeps everyone signed in: sessions stay as they are, without a
// device name.
func TestSessionDeviceMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1)`,
		`INSERT INTO sessions (token_hash, user_id, user_agent, ip, created_at, last_seen_at, expires_at)
			VALUES ('synthetic-hash', 'u', 'Example/1.0', '192.0.2.1', 5, 6, 7)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := d.R.GetContext(ctx, &got, `SELECT token_hash || ' ' || user_id || ' ' || user_agent || ' ' || ip || ' ' || created_at || ' ' ||
		last_seen_at || ' ' || expires_at || ' [' || device_name || ']' FROM sessions`); err != nil ||
		got != "synthetic-hash u Example/1.0 192.0.2.1 5 6 7 []" {
		t.Fatalf("session after the upgrade: %q, %v", got, err)
	}
}

// Upgrading to 0030_annotation_changes keeps every star and rating. A star dates its last change; the rest is unknown.
func TestAnnotationChangesMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1)`,
		`INSERT INTO annotations (user_id, item_type, item_id, starred_at, rating, play_count, played_at) VALUES
			('u', 'track', 'a', 500, 4, 3, 2000), ('u', 'album', 'b', NULL, 2, 0, 0)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := d.R.SelectContext(ctx, &got, `SELECT item_id || ' ' || COALESCE(starred_at, '-') || ' ' || star_changed_at || ' ' ||
		rating || ' ' || rating_changed_at || ' ' || play_count || ' ' || played_at FROM annotations ORDER BY item_id`); err != nil ||
		!slices.Equal(got, []string{"a 500 500 4 0 3 2000", "b - 0 2 0 0 0"}) {
		t.Fatalf("annotations after the upgrade: %q, %v", got, err)
	}
}

// Upgrading to 0029_user_preferences changes nothing for the users there are: nobody has saved a preference.
func TestUserPreferencesMigration(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	exec := func(stmts ...string) {
		t.Helper()
		for _, stmt := range stmts {
			if _, err := d.W.ExecContext(ctx, stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
	}
	rows := func(table string) (n int) {
		t.Helper()
		if err := d.R.GetContext(ctx, &n, `SELECT COUNT(*) FROM `+table); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec(`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1)`)
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if users, prefs := rows("users"), rows("user_preferences"); users != 1 || prefs != 0 {
		t.Fatalf("%d users and %d preferences after the upgrade", users, prefs)
	}
	exec(`INSERT INTO user_preferences VALUES ('u', 1, 10, 1, 5)`, `DELETE FROM users WHERE id = 'u'`)
	if n := rows("user_preferences"); n != 0 {
		t.Fatalf("%d preferences left of a deleted user", n)
	}
}
