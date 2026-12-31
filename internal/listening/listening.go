// Package listening builds a user's listening report: docs/architecture/contract.md §5.17.
package listening

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
	_ "time/tzdata" // for a host without zoneinfo, where every zone but UTC would be unknown

	"rainy/internal/model"
	"rainy/internal/store"
)

const (
	BucketHour  = "hour"
	BucketDay   = "day"
	BucketWeek  = "week"
	BucketMonth = "month"
)

const (
	DefaultLimit = 10
	MaxLimit     = 50
)

type Query struct {
	Period   string
	From, To int64
	Loc      *time.Location
	Limit    int
}

type Report struct {
	Period      string                 `json:"period"`
	From        int64                  `json:"from"`
	To          int64                  `json:"to"`
	Days        int                    `json:"days"`
	TZ          string                 `json:"tz"`
	Bucket      string                 `json:"bucket"`
	FirstPlayAt int64                  `json:"firstPlayAt"`
	Totals      store.ListeningTotals  `json:"totals"`
	Previous    *store.ListeningTotals `json:"previous"`
	Change      Change                 `json:"change"`
	NewTracks   int                    `json:"newTracks"`
	NewArtists  int                    `json:"newArtists"`
	ActiveDays  int                    `json:"activeDays"`
	LongestRun  int                    `json:"longestStreak"`
	Timeline    []Bucket               `json:"timeline"`
	Clock       [7][24]int             `json:"clock"`
	Busiest     *Busiest               `json:"busiest"`
	TopArtists  []TopEntry             `json:"topArtists"`
	TopAlbums   []TopEntry             `json:"topAlbums"`
	TopTracks   []TopTrack             `json:"topTracks"`
	TopGenres   []TopEntry             `json:"topGenres"`
	Clients     []TopEntry             `json:"clients"`
}

type Change struct {
	Plays    *int `json:"plays"`
	Duration *int `json:"duration"`
}

type Busiest struct {
	Weekday int `json:"weekday"`
	Hour    int `json:"hour"`
}

type Bucket struct {
	Start    int64   `json:"start"`
	Plays    int     `json:"plays"`
	Duration float64 `json:"duration"`
}

type TopEntry struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Artist    string  `json:"artist"`
	Plays     int     `json:"plays"`
	Duration  float64 `json:"duration"`
	CoverArt  string  `json:"coverArt"`
	Available bool    `json:"available"`
}

type TopTrack struct {
	TopEntry
	Track *model.Track `json:"track"`
}

var ErrInvalid = errors.New("invalid listening query")

type Service struct {
	st  *store.Store
	now func() time.Time
}

func New(st *store.Store) *Service { return &Service{st: st, now: time.Now} }

