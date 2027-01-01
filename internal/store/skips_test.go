package store_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"rainy/internal/db/dbtest"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// skippedTracks lists the tracks of the user's skips that no later play makes up for.
func skippedTracks(t *testing.T, s *store.Store, userID string) []string {
	t.Helper()
	skips, err := s.SkipsSincePlayed(ctx, userID, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := ids(skips, func(sk store.Skip) string { return sk.TrackID })
	slices.Sort(out)
	return out
}

// A skip is kept for its user only, made up for by a later play, and changes nothing a play
// changes. Unknown, hidden and program tracks are not recorded, and old skips are deleted.
func TestSkips(t *testing.T) {
	s := newStore(t)
	lib, hidden := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", genre: "Rock", duration: 200},
		trk{path: "a/2.flac", title: "Two", artist: "Alpha", album: "A", genre: "Rock", duration: 200},
		trk{path: "talk/1.flac", title: "Episode", artist: "Host", album: "Show", duration: 900},
	)
	there := upsert(t, s, hidden.ID, trk{path: "b/1.flac", title: "There", artist: "Beta", album: "B"})[0]
	if err := s.AddProgramFolder(ctx, lib.ID, "talk"); err != nil {
		t.Fatal(err)
	}
	u, other := listener(t, s, "u"), listener(t, s, "other")
	now := util.NowMs()
	skip := func(userID, trackID string, at int64) {
		t.Helper()
		if err := s.RecordSkip(ctx, userID, trackID, at); err != nil {
			t.Fatal(err)
		}
	}

	play(t, s, u.ID, ts[0].ID, now-5000, "web")
	before, err := s.ListeningTotals(ctx, u.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	skip(u.ID, ts[0].ID, now-9000) // played again since
	skip(u.ID, ts[1].ID, now-9000)
	skip(u.ID, ts[1].ID, 0)
	skip(u.ID, ts[2].ID, 0)
	if got, want := skippedTracks(t, s, u.ID), []string{ts[1].ID, ts[1].ID}; !slices.Equal(got, want) {
		t.Fatalf("skips %v, want Two twice", got)
	}
	if got := skippedTracks(t, s, other.ID); len(got) != 0 {
		t.Fatalf("another user sees the skips %v", got)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM track_skips WHERE track_id = ?`, ts[2].ID); n != 0 {
		t.Fatalf("%d skips of a program episode", n)
	}

	scoped := store.WithLibraryScope(ctx, []int64{lib.ID})
	if err := s.RecordSkip(scoped, u.ID, there.ID, 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("skipping a hidden track: %v", err)
	}
	if err := s.RecordSkip(ctx, u.ID, "nope", 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("skipping an unknown track: %v", err)
	}

	after, err := s.ListeningTotals(ctx, u.ID, 0, 0)
	if err != nil || after != before || after.Plays != 1 {
		t.Fatalf("totals %+v after the skips, %+v before, %v", after, before, err)
	}
	if _, plays, err := s.ListPlays(ctx, u.ID, 0, 0, 0, 10); err != nil || plays != 1 {
		t.Fatalf("history has %d plays, %v", plays, err)
	}
	if tr, err := s.GetTrack(ctx, ts[1].ID, u.ID); err != nil || tr.PlayCount != 0 || tr.PlayedAt != 0 {
		t.Fatalf("the skipped song has %d plays, last at %d, %v", tr.PlayCount, tr.PlayedAt, err)
	}

	// Old skips go with the next skip of anyone, and at startup.
	old := now - store.SkipKeep.Milliseconds() - time.Hour.Milliseconds()
	if _, err := s.DB().W.ExecContext(ctx, `UPDATE track_skips SET skipped_at = ? WHERE skipped_at = ?`, old, now-9000); err != nil {
		t.Fatal(err)
	}
	skip(other.ID, ts[1].ID, 0)
	if n := count(t, s, `SELECT COUNT(*) FROM track_skips`); n != 2 {
		t.Fatalf("%d skips left, want the 2 recent ones", n)
	}
	if _, err := s.DB().W.ExecContext(ctx, `UPDATE track_skips SET skipped_at = ? WHERE user_id = ?`, old, other.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneSkips(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM track_skips`); n != 1 {
		t.Fatalf("%d skips left after pruning, want 1", n)
	}
}

// Skips follow a track that adopts another one's file, and go with their track or user.
func TestSkipsFollowTracksAndUsers(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "old/1.flac", title: "Song", artist: "Alpha", album: "A", duration: 100},
		trk{path: "new/1.flac", title: "Song", artist: "Alpha", album: "A", duration: 100},
		trk{path: "c/1.flac", title: "Purged", artist: "Beta", album: "B", duration: 100},
	)
	u, leaving := listener(t, s, "u"), listener(t, s, "leaving")
	for _, x := range []struct{ user, track string }{{u.ID, ts[0].ID}, {u.ID, ts[1].ID}, {u.ID, ts[2].ID}, {leaving.ID, ts[1].ID}} {
		if err := s.RecordSkip(ctx, x.user, x.track, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MarkTracksMissing(ctx, []string{ts[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptFile(ctx, ts[0].ID, ts[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTracks(ctx, []string{ts[2].ID}); err != nil {
		t.Fatal(err)
	}
	if got, want := skippedTracks(t, s, u.ID), []string{ts[0].ID, ts[0].ID}; !slices.Equal(got, want) {
		t.Fatalf("skips %v, want both of the kept track", got)
	}
	if err := s.DeleteUser(ctx, leaving.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM track_skips WHERE user_id = ?`, leaving.ID); n != 0 {
		t.Fatalf("%d skips of a deleted user", n)
	}
}

// Recommendations count a play of a suggested song half; the report counts every play once,
// and a play of unknown origin is worth as much as a chosen one.
func TestListeningFavorites(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", genre: "Rock"},
		trk{path: "b/1.flac", title: "Two", artist: "Beta", album: "B", genre: "Jazz"},
		trk{path: "c/1.flac", title: "Three", artist: "Gamma", album: "C", genre: "Folk"},
	)
	u := listener(t, s, "u")
	for i, p := range []struct {
		track  int
		origin string
	}{
		{0, model.PlayOriginAuto}, {0, model.PlayOriginMix}, {0, model.PlayOriginPicks}, {0, model.PlayOriginAuto}, {0, model.PlayOriginAuto},
		{1, model.PlayOriginUser}, {1, model.PlayOriginUnknown}, {1, model.PlayOriginUser},
		{2, model.PlayOriginUnknown}, {2, model.PlayOriginUser},
	} {
		if err := s.RecordPlay(ctx, u.ID, ts[p.track].ID, int64(1000+i), "web", p.origin); err != nil {
			t.Fatal(err)
		}
	}
	names := func(list func(kind string) ([]store.ListeningTopItem, error), kind string) []string {
		t.Helper()
		items, err := list(kind)
		if err != nil {
			t.Fatal(err)
		}
		return ids(items, func(it store.ListeningTopItem) string { return it.Name })
	}
	report := func(kind string) ([]store.ListeningTopItem, error) { return s.ListeningTop(ctx, u.ID, kind, 0, 0, 10) }
	favorites := func(kind string) ([]store.ListeningTopItem, error) {
		return s.ListeningFavorites(ctx, u.ID, kind, 0, 0, 10)
	}
	if got, want := names(report, store.TopArtists), []string{"Alpha", "Beta", "Gamma"}; !reflect.DeepEqual(got, want) {
		t.Errorf("report artists %v, want %v", got, want)
	}
	if got, want := names(favorites, store.TopArtists), []string{"Beta", "Alpha", "Gamma"}; !reflect.DeepEqual(got, want) {
		t.Errorf("favorite artists %v, want %v", got, want)
	}
	if got, want := names(favorites, store.TopGenres), []string{"Jazz", "Rock", "Folk"}; !reflect.DeepEqual(got, want) {
		t.Errorf("favorite genres %v, want %v", got, want)
	}
}

// Upgrading to 0023_play_origin_and_skips keeps every play, with an unknown origin.
func TestPlayOriginMigration(t *testing.T) {
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE track_skips`, `ALTER TABLE play_history DROP COLUMN origin`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`, `ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`ALTER TABLE track_loudness DROP COLUMN sound_start`, `ALTER TABLE track_loudness DROP COLUMN sound_rise`,
		`ALTER TABLE track_loudness DROP COLUMN sound_fall`, `ALTER TABLE track_loudness DROP COLUMN sound_end`,
		`ALTER TABLE tracks DROP COLUMN search_readings`, `ALTER TABLE albums DROP COLUMN search_readings`, `ALTER TABLE artists DROP COLUMN search_readings`,
		`DELETE FROM schema_migrations WHERE version IN ('0023_play_origin_and_skips', '0024_search_readings', '0025_track_sound_span', '0026_play_reports')`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1)`,
		`INSERT INTO play_history (user_id, track_id, played_at, client, title, artist_id, duration) VALUES
			('u', 't1', 1000, 'web', 'One', 'ar', 200), ('u', 't1', 2000, 'Phone app', 'One', 'ar', 200)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := store.New(d)
	if n := count(t, s, `SELECT COUNT(*) FROM play_history WHERE origin = '' AND title = 'One'`); n != 2 {
		t.Fatalf("%d plays with an unknown origin, want 2", n)
	}
	items, err := s.ListeningFavorites(ctx, "u", store.TopTracks, 0, 0, 10)
	if err != nil || len(items) != 1 || items[0].Plays != 2 {
		t.Fatalf("favorites %+v, %v", items, err)
	}
	if got := skippedTracks(t, s, "u"); len(got) != 0 {
		t.Fatalf("skips after the upgrade: %v", got)
	}
}
