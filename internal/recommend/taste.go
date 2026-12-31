package recommend

import (
	"context"
	"math"
	"time"

	"rainy/internal/store"
)

const (
	skipCost     = 0.1
	skipCostMax  = 0.5
	skipHalfLife = 30 * day
)

const (
	likeStar    = 1.0
	likePlays   = 0.3
	likeSkip    = -0.2
	likeSkipMin = -1.0
	likeArtist  = 3.0

	likePlaysTop = 3.0
)

var likeRating = [6]float64{0, -2, -1, 0, 0.5, 1}

const (
	likedMax    = 0.15
	dislikedMax = 0.3
	likingScale = 2.0
	dislikedNet = -1.5
)

type taste struct {
	skips   map[string]float64
	artists map[string]float64
}

func (s *Service) taste(ctx context.Context, userID string, now time.Time) (*taste, error) {
	t := &taste{skips: map[string]float64{}, artists: map[string]float64{}}
	skips, err := s.st.SkipsSincePlayed(ctx, userID, now.Add(-store.SkipKeep).UnixMilli())
	if err != nil {
		return nil, err
	}
	for _, sk := range skips {
		age := max(now.Sub(time.UnixMilli(sk.SkippedAt)), 0)
		t.skips[sk.TrackID] += math.Exp2(-float64(age) / float64(skipHalfLife))
	}
	ids := make([]string, 0, len(t.skips))
	for id := range t.skips {
		ids = append(ids, id)
	}
	links, err := s.st.TrackLinksOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	for id, l := range links {
		for _, a := range l.Artists {
			t.artists[a.ID] += max(likeSkip*t.skips[id], likeSkipMin) / float64(len(l.Artists))
		}
	}

	opinions, err := s.st.ArtistOpinions(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, o := range opinions {
		net := likeStar*o.Stars + likePlays*math.Min(math.Log1p(o.Plays), likePlaysTop)
		for stars, songs := range o.Rated {
			net += likeRating[stars] * songs
		}
		if o.Starred {
			net += likeArtist * likeStar
		}
		net += likeArtist * likeRating[o.Rating]
		t.artists[o.ArtistID] += net
	}
	delete(t.artists, unknownArtistID)
	return t, nil
}

func (t *taste) skipPenalty(trackID string) float64 {
	return min(skipCost*t.skips[trackID], skipCostMax)
}

func (t *taste) artistBonus(artistID string) float64 {
	net := t.artists[artistID]
	if net >= 0 {
		return likedMax * (1 - math.Exp(-net/likingScale))
	}
	return -dislikedMax * (1 - math.Exp(net/likingScale))
}

func (t *taste) dislikes(artistID string) bool { return t.artists[artistID] <= dislikedNet }