func (s *Service) Report(ctx context.Context, userID string, q Query) (*Report, error) {
	loc := q.loc()
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	now := s.now()
	from, to, err := q.bounds(now)
	if err != nil {
		return nil, err
	}
	first, err := s.st.FirstPlayAt(ctx, userID)
	if err != nil {
		return nil, err
	}
	if to == 0 || to > now.UnixMilli() {
		to = now.UnixMilli() + 1
	}
	allTime := from == 0
	if allTime {
		from = first
		if from == 0 || from >= to {
			from = to - int64(24*time.Hour/time.Millisecond)
		}
	}
	if from >= to {
		from = to - 1
	}

	r := &Report{Period: q.Period, From: from, To: to, TZ: loc.String(), FirstPlayAt: first,
		Days:     int(dayNumber(to-1, loc)-dayNumber(from, loc)) + 1,
		Timeline: []Bucket{}, TopArtists: []TopEntry{}, TopAlbums: []TopEntry{}, TopTracks: []TopTrack{},
		TopGenres: []TopEntry{}, Clients: []TopEntry{}}
	if r.Totals, err = s.st.ListeningTotals(ctx, userID, from, to); err != nil {
		return nil, err
	}
	if !allTime {
		prevFrom := max(from-(to-from), 0)
		prev, err := s.st.ListeningTotals(ctx, userID, prevFrom, from)
		if err != nil {
			return nil, err
		}
		r.Previous = &prev
		r.Change = Change{Plays: percentChange(float64(r.Totals.Plays), float64(prev.Plays)),
			Duration: percentChange(r.Totals.Duration, prev.Duration)}
	}
	if r.NewTracks, r.NewArtists, err = s.st.ListeningFirsts(ctx, userID, from, to); err != nil {
		return nil, err
	}
	times, err := s.st.ListeningTimes(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	r.Bucket = BucketFor(from, to)
	r.Timeline = Timeline(times, from, to, r.Bucket, loc)
	r.Clock = Clock(times, loc)
	r.Busiest = busiest(r.Clock)
	r.ActiveDays, r.LongestRun = ActiveDays(times, loc)

	if err := s.fillTops(ctx, r, userID, from, to, limit); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) fillTops(ctx context.Context, r *Report, userID string, from, to int64, limit int) error {
	top := func(kind string, n int) ([]store.ListeningTopItem, error) {
		return s.st.ListeningTop(ctx, userID, kind, from, to, n)
	}
	entry := func(it store.ListeningTopItem) TopEntry {
		return TopEntry{ID: it.ID, Name: it.Name, Artist: it.Artist, Plays: it.Plays, Duration: it.Duration}
	}

	artists, err := top(store.TopArtists, limit)
	if err != nil {
		return err
	}
	for _, it := range artists {
		e := entry(it)
		if a, err := s.st.GetArtist(ctx, it.ID, userID); err == nil {
			e.Name, e.CoverArt, e.Available = a.Name, a.CoverArt, true
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		r.TopArtists = append(r.TopArtists, e)
	}

	albums, err := top(store.TopAlbums, limit)
	if err != nil {
		return err
	}
	for _, it := range albums {
		e := entry(it)
		if a, err := s.st.GetAlbum(ctx, it.ID, userID); err == nil {
			e.Name, e.Artist, e.CoverArt, e.Available = a.Name, a.AlbumArtist, a.CoverArt, true
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		r.TopAlbums = append(r.TopAlbums, e)
	}

	tracks, err := top(store.TopTracks, limit)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(tracks))
	for _, it := range tracks {
		ids = append(ids, it.ID)
	}
	live, err := s.st.GetTracks(ctx, ids, userID)
	if err != nil {
		return err
	}
	byID := make(map[string]*model.Track, len(live))
	for i := range live {
		if !live[i].Missing {
			byID[live[i].ID] = &live[i]
		}
	}
	for _, it := range tracks {
		tt := TopTrack{TopEntry: entry(it), Track: byID[it.ID]}
		if tt.Track != nil {
			tt.CoverArt, tt.Available = tt.Track.CoverArt, true
		}
		r.TopTracks = append(r.TopTracks, tt)
	}

	genres, err := top(store.TopGenres, DefaultLimit)
	if err != nil {
		return err
	}
	for _, it := range genres {
		e := entry(it)
		e.Available = true
		r.TopGenres = append(r.TopGenres, e)
	}
	clients, err := top(store.TopClients, DefaultLimit)
	if err != nil {
		return err
	}
	for _, it := range clients {
		r.Clients = append(r.Clients, entry(it))
	}
	return nil
}

func BucketFor(from, to int64) string {
	span := time.Duration(to-from) * time.Millisecond
	const day = 24 * time.Hour
	switch {
	case span <= 3*day:
		return BucketHour
	case span <= 93*day:
		return BucketDay
	case span <= 731*day:
		return BucketWeek
	default:
		return BucketMonth
	}
}

func bucketStart(t time.Time, bucket string) time.Time {
	y, m, d := t.Date()
	switch bucket {
	case BucketHour:
		return t.Add(-time.Duration(t.Minute())*time.Minute - time.Duration(t.Second())*time.Second - time.Duration(t.Nanosecond()))
	case BucketWeek:
		offset := (int(t.Weekday()) + 6) % 7
		return dayStart(y, m, d-offset, t.Location())
	case BucketMonth:
		return dayStart(y, m, 1, t.Location())
	default:
		return dayStart(y, m, d, t.Location())
	}
}

func nextBucket(t time.Time, bucket string) time.Time {
	switch bucket {
	case BucketHour:
		return t.Add(time.Hour)
	case BucketWeek:
		y, m, d := t.Date()
		return dayStart(y, m, d+7, t.Location())
	case BucketMonth:
		y, m, _ := t.Date()
		return dayStart(y, m+1, 1, t.Location())
	default:
		y, m, d := t.Date()
		return dayStart(y, m, d+1, t.Location())
	}
}

func Timeline(times []store.PlayTime, from, to int64, bucket string, loc *time.Location) []Bucket {
	out := []Bucket{}
	start := bucketStart(time.UnixMilli(from).In(loc), bucket)
	end := time.UnixMilli(to).In(loc)
	i := 0
	for b := start; b.Before(end); b = nextBucket(b, bucket) {
		next := nextBucket(b, bucket).UnixMilli()
		cur := Bucket{Start: b.UnixMilli()}
		for i < len(times) && times[i].At < next {
			if times[i].At >= cur.Start {
				cur.Plays++
				cur.Duration += times[i].Duration
			}
			i++
		}
		out = append(out, cur)
		if len(out) > 5000 {
			break
		}
	}
	return out
}

func Clock(times []store.PlayTime, loc *time.Location) [7][24]int {
	var c [7][24]int
	for _, p := range times {
		t := time.UnixMilli(p.At).In(loc)
		c[(int(t.Weekday())+6)%7][t.Hour()]++
	}
	return c
}

func ActiveDays(times []store.PlayTime, loc *time.Location) (days, longest int) {
	seen := map[int64]bool{}
	for _, p := range times {
		seen[dayNumber(p.At, loc)] = true
	}
	keys := make([]int64, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	run := 0
	for i, k := range keys {
		if i > 0 && k == keys[i-1]+1 {
			run++
		} else {
			run = 1
		}
		longest = max(longest, run)
	}
	return len(keys), longest
}

// ParseLocation accepts the names of the time zone database only, not the server's own zone ("Local").
func ParseLocation(name string) (*time.Location, error) {
	if name == "" || name == "Local" || len(name) > 64 {
		return nil, fmt.Errorf("%w: unknown time zone", ErrInvalid)
	}
	return time.LoadLocation(name)
}

func LoadLocation(name string) *time.Location {
	loc, err := ParseLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}
