package recommend

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/util"
)

func heard(seconds float64) *float64 { return &seconds }

// Which songs of the queue the recommendations follow. Every song is three minutes long.
func TestNextSeeds(t *testing.T) {
	const user, auto, mix = model.PlayOriginUser, model.PlayOriginAuto, model.PlayOriginMix
	const finished, next, other = model.PlayEndFinished, model.PlayEndNext, model.PlayEndOther
	tracks := map[string]model.Track{}
	for _, id := range strings.Split("a b c d e f g h", " ") {
		tracks[id] = model.Track{ID: id, Duration: 180}
	}
	tracks["program"] = model.Track{ID: "program", Duration: 180, Program: true}
	tracks["missing"] = model.Track{ID: "missing", Duration: 180, Missing: true}
	tracks["short"] = model.Track{ID: "short", Duration: 40}

	for _, tc := range []struct {
		name    string
		queue   []QueueEntry
		current int
		similar string
		want    string
	}{
		{"heard songs, however early", []QueueEntry{{"a", user, heard(30), other}, {"b", auto, heard(180), finished}, {"c", auto, heard(2), finished},
			{"short", auto, heard(20), next}, {"d", user, heard(1), ""}}, 4, "", "a b c short d"},
		{"left before half a minute", []QueueEntry{{"a", user, heard(29), next}, {"b", user, heard(29), other}, {"c", user, heard(0), ""},
			{"d", user, heard(0), ""}}, 3, "", "d"},
		{"the user's own songs to come", []QueueEntry{{"a", user, heard(0), ""}, {"b", mix, heard(0), ""}, {"c", "", heard(0), ""},
			{"d", auto, heard(0), ""}}, 0, "", "a b c"},
		{"skipped, then queued behind", []QueueEntry{{"a", user, heard(0), ""}, {"b", user, heard(3), next}}, 0, "", "a"},
		{"unknown listening", []QueueEntry{{"a", user, nil, ""}, {"b", auto, nil, ""}, {"c", auto, nil, finished}, {"d", user, nil, ""}}, 3, "", "a c d"},
		{"the last five", []QueueEntry{{"a", user, heard(90), finished}, {"b", user, heard(0), ""}, {"c", user, heard(0), ""},
			{"d", user, heard(0), ""}, {"e", user, heard(0), ""}, {"f", user, heard(0), ""}}, 1, "", "b c d e f"},
		{"each song once, at its last place", []QueueEntry{{"a", user, heard(90), finished}, {"b", user, heard(90), finished},
			{"a", user, heard(0), ""}}, 2, "", "b a"},
		{"never programs and songs that are gone", []QueueEntry{{"program", user, heard(180), finished}, {"missing", user, heard(180), finished},
			{"unknown", user, heard(180), finished}, {"a", user, heard(0), ""}}, 3, "", "a"},
		{"nothing to go by", []QueueEntry{{"a", auto, heard(0), ""}}, 0, "", ""},
		{"empty queue", nil, -1, "", ""},

		{"similar to a song and the last two since", []QueueEntry{{"a", user, heard(180), finished}, {"s", user, heard(180), finished},
			{"b", auto, heard(180), finished}, {"c", auto, heard(180), finished}, {"d", auto, heard(180), finished}, {"e", auto, heard(0), ""}}, 5, "s", "s c d"},
		{"its last place up to the current song", []QueueEntry{{"s", user, heard(180), finished}, {"a", auto, heard(180), finished},
			{"s", user, heard(180), finished}, {"b", auto, heard(180), ""}, {"s", user, heard(0), ""}}, 3, "s", "s b"},
		{"similar to a song that is not in the queue", []QueueEntry{{"a", auto, heard(180), finished}, {"b", user, heard(0), ""}}, 1, "s", "s a b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(nextSeedsOf(NextQuery{Queue: tc.queue, Current: tc.current, SimilarTo: tc.similar}, tracks), " ")
			if got != tc.want {
				t.Fatalf("seeds %q, want %q", got, tc.want)
			}
		})
	}
}

