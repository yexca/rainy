package recommend

import (
	"context"
	"slices"

	"rainy/internal/model"
	"rainy/internal/store"
)

const (
	MaxQueue         = 500
	MaxFilterMinutes = 600
	nextSeeds        = 5
	similarSeeds     = 2
)

type QueueEntry struct {
	TrackID  string
	Origin   string
	Listened *float64
	End      string
}

type NextQuery struct {
	Queue           []QueueEntry
	Current         int
	SimilarTo       string
	Limit           int
	NoInstrumentals bool
	Minutes         int
}

func (s *Service) Next(ctx context.Context, userID string, q NextQuery) ([]model.Track, error) {
	first := 0
	if len(q.Queue) == 0 {
		first = -1
	}
	if len(q.Queue) > MaxQueue || q.Current < first || q.Current >= len(q.Queue) || q.Minutes < 0 || q.Minutes > MaxFilterMinutes {
		return nil, ErrInvalid
	}
	queued := make([]string, len(q.Queue))
	for i, e := range q.Queue {
		queued[i] = e.TrackID
	}
	found, err := s.st.GetTracks(ctx, queued, userID)
	if err != nil {
		return nil, err
	}
	tracks := make(map[string]model.Track, len(found))
	for _, t := range found {
		tracks[t.ID] = t
	}
	mix := MixQuery{Seeds: nextSeedsOf(q, tracks), Limit: q.Limit, Similar: q.SimilarTo != ""}
	mix.only = &store.CandidateFilter{Exclude: append(queued, mix.Seeds...), ShorterThan: float64(q.Minutes) * 60,
		NoInstrumentals: q.NoInstrumentals}
	mix.Exclude = queued
	return s.mix(ctx, userID, mix, nil)
}

func nextSeedsOf(q NextQuery, tracks map[string]model.Track) []string {
	if q.SimilarTo == "" {
		return seedsFrom(q, tracks, 0, nextSeeds)
	}
	from := 0
	for i := q.Current; i >= 0; i-- {
		if q.Queue[i].TrackID == q.SimilarTo {
			from = i
			break
		}
	}
	return append([]string{q.SimilarTo}, seedsFrom(q, tracks, from, similarSeeds)...)
}

// The last n distinct seeds from there on, in queue order, without SimilarTo.
func seedsFrom(q NextQuery, tracks map[string]model.Track, from, n int) []string {
	var seeds []string
	for i := len(q.Queue) - 1; i >= from && len(seeds) < n; i-- {
		e := q.Queue[i]
		t, ok := tracks[e.TrackID]
		if !ok || t.Missing || t.Program || e.TrackID == q.SimilarTo || slices.Contains(seeds, e.TrackID) {
			continue
		}
		if isSeed(e, t.Duration, i >= q.Current) {
			seeds = append(seeds, e.TrackID)
		}
	}
	slices.Reverse(seeds)
	return seeds
}

func isSeed(e QueueEntry, duration float64, upcoming bool) bool {
	if e.Listened == nil {
		return e.End == model.PlayEndFinished || e.Origin != model.PlayOriginAuto
	}
	if model.Heard(duration, *e.Listened, e.End) {
		return true
	}
	skipped := model.PlayResult(duration, *e.Listened, e.End, false) == model.PlayResultSkipped
	return upcoming && !skipped && e.Origin != model.PlayOriginAuto
}
