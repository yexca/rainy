package listening

import (
	"context"
	"errors"
	"testing"
	"time"
	_ "time/tzdata" // the clock changes below on a host without zoneinfo

	"rainy/internal/db/dbtest"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestPeriodBounds(t *testing.T) {
	cases := []struct {
		period, tz, now, from, to string // times in UTC; "" = 0
	}{
		{"7d", "Asia/Shanghai", "2026-09-30T07:30:00Z", "2026-09-23T16:00:00Z", ""},
		{"30d", "Asia/Shanghai", "2026-09-30T07:30:00Z", "2026-08-31T16:00:00Z", ""},
		{"90d", "Asia/Shanghai", "2026-09-30T07:30:00Z", "2026-07-02T16:00:00Z", ""},
		{"12m", "Asia/Shanghai", "2026-09-30T07:30:00Z", "2025-09-30T16:00:00Z", ""},
		{"all", "Asia/Shanghai", "2026-09-30T07:30:00Z", "", ""},
		{"2025", "Asia/Shanghai", "2026-09-30T07:30:00Z", "2024-12-31T16:00:00Z", "2025-12-31T16:00:00Z"},
		{"2025-12", "Asia/Shanghai", "2026-09-30T07:30:00Z", "2025-11-30T16:00:00Z", "2025-12-31T16:00:00Z"},
		// The running month and year end in the future.
		{"2026-09", "Asia/Shanghai", "2026-09-10T07:30:00Z", "2026-08-31T16:00:00Z", "2026-09-30T16:00:00Z"},
		{"2026", "Asia/Shanghai", "2026-09-10T07:30:00Z", "2025-12-31T16:00:00Z", "2026-12-31T16:00:00Z"},
		// Already the next day, month and year in the viewer's zone.
		{"7d", "Asia/Shanghai", "2026-12-31T17:00:00Z", "2026-12-25T16:00:00Z", ""},
		{"12m", "Asia/Shanghai", "2026-12-31T17:00:00Z", "2026-01-31T16:00:00Z", ""},
		// Months without a 31st, leap years.
		{"12m", "UTC", "2027-01-31T12:00:00Z", "2026-02-01T00:00:00Z", ""},
		{"30d", "UTC", "2028-03-01T12:00:00Z", "2028-02-01T00:00:00Z", ""},
		{"2028-02", "UTC", "2028-03-31T12:00:00Z", "2028-02-01T00:00:00Z", "2028-03-01T00:00:00Z"},
		{"2026-10", "Europe/Berlin", "2026-12-01T12:00:00Z", "2026-09-30T22:00:00Z", "2026-10-31T23:00:00Z"},
		// 00:00 becomes 01:00.
		{"7d", "America/Santiago", "2026-09-12T15:00:00Z", "2026-09-06T04:00:00Z", ""},
		{"7d", "Asia/Beirut", "2026-04-04T12:00:00Z", "2026-03-28T22:00:00Z", ""},
		// 24:00 becomes 23:00.
		{"7d", "America/Santiago", "2026-04-11T15:00:00Z", "2026-04-05T04:00:00Z", ""},
		// 01:00 becomes 00:00: midnight comes twice.
		{"2026-11", "America/Havana", "2026-12-01T12:00:00Z", "2026-11-01T04:00:00Z", "2026-12-01T05:00:00Z"},
		{"7d", "Asia/Amman", "2021-11-04T12:00:00Z", "2021-10-28T21:00:00Z", ""},
		// 30 December 2011 did not exist in Samoa.
		{"7d", "Pacific/Apia", "2012-01-05T00:00:00Z", "2011-12-30T10:00:00Z", ""},
		{"1970", "Asia/Shanghai", "2026-09-30T07:30:00Z", "", "1970-12-31T16:00:00Z"},
	}
	at := func(s string) int64 {
		if s == "" {
			return 0
		}
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return ms(v)
	}
	utc := func(v int64) string { return time.UnixMilli(v).UTC().Format(time.RFC3339) }
	for _, c := range cases {
		q := Query{Period: c.period, Loc: zone(t, c.tz)}
		from, to, err := q.bounds(time.UnixMilli(at(c.now)))
		if err != nil || from != at(c.from) || to != at(c.to) {
			t.Errorf("%s in %s at %s: %s – %s (%v), want %q – %q", c.period, c.tz, c.now, utc(from), utc(to), err, c.from, c.to)
		}
	}
	for _, period := range []string{"1d", "7D", "y2025", "26", "02026", "2026-9", "2026-00", "2026-13", "2026-09-01", "1969", "1969-12", "0000"} {
		if _, _, err := (Query{Period: period}).bounds(time.Now()); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", period, err)
		}
	}
}

