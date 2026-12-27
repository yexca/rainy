package recommend

import (
	"slices"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

// chosen records plays of songs the user picked, a few minutes apart.
func (e *env) chosen(ago time.Duration, titles ...string) {
	e.t.Helper()
	for i, title := range titles {
		at := e.now.Add(-ago + time.Duration(i)*4*time.Minute).UnixMilli()
		if err := e.st.RecordPlay(ctx, e.u.ID, e.ids[title], at, store.WebPlayer, model.PlayOriginUser); err != nil {
			e.t.Fatal(err)
		}
	}
}

// evenings plays Alpha 1 with Zeta 1, of another genre, and other songs at other times.
func (e *env) evenings() {
	e.t.Helper()
	for week := 2; week < 8; week++ {
		ago := time.Duration(week) * 7 * day
		e.chosen(ago, "Alpha 1", "Zeta 1", "Alpha 2")
		e.chosen(ago+12*time.Hour, "Gamma 1", "Gamma 2")
		e.chosen(ago+24*time.Hour, "Delta 1", "Delta 2", "Delta 3")
	}
}

// Infinite mode brings a song the user often plays with a seed ahead of the seed's genre, but
// not ahead of the seed's own artist, and drops it for the same reasons as any other song.
func TestMixPlaysSongsPlayedTogether(t *testing.T) {
	seed := func(e *env, exclude ...string) []string {
		t.Helper()
		q := MixQuery{Seeds: []string{e.ids["Alpha 1"]}, Limit: 5}
		for _, title := range exclude {
			q.Exclude = append(q.Exclude, e.ids[title])
		}
		mix, err := e.svc.Mix(ctx, e.u.ID, q)
		if err != nil {
			t.Fatal(err)
		}
		return trackTitles(mix)
	}
	e := newEnv(t, library)
	if got := seed(e); slices.Contains(got, "Zeta 1") {
		t.Fatalf("without plays the mix is %v", got)
	}
	e.evenings()
	got := seed(e)
	if !slices.Contains(got, "Zeta 1") || slices.Contains(got, "Zeta 2") {
		t.Errorf("mix %v, want Zeta 1, played with the seed, and nothing else of Zeta", got)
	}
	if n := len(slices.DeleteFunc(slices.Clone(got), func(s string) bool { return s[:5] != "Alpha" })); n != 2 {
		t.Errorf("mix %v, want two songs of the seed's artist", got)
	}
	if got := seed(e, "Zeta 1"); slices.Contains(got, "Zeta 1") {
		t.Errorf("mix %v has a song that is queued already", got)
	}
	e.chosen(time.Hour, "Zeta 1")
	if got := seed(e); slices.Contains(got, "Zeta 1") {
		t.Errorf("mix %v has a song played an hour ago", got)
	}
}

// The weight of a song played with the seeds stays between the seeds' genres and artists.
func TestTogetherWeight(t *testing.T) {
	last := 0.55
	for _, strength := range []float64{0.01, 0.2, 0.5, 1} {
		w := togetherWeight(strength)
		if w < last || w >= 1 {
			t.Errorf("strength %.2f weighs %.2f after %.2f", strength, w, last)
		}
		last = w
	}
}
