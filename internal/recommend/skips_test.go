package recommend

import (
	"math"
	"testing"
	"time"
)

// skip records a skip straight in the database: the test's clock is fixed, and RecordSkip
// prunes by the real one.
func (e *env) skip(title string, ago time.Duration) {
	e.t.Helper()
	if _, err := e.st.DB().W.ExecContext(ctx, `INSERT INTO track_skips (user_id, track_id, skipped_at) VALUES (?, ?, ?)`,
		e.u.ID, e.ids[title], e.now.Add(-ago).UnixMilli()); err != nil {
		e.t.Fatal(err)
	}
}

// One skip costs a song less than a rating of two stars, more skips cost more up to a limit
// below the penalty of a recent play, and all of it fades. A play after the skips makes up
// for them, one before does not.
func TestSkipPenalties(t *testing.T) {
	e := newEnv(t, library)
	e.skip("Alpha 1", time.Hour)
	for i := range 3 {
		e.skip("Alpha 2", time.Duration(i+1)*time.Hour)
	}
	e.skip("Alpha 3", 30*day)
	for range 40 {
		e.skip("Alpha 4", time.Hour)
	}
	e.skip("Beta 1", 2*day)
	e.play("Beta 1", day)
	e.play("Beta 2", 2*day)
	e.skip("Beta 2", day)
	got, err := e.svc.skipPenalties(ctx, e.u.ID, e.now)
	if err != nil {
		t.Fatal(err)
	}
	near := func(title string, want float64) {
		t.Helper()
		if math.Abs(got[e.ids[title]]-want) > 0.003 {
			t.Errorf("%s loses %.3f, want %.3f", title, got[e.ids[title]], want)
		}
	}
	near("Alpha 1", 0.1)
	near("Alpha 2", 0.3)
	near("Alpha 3", 0.05)
	near("Alpha 4", 0.5)
	near("Beta 1", 0)
	near("Beta 2", 0.098)
	if skipCost >= 0.15 {
		t.Error("one skip costs as much as a rating of two stars")
	}
	if skipCostMax >= dailyPlan.offered[0] || skipCostMax >= 1 {
		t.Error("skips outweigh a song played or offered yesterday")
	}
}

// Skipped songs come after songs like them that were not, in a mix and in Rediscover, but a
// library with nothing else still offers them.
func TestSkippedSongsComeLater(t *testing.T) {
	e := newEnv(t, library)
	for _, title := range []string{"Beta 1", "Beta 2", "Gamma 1", "Gamma 2"} {
		e.skip(title, time.Hour)
	}
	mix, err := e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 6})
	if err != nil || len(mix) != 6 {
		t.Fatalf("mix %v %v", trackTitles(mix), err)
	}
	for _, tr := range mix {
		if tr.Title == "Beta 1" || tr.Title == "Beta 2" || tr.Title == "Gamma 1" || tr.Title == "Gamma 2" {
			t.Errorf("the mix %v picked %s, skipped an hour ago, over the artist's other songs", trackTitles(mix), tr.Title)
		}
	}
	if mix, err = e.svc.Mix(ctx, e.u.ID, MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 25}); err != nil || len(mix) != 25 {
		t.Fatalf("a mix of the whole library has %d songs, want 25, %v", len(mix), err)
	}

	for _, title := range []string{"Delta 1", "Delta 2", "Delta 3"} {
		e.play(title, 60*day)
		e.play(title, 61*day)
	}
	e.skip("Delta 2", time.Hour)
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil || len(picks.Rediscover) != 3 {
		t.Fatalf("rediscover %v %v", trackTitles(picks.Rediscover), err)
	}
	if last := picks.Rediscover[2].Title; last != "Delta 2" {
		t.Errorf("rediscover %v, want the skipped Delta 2 last", trackTitles(picks.Rediscover))
	}
}
