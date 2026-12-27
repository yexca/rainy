package recommend

import (
	"context"
	"math"
	"time"

	"rainy/internal/store"
)

// A skip takes skipCost off a song's score at first and half as much every skipHalfLife, so
// one skip weighs less than a rating of two stars (0.15) and is soon forgotten. The skips of
// a song add up to skipCostMax: less than what a song played or offered yesterday loses.
const (
	skipCost     = 0.1
	skipCostMax  = 0.5
	skipHalfLife = 30 * day
)

// skipPenalties returns how much score each song the user skipped loses, by track id. Skips
// before the user's last play of a song don't count: they listened to it after all.
func (s *Service) skipPenalties(ctx context.Context, userID string, now time.Time) (map[string]float64, error) {
	skips, err := s.st.SkipsSincePlayed(ctx, userID, now.Add(-store.SkipKeep).UnixMilli())
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(skips))
	for _, sk := range skips {
		age := max(now.Sub(time.UnixMilli(sk.SkippedAt)), 0)
		out[sk.TrackID] += skipCost * math.Exp2(-float64(age)/float64(skipHalfLife))
	}
	for id, cost := range out {
		out[id] = min(cost, skipCostMax)
	}
	return out, nil
}
