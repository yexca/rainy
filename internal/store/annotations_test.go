package store_test

import (
	"errors"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// A star or a rating that is older than the last change of it is refused; each has a time of its own.
func TestStarsAndRatingsKeepTheLastChange(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID, trk{path: "1.mp3", title: "One", artist: "A", album: "X"}, trk{path: "2.mp3", title: "Two", artist: "A", album: "X"})
	one, two := ts[0].ID, ts[1].ID
	u, other := createUser(t, s, "u"), createUser(t, s, "other")
	star := func(starred bool, ageMs int64, ids ...string) error {
		return s.SetStarredAgo(ctx, u, "track", ids, starred, ageMs)
	}
	rate := func(rating int, ageMs int64) error { return s.SetRatingAgo(ctx, u, "track", one, rating, ageMs) }
	stored := func(id string) *model.Track {
		t.Helper()
		tr, err := s.GetTrack(ctx, id, u)
		if err != nil {
			t.Fatal(err)
		}
		return tr
	}
	now := util.NowMs()

	if err := star(true, 30*minuteMs, one); err != nil || !stored(one).Starred || !near(*stored(one).StarredAt, now-30*minuteMs) {
		t.Fatalf("first star: %v, %+v", err, stored(one).StarredAt)
	}
	if err := star(false, 40*minuteMs, one); !errors.Is(err, store.ErrOutdated) || !stored(one).Starred {
		t.Fatalf("late removal: %v", err)
	}
	if err := star(true, 20*minuteMs, one); err != nil || !near(*stored(one).StarredAt, now-30*minuteMs) {
		t.Fatalf("starred again: %v, %v", err, *stored(one).StarredAt)
	}
	if err := star(false, 25*minuteMs, one); !errors.Is(err, store.ErrOutdated) || !stored(one).Starred {
		t.Fatalf("removal from before the second star: %v", err)
	}
	if err := star(false, 10*minuteMs, one); err != nil || stored(one).Starred {
		t.Fatalf("removal: %v", err)
	}
	if err := star(true, 15*minuteMs, two, one); !errors.Is(err, store.ErrOutdated) || stored(one).Starred || stored(two).Starred {
		t.Fatalf("one of two is late: %v", err)
	}
	if err := s.SetStarredAgo(ctx, other, "track", []string{one}, true, 15*minuteMs); err != nil {
		t.Fatalf("another user's star: %v", err)
	}

	if err := rate(4, 30*minuteMs); err != nil || stored(one).Rating != 4 {
		t.Fatalf("a rating older than the star: %v, %d", err, stored(one).Rating)
	}
	if err := rate(2, 40*minuteMs); !errors.Is(err, store.ErrOutdated) || stored(one).Rating != 4 {
		t.Fatalf("late rating: %v, %d", err, stored(one).Rating)
	}
	if err := rate(0, 20*minuteMs); err != nil || stored(one).Rating != 0 {
		t.Fatalf("rating taken away: %v, %d", err, stored(one).Rating)
	}
	if err := rate(5, 25*minuteMs); !errors.Is(err, store.ErrOutdated) || stored(one).Rating != 0 {
		t.Fatalf("rating from before it was taken away: %v, %d", err, stored(one).Rating)
	}

	// Without an age, as from Subsonic, a change is made now.
	for _, starred := range []bool{true, false, true} {
		if err := s.SetStarred(ctx, u, "track", []string{one}, starred); err != nil || stored(one).Starred != starred {
			t.Fatalf("starred %v now: %v", starred, err)
		}
	}
	if err := s.SetRating(ctx, u, "track", one, 3); err != nil || stored(one).Rating != 3 {
		t.Fatalf("rated now: %v", err)
	}
	if star(false, minuteMs, one) == nil || rate(1, minuteMs) == nil {
		t.Fatal("a change of a minute ago replaced one made now")
	}

	// A stored time in the future counts as now.
	if _, err := s.DB().W.Exec(`UPDATE annotations SET star_changed_at = ?, rating_changed_at = ?`, now+1000*minuteMs, now+1000*minuteMs); err != nil {
		t.Fatal(err)
	}
	if star(false, minuteMs, one) == nil || rate(1, minuteMs) == nil {
		t.Fatal("a change of a minute ago replaced one from the future")
	}
	if err := errors.Join(star(false, 0, one), rate(1, 0)); err != nil || stored(one).Starred || stored(one).Rating != 1 {
		t.Fatalf("changes from now over ones from the future: %v", err)
	}
	if err := errors.Join(star(false, minuteMs, two), star(true, 0, two)); err != nil || !stored(two).Starred {
		t.Fatalf("a removal without a star: %v", err)
	}
}

