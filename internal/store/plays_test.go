package store_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"rainy/internal/db/dbtest"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

type storedPlay struct {
	TrackID  string  `db:"track_id"`
	PlayedAt int64   `db:"played_at"`
	Client   string  `db:"client"`
	Origin   string  `db:"origin"`
	Listened float64 `db:"listened"`
}

func storedPlays(t *testing.T, s *store.Store, userID string) []storedPlay {
	t.Helper()
	var out []storedPlay
	if err := s.DB().R.Select(&out, `SELECT track_id, played_at, client, origin, listened FROM play_history WHERE user_id = ? ORDER BY id`, userID); err != nil {
		t.Fatal(err)
	}
	return out
}

func playCount(t *testing.T, s *store.Store, userID, trackID string) int {
	t.Helper()
	tr, err := s.GetTrack(ctx, trackID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return tr.PlayCount
}

// Reports with the same id are one play of one user: the longest listening counts, an undecided
// report may still become a play or a skip, and a decided one keeps its result.
func TestReportPlayRepeats(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", duration: 200},
		trk{path: "a/2.flac", title: "Two", artist: "Alpha", album: "A", duration: 200},
	)
	u, other := listener(t, s, "u"), listener(t, s, "other")
	at := util.NowMs() - 60_000
	report := func(userID, id, trackID string, listened float64, end, want string, isNew bool) {
		t.Helper()
		r, err := s.ReportPlay(ctx, userID, "Phone app", model.PlayReport{ID: id, TrackID: trackID, StartedAt: at,
			Listened: listened, End: end, Origin: model.PlayOriginMix})
		if err != nil {
			t.Fatal(err)
		}
		if r.Result != want || r.New != isNew {
			t.Fatalf("report %s (%v s, %q) = %+v, want %s, new %v", id, listened, end, r, want, isNew)
		}
	}
	const none, played, skipped = model.PlayResultNone, model.PlayResultPlayed, model.PlayResultSkipped

	// Undecided, then a play; repeats change nothing but the time listened.
	report(u.ID, "p1", ts[0].ID, 40, "", none, false)
	report(u.ID, "p1", ts[0].ID, 110, "", played, true)
	report(u.ID, "p1", ts[0].ID, 183.4, model.PlayEndNext, played, false)
	report(u.ID, "p1", ts[0].ID, 5, model.PlayEndNext, played, false)
	want := storedPlay{TrackID: ts[0].ID, PlayedAt: at, Client: "Phone app", Origin: model.PlayOriginMix, Listened: 183.4}
	if got := storedPlays(t, s, u.ID); len(got) != 1 || got[0] != want {
		t.Fatalf("history %+v, want %+v", got, want)
	}
	if n := playCount(t, s, u.ID, ts[0].ID); n != 1 {
		t.Fatalf("play count %d", n)
	}

	// Undecided, then a skip, at the time the song was playing. More listening does not undo it.
	report(u.ID, "p2", ts[1].ID, 3, "", none, false)
	report(u.ID, "p2", ts[1].ID, 2, model.PlayEndNext, skipped, false)
	report(u.ID, "p2", ts[1].ID, 150, model.PlayEndNext, skipped, false)
	if n := count(t, s, `SELECT COUNT(*) FROM track_skips WHERE user_id = ? AND track_id = ? AND skipped_at = ?`, u.ID, ts[1].ID, at); n != 1 {
		t.Fatalf("%d skips, want 1 at the start of the song", n)
	}

	// An earlier, longer report keeps a later "next" from being a skip.
	report(u.ID, "p3", ts[1].ID, 45, "", none, false)
	report(u.ID, "p3", ts[1].ID, 2, model.PlayEndNext, none, false)

	// The id is the user's own.
	report(other.ID, "p1", ts[0].ID, 150, model.PlayEndFinished, played, true)
	if n := playCount(t, s, other.ID, ts[0].ID); n != 1 {
		t.Fatalf("other user's play count %d", n)
	}
}