func TestReportPeriods(t *testing.T) {
	ctx := context.Background()
	st := store.New(dbtest.New(t))
	lib := &model.Library{Name: "Music", Path: t.TempDir()}
	if err := st.CreateLibrary(ctx, lib); err != nil {
		t.Fatal(err)
	}
	track := model.Track{ID: util.NewID(), LibraryID: lib.ID, Path: "One.flac", Title: "One", Artist: "Alpha", Album: "Album",
		AlbumArtist: "Alpha", AlbumID: util.AlbumID("Alpha", "Album"), ArtistID: util.ArtistID("Alpha"),
		AlbumArtistID: util.ArtistID("Alpha"), Duration: 60}
	if err := st.UpsertTracks(ctx, []model.Track{track}); err != nil {
		t.Fatal(err)
	}
	report := func(name, period, tz, now string, plays ...string) *Report {
		t.Helper()
		loc := zone(t, tz)
		at := func(s string) time.Time {
			v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		u := &model.User{Username: name, PasswordEnc: "synthetic"}
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		for _, p := range plays {
			if err := st.RecordPlay(ctx, u.ID, track.ID, ms(at(p)), "web", ""); err != nil {
				t.Fatal(err)
			}
		}
		s := New(st)
		s.now = func() time.Time { return at(now) }
		r, err := s.Report(ctx, u.ID, Query{Period: period, Loc: loc})
		if err != nil {
			t.Fatal(err)
		}
		if r.Period != period {
			t.Fatalf("%s: period %q", name, r.Period)
		}
		return r
	}
	previous := func(name string, r *Report, plays, change int) {
		t.Helper()
		if r.Previous == nil || r.Previous.Plays != plays || r.Change.Plays == nil || *r.Change.Plays != change ||
			r.Change.Duration == nil || *r.Change.Duration != change {
			t.Errorf("%s: previous %+v change %+v", name, r.Previous, r.Change)
		}
	}
	timeline := func(r *Report) (n int) {
		for _, b := range r.Timeline {
			n += b.Plays
		}
		return n
	}

	// 9 days and 12 hours have passed, so the period before starts at noon on 22 August.
	r := report("running", "2026-09", "Asia/Shanghai", "2026-09-10 12:00",
		"2026-08-05 12:00", "2026-08-22 11:00", "2026-08-22 13:00", "2026-08-31 23:59", "2026-09-01 00:00")
	previous("running month", r, 2, -50)
	if r.Days != 10 || len(r.Timeline) != 10 {
		t.Errorf("running month: %d days, %d buckets", r.Days, len(r.Timeline))
	}

	// 30 days in September, so the period before starts on 2 August.
	r = report("past", "2026-09", "Asia/Shanghai", "2026-12-10 12:00",
		"2026-08-01 23:59", "2026-08-02 00:00", "2026-08-31 23:59", "2026-09-01 00:00", "2026-09-30 23:59", "2026-10-01 00:00")
	previous("past month", r, 2, 0)
	if r.Days != 30 || r.Totals.Plays != 2 {
		t.Errorf("past month: %d days, %d plays", r.Days, r.Totals.Plays)
	}

	// 7 plays after 8: -12.5 % rounds up. Friday and Saturday, and 9:00 and 22:00, tie.
	r = report("rounding", "7d", "UTC", "2026-09-30 12:00",
		"2026-09-20 08:00", "2026-09-20 08:10", "2026-09-20 08:20", "2026-09-20 08:30",
		"2026-09-20 08:40", "2026-09-20 08:50", "2026-09-21 08:00", "2026-09-21 08:10",
		"2026-09-24 06:00", "2026-09-25 09:00", "2026-09-25 22:00", "2026-09-25 23:00", "2026-09-26 09:10", "2026-09-26 22:10", "2026-09-26 23:30")
	previous("rounding", r, 8, -12)
	if r.Busiest == nil || *r.Busiest != (Busiest{Weekday: 4, Hour: 9}) || r.Days != 7 {
		t.Errorf("busiest %+v, %d days", r.Busiest, r.Days)
	}

	// Less than 24 hours, on two calendar days.
	r = report("alltime", "all", "UTC", "2026-09-30 12:00", "2026-09-29 20:00")
	if r.Previous != nil || r.Change != (Change{}) || r.Days != 2 || r.Busiest == nil || *r.Busiest != (Busiest{Weekday: 1, Hour: 20}) {
		t.Errorf("all time: previous %+v change %+v %d days busiest %+v", r.Previous, r.Change, r.Days, r.Busiest)
	}

	r = report("quiet", "2026-09", "UTC", "2026-12-10 12:00")
	if r.Previous == nil || r.Change != (Change{}) || r.Busiest != nil || r.Days != 30 {
		t.Errorf("no plays: previous %+v change %+v busiest %+v %d days", r.Previous, r.Change, r.Busiest, r.Days)
	}
	r = report("future", "2027-03", "UTC", "2026-12-10 12:00", "2026-12-09 12:00")
	if r.Totals.Plays != 0 || r.Days != 1 || r.From >= r.To {
		t.Errorf("future month: %d plays, %d days, %d – %d", r.Totals.Plays, r.Days, r.From, r.To)
	}

	// An hour more than 31 days.
	if r = report("autumn", "2026-10", "Europe/Berlin", "2026-12-10 12:00", "2026-10-31 23:30"); r.Days != 31 || len(r.Timeline) != 31 {
		t.Errorf("October with a clock change: %d days, %d buckets", r.Days, len(r.Timeline))
	}

	// 6 September starts at 01:00 in Chile.
	r = report("skipped", "2026-09", "America/Santiago", "2026-12-10 12:00", "2026-09-05 23:30", "2026-09-06 01:10", "2026-09-20 12:00")
	if len(r.Timeline) != 30 || timeline(r) != 3 || r.Timeline[4].Plays != 1 || r.Timeline[5].Plays != 1 ||
		time.UnixMilli(r.Timeline[5].Start).UTC() != time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC) {
		t.Errorf("month that skips a midnight: %d buckets, %d plays", len(r.Timeline), timeline(r))
	}
	r = report("skipfirst", "7d", "America/Santiago", "2026-09-12 12:00", "2026-09-06 01:10", "2026-09-12 11:00")
	if len(r.Timeline) != 7 || timeline(r) != 2 || r.Days != 7 {
		t.Errorf("week from a skipped midnight: %d buckets, %d plays, %d days", len(r.Timeline), timeline(r), r.Days)
	}

	// 1 November has 00:00 to 01:00 twice in Cuba; the day has 25 hours.
	r = report("repeated", "2026-11", "America/Havana", "2026-11-01 23:30")
	if r.Bucket != BucketHour || len(r.Timeline) != 25 || r.Days != 1 {
		t.Errorf("first day of a month with two midnights: %s, %d buckets, %d days", r.Bucket, len(r.Timeline), r.Days)
	}
}

func TestHourBucketsWithTwoMidnights(t *testing.T) {
	loc := zone(t, "Asia/Amman")
	from := time.Date(2021, 10, 28, 21, 0, 0, 0, time.UTC)
	times := []store.PlayTime{{At: ms(from.Add(10 * time.Minute))}, {At: ms(from.Add(70 * time.Minute))}}
	got := Timeline(times, ms(from), ms(from.Add(2*time.Hour)), BucketHour, loc)
	if len(got) != 2 || got[0].Plays != 1 || got[1].Plays != 1 {
		t.Fatalf("hours %+v", got)
	}
}