// When two items become one, an older change does not replace what either of them had.
func TestMergedAnnotationsKeepTheLastChange(t *testing.T) {
	for _, c := range []struct {
		itemType string
		items    func(t *testing.T, s *store.Store, ts []model.Track) (keep, from string, merge func() error)
	}{
		{"track", func(t *testing.T, s *store.Store, ts []model.Track) (string, string, func() error) {
			if _, err := s.DB().W.Exec(`UPDATE tracks SET missing = 1 WHERE id = ?`, ts[0].ID); err != nil {
				t.Fatal(err)
			}
			return ts[0].ID, ts[1].ID, func() error { return s.AdoptFile(ctx, ts[0].ID, ts[1].ID) }
		}},
		{"album", func(_ *testing.T, s *store.Store, ts []model.Track) (string, string, func() error) {
			return ts[0].AlbumID, ts[1].AlbumID, func() error {
				return errors.Join(s.SetAlbumArtists(ctx, []store.AlbumArtistChange{{TrackID: ts[1].ID, AlbumArtist: "Alpha",
					AlbumArtistID: util.ArtistID("Alpha"), AlbumID: ts[0].AlbumID}}), s.RefreshAll(ctx))
			}
		}},
		{"artist", func(_ *testing.T, s *store.Store, _ []model.Track) (string, string, func() error) {
			alpha := util.ArtistID("Alpha")
			return alpha, util.ArtistID("Beta"), func() error { return s.SetArtistAliases(ctx, alpha, "Alpha", []string{"Beta"}, "") }
		}},
	} {
		t.Run(c.itemType, func(t *testing.T) {
			s := newStore(t)
			lib := newLibrary(t, s, t.TempDir())
			ts := upsert(t, s, lib.ID, trk{path: "1.mp3", title: "One", artist: "Alpha", album: "X"}, trk{path: "2.mp3", title: "Two", artist: "Beta", album: "X"})
			keep, from, merge := c.items(t, s, ts)
			both, one := createUser(t, s, "both"), createUser(t, s, "one")
			if err := errors.Join(
				s.SetStarredAgo(ctx, both, c.itemType, []string{keep}, false, 30*minuteMs),
				s.SetRatingAgo(ctx, both, c.itemType, keep, 1, 30*minuteMs),
				s.SetStarredAgo(ctx, both, c.itemType, []string{from}, true, 10*minuteMs),
				s.SetRatingAgo(ctx, both, c.itemType, from, 4, 10*minuteMs),
				s.SetStarredAgo(ctx, one, c.itemType, []string{from}, true, 10*minuteMs),
				s.SetRatingAgo(ctx, one, c.itemType, from, 4, 10*minuteMs),
			); err != nil {
				t.Fatal(err)
			}
			if err := merge(); err != nil {
				t.Fatal(err)
			}
			for name, u := range map[string]string{"both": both, "one": one} {
				if err := s.SetStarredAgo(ctx, u, c.itemType, []string{keep}, false, 20*minuteMs); !errors.Is(err, store.ErrOutdated) {
					t.Errorf("%s: late removal of the star: %v", name, err)
				}
				if err := s.SetRatingAgo(ctx, u, c.itemType, keep, 2, 20*minuteMs); !errors.Is(err, store.ErrOutdated) {
					t.Errorf("%s: late rating: %v", name, err)
				}
				if err := errors.Join(s.SetStarredAgo(ctx, u, c.itemType, []string{keep}, false, 5*minuteMs),
					s.SetRatingAgo(ctx, u, c.itemType, keep, 2, 5*minuteMs)); err != nil {
					t.Errorf("%s: later changes: %v", name, err)
				}
			}
		})
	}
}