// No song of the queue comes back, skipped ones included; without a seed the songs follow the
// artists the user plays most.
func TestNextLeavesOutTheQueue(t *testing.T) {
	e := newEnv(t, library)
	e.play("Delta 1", 48*time.Hour)
	queue := []QueueEntry{{TrackID: e.ids["Alpha 1"], Origin: model.PlayOriginUser, Listened: heard(180), End: model.PlayEndFinished},
		{TrackID: e.ids["Beta 1"], Origin: model.PlayOriginAuto, Listened: heard(2), End: model.PlayEndNext},
		{TrackID: e.ids["Alpha 2"], Origin: model.PlayOriginAuto, Listened: heard(0)}}
	got, err := e.svc.Next(ctx, e.u.ID, NextQuery{Queue: queue, Current: 2, Limit: 6})
	if err != nil || len(got) != 6 {
		t.Fatalf("%d songs, err %v; want 6", len(got), err)
	}
	for _, q := range queue {
		if slices.Contains(trackIDs(got), q.TrackID) {
			t.Fatalf("a song of the queue is back: %v", trackTitles(got))
		}
	}
	if by := artistsOf(got); by["Alpha"]+by["Beta"]+by["Gamma"] != 6 {
		t.Fatalf("want songs of the seed's artist and genre, got %v", by)
	}

	got, err = e.svc.Next(ctx, e.u.ID, NextQuery{Current: -1, Limit: 4})
	if err != nil || len(got) != 4 {
		t.Fatalf("%d songs, err %v; want 4", len(got), err)
	}
	if by := artistsOf(got); by["Delta"] != 2 || by["Epsilon"] != 2 {
		t.Fatalf("want songs of the most played artist and its genre, got %v", by)
	}
}

// Filtered songs do not take places: as long as the library has enough other songs, a request
// gets all it asked for, in either mode.
func TestNextFilterFillsUp(t *testing.T) {
	e := newEnv(t, map[string]struct {
		genre string
		songs int
	}{"Alpha": {"Rock", 60}, "Beta": {"Rock", 60}})
	var tracks []model.Track
	add := func(title string, duration float64) string {
		tr := model.Track{ID: util.NewID(), LibraryID: 1, Path: "Gamma/" + title + ".flac", Mtime: 1000, Title: title, Artist: "Gamma", Album: "G",
			AlbumArtist: "Gamma", AlbumID: util.AlbumID("Gamma", "G"), ArtistID: util.ArtistID("Gamma"), AlbumArtistID: util.ArtistID("Gamma"),
			Genre: "Folk", Duration: duration}
		tracks = append(tracks, tr)
		return tr.ID
	}
	var fits []string
	for i := range 8 {
		fits = append(fits, add("Song "+string(rune('A'+i)), 599))
	}
	add("Song Z (Instrumental)", 100)
	add("Song Y", 600)
	if err := e.st.UpsertTracks(ctx, tracks); err != nil {
		t.Fatal(err)
	}
	// Every other song is too long or an instrumental.
	if _, err := e.st.DB().W.Exec(`UPDATE tracks SET duration = 601 WHERE artist = 'Alpha'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.DB().W.Exec(`UPDATE tracks SET title = title || ' (Instrumental)' WHERE artist = 'Beta'`); err != nil {
		t.Fatal(err)
	}
	if err := e.st.RefreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	queue := []QueueEntry{{TrackID: e.ids["Alpha 1"], Origin: model.PlayOriginUser}}
	for _, similar := range []string{"", e.ids["Alpha 1"]} {
		got, err := e.svc.Next(ctx, e.u.ID, NextQuery{Queue: queue, SimilarTo: similar, Limit: 8, NoInstrumentals: true, Minutes: 10})
		if err != nil {
			t.Fatal(err)
		}
		ids := trackIDs(got)
		slices.Sort(ids)
		slices.Sort(fits)
		if !slices.Equal(ids, fits) {
			t.Fatalf("similar %v: got %v, want the 8 songs that fit", similar != "", trackTitles(got))
		}
	}
	got, err := e.svc.Next(ctx, e.u.ID, NextQuery{Queue: queue, Limit: 8, NoInstrumentals: true})
	if err != nil || len(got) != 8 || artistsOf(got)["Beta"] != 0 {
		t.Fatalf("without instrumentals: %v, %v", trackTitles(got), err)
	}
}

func TestNextRejectsWrongQueries(t *testing.T) {
	e := newEnv(t, library)
	one := []QueueEntry{{TrackID: e.ids["Alpha 1"]}}
	for name, q := range map[string]NextQuery{
		"too many songs":        {Queue: make([]QueueEntry, MaxQueue+1)},
		"current past the end":  {Queue: one, Current: 1},
		"no current":            {Queue: one, Current: -1},
		"current without songs": {Current: 0},
		"minutes":               {Queue: one, Minutes: MaxFilterMinutes + 1},
		"limit":                 {Queue: one, Limit: MaxMixSize + 1},
	} {
		if _, err := e.svc.Next(ctx, e.u.ID, q); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want an invalid request", name, err)
		}
	}
}
