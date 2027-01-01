package recommend

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

// unwanted makes the last n songs of each artist long or instrumental by turns and returns their ids.
func (e *env) unwanted(songs, n int) []string {
	e.t.Helper()
	var ids []string
	for title, id := range e.ids {
		var artist string
		var number int
		if _, err := fmt.Sscanf(title, "%s %d", &artist, &number); err != nil {
			e.t.Fatal(err)
		}
		if number <= songs-n {
			continue
		}
		change := `UPDATE tracks SET duration = 600 WHERE id = ?`
		if number%2 == 0 {
			change = `UPDATE tracks SET title = title || ' (Instrumental)' WHERE id = ?`
		}
		if _, err := e.st.DB().W.Exec(change, id); err != nil {
			e.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func (e *env) prefer(long, instrumentals bool) {
	e.t.Helper()
	if _, err := e.st.UpdatePreferences(ctx, e.u.ID, store.PreferencesPatch{SkipLongTracks: &long, SkipInstrumentals: &instrumentals}); err != nil {
		e.t.Fatal(err)
	}
}

func countIn(ts []model.Track, ids []string) (n int) {
	for _, t := range ts {
		if slices.Contains(ids, t.ID) {
			n++
		}
	}
	return n
}

func (e *env) shelves() map[string][]model.Track {
	e.t.Helper()
	daily, err := e.svc.Daily(ctx, e.u.ID, time.UTC)
	if err != nil {
		e.t.Fatal(err)
	}
	weekly, err := e.svc.Weekly(ctx, e.u.ID, time.UTC)
	if err != nil {
		e.t.Fatal(err)
	}
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return map[string][]model.Track{"daily": daily.Tracks, "weekly": weekly.Tracks, "quick": picks.Quick, "tryNew": picks.TryNew,
		"rediscover": picks.Rediscover, "onRepeat": picks.OnRepeat}
}

// Half of the songs are long or instrumental, and the user has played some of either kind.
func halfUnwanted(t *testing.T) (*env, []string) {
	e := newEnv(t, sized(20)) // songs 11 to 20 of each artist
	unwanted := e.unwanted(20, 10)
	const day = 24 * time.Hour
	for _, n := range []int{1, 2, 19, 20} {
		for _, ago := range []time.Duration{40 * day, 41 * day} {
			e.play(fmt.Sprintf("Alpha %d", n), ago)
		}
	}
	for i := range 20 {
		e.play("Beta 19", time.Duration(i+1)*time.Hour)
	}
	return e, unwanted
}

// Without a word from the user, recommendations leave out long songs and instrumental versions and are as full as ever.
// What the user has on repeat is what they played, whatever it is.
func TestRecommendationsLeaveOutUnwanted(t *testing.T) {
	e, unwanted := halfUnwanted(t)
	got := e.shelves()
	for name, size := range map[string]int{"daily": DailySize, "weekly": WeeklySize, "quick": PicksSize, "rediscover": 2} {
		if n := countIn(got[name], unwanted); n != 0 || len(got[name]) != size {
			t.Errorf("%s: %d songs, %d of them unwanted: %v", name, len(got[name]), n, trackTitles(got[name]))
		}
	}
	if len(got["tryNew"]) == 0 || countIn(got["tryNew"], unwanted) != 0 {
		t.Errorf("try new: %v", trackTitles(got["tryNew"]))
	}
	if titles := trackTitles(got["onRepeat"]); !slices.Equal(titles, []string{"Beta 19"}) {
		t.Errorf("on repeat: %v", titles)
	}
}

func TestRecommendationsFollowEachPreference(t *testing.T) {
	for _, c := range []struct{ long, instrumentals bool }{{true, false}, {false, true}, {false, false}} {
		e, _ := halfUnwanted(t)
		e.prefer(c.long, c.instrumentals)
		var long, instrumental int
		for name, ts := range e.shelves() {
			for _, tr := range ts {
				if name == "onRepeat" {
					continue
				}
				if tr.Duration >= 600 {
					long++
				}
				if strings.HasSuffix(tr.Title, "(Instrumental)") {
					instrumental++
				}
			}
		}
		if (long == 0) != c.long || (instrumental == 0) != c.instrumentals {
			t.Errorf("%+v: %d long and %d instrumental songs", c, long, instrumental)
		}
	}
}

// Where the other songs run out, the unwanted ones follow them. The shelves that are often short stay so, unless they
// would be empty.
func TestRecommendationsFillUpWithUnwanted(t *testing.T) {
	e := newEnv(t, sized(12)) // 72 songs
	unwanted := e.unwanted(12, 11)
	const day = 24 * time.Hour
	for _, title := range []string{"Alpha 1", "Alpha 12"} {
		e.play(title, 40*day)
		e.play(title, 41*day)
	}
	got := e.shelves()
	for name, size := range map[string]int{"daily": DailySize, "weekly": WeeklySize, "quick": PicksSize} {
		ts := got[name]
		wanted := len(ts) - countIn(ts, unwanted)
		if len(ts) != size || wanted == 0 || countIn(ts[:wanted], unwanted) != 0 {
			t.Errorf("%s: %d songs, %v", name, len(ts), trackTitles(ts))
		}
	}
	if titles := trackTitles(got["rediscover"]); !slices.Equal(titles, []string{"Alpha 1"}) {
		t.Errorf("rediscover: %v", titles)
	}

	e.play("Alpha 1", time.Hour) // no longer one to rediscover
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ids := trackIDs(picks.Rediscover); !slices.Equal(ids, []string{e.ids["Alpha 12"]}) {
		t.Errorf("rediscover with nothing else: %v", trackTitles(picks.Rediscover))
	}
}

// The only songs not left out are by a disliked artist.
func TestTryNewOffersUnwantedRatherThanNothing(t *testing.T) {
	e := newEnv(t, library)
	if _, err := e.st.DB().W.Exec(`UPDATE tracks SET duration = 900 WHERE artist NOT IN ('Alpha', 'Zeta')`); err != nil {
		t.Fatal(err)
	}
	for n := range 6 {
		for i := range 4 {
			e.play(fmt.Sprintf("Alpha %d", n+1), time.Duration(i+1)*time.Hour)
		}
	}
	if err := e.st.SetRating(ctx, e.u.ID, "track", e.ids["Zeta 1"], 1); err != nil {
		t.Fatal(err)
	}
	picks, err := e.svc.Picks(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := artistsOf(picks.TryNew); !maps.Equal(got, map[string]int{"Beta": 1, "Gamma": 1, "Delta": 1, "Epsilon": 1}) {
		t.Errorf("try new: %v", trackTitles(picks.TryNew))
	}
	for _, tr := range picks.TryNew {
		if picks.Reasons[tr.ID].Kind == "" {
			t.Errorf("no reason for %s", tr.Title)
		}
	}
}
