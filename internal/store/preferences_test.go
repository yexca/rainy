package store_test

import (
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

func TestPreferences(t *testing.T) {
	s := newStore(t)
	a, b := listener(t, s, "a"), listener(t, s, "b")
	get := func(u *model.User) model.Preferences {
		t.Helper()
		p, err := s.GetPreferences(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if got := get(a); got != model.DefaultPreferences() || got.UpdatedAt != 0 {
		t.Fatalf("never saved: %+v", got)
	}

	// A change leaves the other preferences as they are, the length of a long song also while long songs play.
	update := func(patch store.PreferencesPatch) model.Preferences {
		t.Helper()
		p, err := s.UpdatePreferences(ctx, a.ID, patch)
		if err != nil {
			t.Fatal(err)
		}
		if p.UpdatedAt == 0 || p != get(a) {
			t.Fatalf("answered %+v, stored %+v", p, get(a))
		}
		p.UpdatedAt = 0
		return p
	}
	off, on, minutes := false, true, 25
	for _, c := range []struct {
		patch store.PreferencesPatch
		want  model.Preferences
	}{
		{store.PreferencesPatch{LongTrackMinutes: &minutes}, model.Preferences{SkipLongTracks: true, LongTrackMinutes: 25, SkipInstrumentals: true}},
		{store.PreferencesPatch{SkipLongTracks: &off}, model.Preferences{LongTrackMinutes: 25, SkipInstrumentals: true}},
		{store.PreferencesPatch{SkipInstrumentals: &off}, model.Preferences{LongTrackMinutes: 25}},
		{store.PreferencesPatch{SkipLongTracks: &on}, model.Preferences{SkipLongTracks: true, LongTrackMinutes: 25}},
	} {
		if got := update(c.patch); got != c.want {
			t.Fatalf("got %+v, want %+v", got, c.want)
		}
	}
	if got := get(b); got != model.DefaultPreferences() {
		t.Fatalf("another user's preferences changed: %+v", got)
	}
}
