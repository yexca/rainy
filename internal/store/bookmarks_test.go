package store_test

import (
	"errors"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

const minuteMs = int64(60_000)

func near(got, want int64) bool { return got >= want-5000 && got <= want+5000 }

// The change made last is kept, whichever arrives last.
func TestPlayQueueKeepsTheLastChange(t *testing.T) {
	s := newStore(t)
	u, other := createUser(t, s, "u"), createUser(t, s, "other")
	save := func(id string, ageMs int64) error {
		return s.SavePlayQueue(ctx, u, &model.PlayQueue{TrackIDs: []string{id}, CurrentID: id, ChangedBy: id}, ageMs)
	}
	stored := func() *model.PlayQueue {
		t.Helper()
		q, err := s.GetPlayQueue(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	now := util.NowMs()
	if err := save("old", 60*minuteMs); err != nil || !near(stored().UpdatedAt, now-60*minuteMs) {
		t.Fatalf("first save: %v, %+v", err, stored())
	}
	if err := save("newer", 10*minuteMs); err != nil || stored().ChangedBy != "newer" || !near(stored().UpdatedAt, now-10*minuteMs) {
		t.Fatalf("newer save: %v, %+v", err, stored())
	}
	if err := save("late", 30*minuteMs); !errors.Is(err, store.ErrOutdated) || stored().ChangedBy != "newer" || stored().CurrentID != "newer" {
		t.Fatalf("late save: %v, %+v", err, stored())
	}
	if err := s.SavePlayQueue(ctx, other, &model.PlayQueue{TrackIDs: []string{"x"}}, 30*minuteMs); err != nil {
		t.Fatalf("another user's queue: %v", err)
	}
	for _, id := range []string{"now", "again"} { // no age, twice in a row
		if err := save(id, 0); err != nil || stored().ChangedBy != id {
			t.Fatalf("%s: %v, %+v", id, err, stored())
		}
	}

	// A stored time in the future counts as now: a change from now is kept, an older one is not.
	if _, err := s.DB().W.Exec(`UPDATE play_queues SET updated_at = ? WHERE user_id = ?`, now+1000*minuteMs, u); err != nil {
		t.Fatal(err)
	}
	if err := save("late", minuteMs); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("a change of a minute ago over one from the future: %v", err)
	}
	if err := save("after", 0); err != nil || !near(stored().UpdatedAt, util.NowMs()) {
		t.Fatalf("a change from now over one from the future: %v, %+v", err, stored())
	}
	if err := save("ancient", 1<<62); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("huge age: %v", err)
	}
}

func bookmarkOf(t *testing.T, s *store.Store, userID, trackID string) *model.Bookmark {
	t.Helper()
	bms, err := s.TrackBookmarks(ctx, userID, []string{trackID})
	if err != nil || len(bms) > 1 {
		t.Fatalf("bookmarks %+v, %v", bms, err)
	}
	all, err := s.ListBookmarks(ctx, userID)
	if err != nil || len(all) != len(bms) {
		t.Fatalf("ListBookmarks %+v, TrackBookmarks %+v, %v", all, bms, err)
	}
	if len(bms) == 0 {
		return nil
	}
	return &bms[0]
}

// A position or a deletion that is older than the last change is refused, and a deletion is remembered.
func TestBookmarksKeepTheLastChange(t *testing.T) {
	s := newStore(t)
	lib := newLibrary(t, s, t.TempDir())
	id := upsert(t, s, lib.ID, trk{path: "a.mp3", title: "Episode", artist: "Host", album: "Show", duration: 1680})[0].ID
	u := createUser(t, s, "u")
	set := func(pos, ageMs int64) error {
		_, err := s.SetBookmarkPosition(ctx, u, id, pos, ageMs)
		return err
	}
	now := util.NowMs()

	if err := set(1, 60*minuteMs); err != nil {
		t.Fatal(err)
	}
	b, err := s.SetBookmarkPosition(ctx, u, id, 2, 20*minuteMs)
	if err != nil || b.PositionMs != 2 || !near(b.UpdatedAt, now-20*minuteMs) || !near(b.CreatedAt, now-60*minuteMs) {
		t.Fatalf("newer position: %+v, %v", b, err)
	}
	if err := set(3, 40*minuteMs); !errors.Is(err, store.ErrOutdated) || bookmarkOf(t, s, u, id).PositionMs != 2 {
		t.Fatalf("late position: %v", err)
	}
	if err := s.DeleteBookmark(ctx, u, id, 40*minuteMs); !errors.Is(err, store.ErrOutdated) || bookmarkOf(t, s, u, id) == nil {
		t.Fatalf("late deletion: %v", err)
	}

	// Deleted ten minutes ago: a position from before stays out, a later one starts a new bookmark.
	if err := s.UpsertBookmark(ctx, u, &model.Bookmark{TrackID: id, PositionMs: 4, Comment: "note"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().W.Exec(`UPDATE bookmarks SET created_at = 1, updated_at = ?`, now-15*minuteMs); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBookmark(ctx, u, id, 10*minuteMs); err != nil || bookmarkOf(t, s, u, id) != nil {
		t.Fatalf("deletion: %v", err)
	}
	if err := set(5, 12*minuteMs); !errors.Is(err, store.ErrOutdated) || bookmarkOf(t, s, u, id) != nil {
		t.Fatalf("position from before the deletion: %v", err)
	}
	if b, err = s.SetBookmarkPosition(ctx, u, id, 6, 5*minuteMs); err != nil || b.Comment != "" || !near(b.CreatedAt, now-5*minuteMs) {
		t.Fatalf("position from after the deletion: %+v, %v", b, err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM bookmark_deletions`); n != 0 {
		t.Fatalf("%d deletions beside a bookmark", n)
	}

	// Without a bookmark the deletion is remembered too, and a Subsonic bookmark, always new, replaces it.
	for range 2 {
		if err := s.DeleteBookmark(ctx, u, id, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := set(7, minuteMs); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("position from before the second deletion: %v", err)
	}
	if err := s.UpsertBookmark(ctx, u, &model.Bookmark{TrackID: id, PositionMs: 8}); err != nil {
		t.Fatal(err)
	}
	if b := bookmarkOf(t, s, u, id); b == nil || b.PositionMs != 8 || !near(b.CreatedAt, util.NowMs()) {
		t.Fatalf("bookmark after the deletion: %+v", b)
	}

	// A stored time in the future counts as now, that of a deletion too.
	for _, table := range []string{"bookmarks SET updated_at", "bookmark_deletions SET deleted_at"} {
		if _, err := s.DB().W.Exec(`UPDATE `+table+` = ?`, now+1000*minuteMs); err != nil {
			t.Fatal(err)
		}
		if err := set(9, minuteMs); !errors.Is(err, store.ErrOutdated) {
			t.Fatalf("%s: a change of a minute ago: %v", table, err)
		}
		if err := set(10, 0); err != nil {
			t.Fatalf("%s: a change from now: %v", table, err)
		}
		if err := s.DeleteBookmark(ctx, u, id, 0); err != nil {
			t.Fatal(err)
		}
	}

	// An unknown track leaves nothing behind.
	if err := s.DeleteBookmark(ctx, u, "nope", 0); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM bookmark_deletions WHERE track_id = 'nope'`); n != 0 {
		t.Fatal("a deletion of an unknown track is stored")
	}
}

// A finished episode whose bookmark was deleted counts as played, not as in progress.
func TestDeletedBookmarkIsNoProgress(t *testing.T) {
	s := newStore(t)
	lib, tr := programLibrary(t, s)
	if err := s.AddProgramFolder(ctx, lib.ID, "Shows/Example Show"); err != nil {
		t.Fatal(err)
	}
	u, ep := createUser(t, s, "listener"), tr["Episode 01"].ID
	if err := s.RecordPlay(ctx, u, ep, 1000, "web", ""); err != nil {
		t.Fatal(err)
	}
	show := func() store.ProgramShow {
		t.Helper()
		shows, err := s.ListProgramShows(ctx, u)
		if err != nil || len(shows) != 1 {
			t.Fatalf("shows = %+v, %v", shows, err)
		}
		return shows[0]
	}
	if _, err := s.SetBookmarkPosition(ctx, u, ep, 60_000, 0); err != nil {
		t.Fatal(err)
	}
	if got := show(); got.Played != 0 || got.InProgress != 1 {
		t.Fatalf("with a bookmark: %+v", got)
	}
	if err := s.DeleteBookmark(ctx, u, ep, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetBookmarkPosition(ctx, u, ep, 50_000, minuteMs); !errors.Is(err, store.ErrOutdated) {
		t.Fatalf("late position: %v", err)
	}
	if got := show(); got.Played != 1 || got.InProgress != 0 || got.ActivityAt != 1000 {
		t.Fatalf("after finishing it: %+v", got)
	}
}

func TestBookmarkDeletionsAreDropped(t *testing.T) {
	s := newStore(t)
	lib, gone := newLibrary(t, s, t.TempDir()), newLibrary(t, s, t.TempDir())
	ts := upsert(t, s, lib.ID, trk{path: "1.mp3", title: "One"}, trk{path: "2.mp3", title: "Two"}, trk{path: "3.mp3", title: "Three"})
	there := upsert(t, s, gone.ID, trk{path: "4.mp3", title: "Four"})[0]
	u := createUser(t, s, "u")
	left := func() int { return count(t, s, `SELECT COUNT(*) FROM bookmark_deletions`) }

	old := (store.BookmarkDeletionKeep + time.Hour).Milliseconds()
	for _, id := range []string{ts[0].ID, ts[1].ID, there.ID} {
		if err := s.DeleteBookmark(ctx, u, id, 0); err != nil {
			t.Fatal(err)
		}
	}
	age := func(id string) {
		t.Helper()
		if _, err := s.DB().W.Exec(`UPDATE bookmark_deletions SET deleted_at = deleted_at - ? WHERE track_id = ?`, old, id); err != nil {
			t.Fatal(err)
		}
	}
	age(ts[0].ID)
	if err := s.PruneBookmarkDeletions(ctx); err != nil || left() != 2 {
		t.Fatalf("after pruning: %d, %v", left(), err)
	}
	age(ts[1].ID)
	if err := s.DeleteBookmark(ctx, u, ts[2].ID, 0); err != nil || left() != 2 { // prunes as well
		t.Fatalf("after the next deletion: %d, %v", left(), err)
	}
	purgeLibrary(t, s, gone.ID)
	if left() != 1 {
		t.Fatalf("after purging a library: %d", left())
	}
	if err := s.DeleteTracks(ctx, []string{ts[2].ID}); err != nil || left() != 0 {
		t.Fatalf("after deleting the track: %d, %v", left(), err)
	}
}