func TestReportPlayAtOnce(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", duration: 200},
		trk{path: "a/2.flac", title: "Two", artist: "Alpha", album: "A", duration: 200},
		trk{path: "a/3.flac", title: "Three", artist: "Alpha", album: "A", duration: 200},
	)
	u := listener(t, s, "u")
	now := util.NowMs()
	const senders = 12
	var wg sync.WaitGroup
	var mu sync.Mutex
	created := map[string]int{}
	for i := range senders {
		wg.Go(func() {
			long, err := s.ReportPlay(ctx, u.ID, "web", model.PlayReport{ID: "long", TrackID: ts[0].ID, StartedAt: now, Listened: 120 + float64(i)})
			short, err2 := s.ReportPlay(ctx, u.ID, "web", model.PlayReport{ID: "short", TrackID: ts[1].ID, StartedAt: now, Listened: 2, End: model.PlayEndNext})
			timed, err3 := s.RecordPlayOnce(ctx, u.ID, ts[2].ID, now, now, "web", "")
			if err := errors.Join(err, err2, err3); err != nil {
				t.Error(err)
				return
			}
			if long.Result != model.PlayResultPlayed || short.Result != model.PlayResultSkipped {
				t.Errorf("results %s and %s", long.Result, short.Result)
			}
			mu.Lock()
			defer mu.Unlock()
			if long.New {
				created["long"]++
			}
			if timed {
				created["timed"]++
			}
		})
	}
	wg.Wait()
	if created["long"] != 1 || created["timed"] != 1 {
		t.Fatalf("new plays %v, want one each", created)
	}
	plays := storedPlays(t, s, u.ID)
	if len(plays) != 2 || plays[0].Listened+plays[1].Listened != 120+senders-1 {
		t.Fatalf("history %+v", plays)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM track_skips`); n != 1 {
		t.Fatalf("%d skips, want 1", n)
	}
}

// A song that is missing from the index or outside the user's libraries leaves nothing behind, so
// its report can be sent again once the song is there.
func TestReportPlayUnknownSong(t *testing.T) {
	s := newStore(t)
	lib, hidden := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	there := upsert(t, s, hidden.ID, trk{path: "b/1.flac", title: "There", artist: "Beta", album: "B", duration: 200})[0]
	u := listener(t, s, "u")
	scoped := store.WithLibraryScope(ctx, []int64{lib.ID})
	report := func(ctx context.Context, trackID string) error {
		_, err := s.ReportPlay(ctx, u.ID, "web", model.PlayReport{ID: "p", TrackID: trackID, StartedAt: 1000, Listened: 5})
		return err
	}
	for _, err := range []error{report(ctx, "nope"), report(scoped, there.ID)} {
		if !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("err %v, want not found", err)
		}
	}
	if n := count(t, s, `SELECT COUNT(*) FROM play_reports`); n != 0 {
		t.Fatalf("%d reports kept", n)
	}
	if err := report(ctx, there.ID); err != nil {
		t.Fatal(err)
	}
}

// A play sent with its start time counts once per user, song and time, also when the time lies
// ahead of the server's clock; plays without one always count.
func TestRecordPlayOnce(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", duration: 200},
		trk{path: "a/2.flac", title: "Two", artist: "Alpha", album: "A", duration: 200},
	)
	u, other := listener(t, s, "u"), listener(t, s, "other")
	once := func(userID, trackID string, at, reported int64, want bool) {
		t.Helper()
		got, err := s.RecordPlayOnce(ctx, userID, trackID, at, reported, "web", "")
		if err != nil || got != want {
			t.Fatalf("recorded %v, %v; want %v", got, err, want)
		}
	}
	once(u.ID, ts[0].ID, 1000, 1000, true)
	once(u.ID, ts[0].ID, 1000, 1000, false)
	once(u.ID, ts[0].ID, 1001, 1001, true)
	once(u.ID, ts[1].ID, 1000, 1000, true)
	once(other.ID, ts[0].ID, 1000, 1000, true)
	once(u.ID, ts[0].ID, 5000, 9000, true)
	once(u.ID, ts[0].ID, 6000, 9000, false)
	play(t, s, u.ID, ts[1].ID, 1000, "web")
	play(t, s, u.ID, ts[1].ID, 1000, "web")
	if a, b := playCount(t, s, u.ID, ts[0].ID), playCount(t, s, u.ID, ts[1].ID); a != 3 || b != 3 {
		t.Fatalf("play counts %d and %d, want 3 and 3", a, b)
	}
}

// Undecided reports follow a song that takes over another one's data, and are deleted with old skips.
func TestPlayReportsAdoptedAndPruned(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID,
		trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", duration: 200},
		trk{path: "a/1.mp3", title: "One", artist: "Alpha", album: "A", duration: 200},
	)
	u := listener(t, s, "u")
	if _, err := s.ReportPlay(ctx, u.ID, "web", model.PlayReport{ID: "p", TrackID: ts[0].ID, StartedAt: 1000, Listened: 5}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkTracksMissing(ctx, []string{ts[1].ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptFile(ctx, ts[1].ID, ts[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM play_reports WHERE track_id = ?`, ts[1].ID); n != 1 {
		t.Fatalf("%d reports on the song that is left, want 1", n)
	}

	old := util.NowMs() - store.SkipKeep.Milliseconds() - 1000
	if _, err := s.DB().W.Exec(`UPDATE play_reports SET updated_at = ?`, old); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneSkips(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM play_reports`); n != 0 {
		t.Fatalf("%d old reports left", n)
	}
}

// Upgrading to 0026_play_reports keeps every play, two at the same time included, with an unknown
// time listened; none of them is taken for a repeat of a play reported later.
func TestPlayReportsMigration(t *testing.T) {
	d := dbtest.New(t)
	for _, stmt := range []string{
		`ALTER TABLE annotations DROP COLUMN star_changed_at`, `ALTER TABLE annotations DROP COLUMN rating_changed_at`, `DELETE FROM schema_migrations WHERE version = '0030_annotation_changes'`,
		`DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version = '0029_user_preferences'`,
		`ALTER TABLE sessions DROP COLUMN device_name`, `DELETE FROM schema_migrations WHERE version = '0028_session_device'`,
		`DROP TABLE bookmark_deletions`, `DELETE FROM schema_migrations WHERE version = '0027_bookmark_deletions'`,
		`DROP TABLE play_reports`, `DROP INDEX idx_play_history_report`,
		`ALTER TABLE play_history DROP COLUMN report_key`, `ALTER TABLE play_history DROP COLUMN listened`,
		`DELETE FROM schema_migrations WHERE version = '0026_play_reports'`,
		`INSERT INTO users (id, username, password_enc, created_at, updated_at) VALUES ('u', 'u', 'x', 1, 1)`,
		`INSERT INTO play_history (user_id, track_id, played_at, client, origin, title, artist_id, duration) VALUES
			('u', 't1', 1000, 'web', 'user', 'One', 'ar', 200), ('u', 't1', 1000, 'web', 'user', 'One', 'ar', 200),
			('u', 't1', 2000, 'Phone app', '', 'One', 'ar', 200)`,
		`INSERT INTO annotations (user_id, item_type, item_id, play_count, played_at) VALUES ('u', 'track', 't1', 3, 2000)`,
	} {
		if _, err := d.W.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := store.New(d)
	web := storedPlay{TrackID: "t1", PlayedAt: 1000, Client: "web", Origin: model.PlayOriginUser}
	want := []storedPlay{web, web, {TrackID: "t1", PlayedAt: 2000, Client: "Phone app"}}
	if plays := storedPlays(t, s, "u"); !slices.Equal(plays, want) {
		t.Fatalf("history after the upgrade %+v, want %+v", plays, want)
	}
	if n := count(t, s, `SELECT play_count FROM annotations WHERE item_id = 't1'`); n != 3 {
		t.Fatalf("play count %d", n)
	}

	lib := newLibrary(t, s, t.TempDir())
	tr := upsert(t, s, lib.ID, trk{path: "a/1.flac", title: "One", artist: "Alpha", album: "A", duration: 200})[0]
	if _, err := d.W.Exec(`UPDATE play_history SET track_id = ?`, tr.ID); err != nil {
		t.Fatal(err)
	}
	if recorded, err := s.RecordPlayOnce(ctx, "u", tr.ID, 1000, 1000, "web", ""); err != nil || !recorded {
		t.Fatalf("a play at the time of an earlier one: recorded %v, %v", recorded, err)
	}
}
