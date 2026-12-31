package listening

import (
	"fmt"
	"math"
	"time"
)

func (s *Service) Bounds(q Query) (from, to int64, err error) {
	return q.bounds(s.now())
}

func ValidPeriod(period string) bool {
	_, _, err := Query{Period: period}.bounds(time.Now())
	return period != "" && err == nil
}

func (q Query) bounds(now time.Time) (from, to int64, err error) {
	if q.Period == "" {
		if q.From < 0 || q.To < 0 || (q.To > 0 && q.To <= q.From) {
			return 0, 0, fmt.Errorf("%w: from must be before to", ErrInvalid)
		}
		return q.From, q.To, nil
	}
	loc := q.loc()
	start := func(y int, m time.Month, d int) int64 { return dayStart(y, m, d, loc).UnixMilli() }
	y, m, d := now.In(loc).Date()
	switch q.Period {
	case "7d":
		return start(y, m, d-6), 0, nil
	case "30d":
		return start(y, m, d-29), 0, nil
	case "90d":
		return start(y, m, d-89), 0, nil
	case "12m":
		return start(y, m-11, 1), 0, nil
	case "all":
		return 0, 0, nil
	}
	// Before 1970 the end is not positive, which the store reads as no end.
	if t, err := time.Parse("2006", q.Period); err == nil && t.Year() >= 1970 {
		return max(start(t.Year(), 1, 1), 0), start(t.Year()+1, 1, 1), nil
	}
	if t, err := time.Parse("2006-01", q.Period); err == nil && t.Year() >= 1970 {
		return max(start(t.Year(), t.Month(), 1), 0), start(t.Year(), t.Month()+1, 1), nil
	}
	return 0, 0, fmt.Errorf("%w: unknown period", ErrInvalid)
}

func (q Query) loc() *time.Location {
	if q.Loc == nil {
		return time.UTC
	}
	return q.Loc
}

// time.Date may return either side of a clock change that skips or repeats midnight, so this
// looks for the first moment through the zone's changes around it.
func dayStart(y int, m time.Month, d int, loc *time.Location) time.Time {
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	for t := midnight.Add(-36 * time.Hour).In(loc); ; {
		_, offset := t.Zone()
		start := midnight.Add(-time.Duration(offset) * time.Second).In(loc)
		if start.Before(t) {
			start = t
		}
		_, end := t.ZoneBounds()
		if end.IsZero() || start.Before(end) {
			return start
		}
		t = end
	}
}

func dayNumber(ms int64, loc *time.Location) int64 {
	y, m, d := time.UnixMilli(ms).In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

func busiest(clock [7][24]int) *Busiest {
	var days [7]int
	var hours [24]int
	for d, row := range clock {
		for h, n := range row {
			days[d] += n
			hours[h] += n
		}
	}
	var b Busiest
	for d, n := range days {
		if n > days[b.Weekday] {
			b.Weekday = d
		}
	}
	for h, n := range hours {
		if n > hours[b.Hour] {
			b.Hour = h
		}
	}
	if days[b.Weekday] == 0 {
		return nil
	}
	return &b
}

func percentChange(current, previous float64) *int {
	if previous <= 0 {
		return nil
	}
	pct := (current - previous) / previous * 100
	n := int(math.Floor(pct + 0.5))
	return &n
}
