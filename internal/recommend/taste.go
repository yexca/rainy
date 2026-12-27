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

// What an artist's net liking adds up from. A song counts for its track artists, divided
// among them when it has several.
const (
	likeStar    = 1.0  // a starred song
	likePlays   = 0.3  // × ln(1 + plays), up to likePlaysTop, of songs not rated low
	likeSkip    = -0.2 // a skip, fading like skipCost
	likeSkipMin = -1.0 // the skips of one song
	likeArtist  = 3.0  // times the value of a star or rating given to the artist itself

	likePlaysTop = 3.0
)

// likeRating is the value of a song rated 1 to 5 stars (index 0: not rated).
var likeRating = [6]float64{0, -2, -1, 0, 0.5, 1}

// An artist's net liking moves the score of their songs by up to likedMax or dislikedMax,
// approached as it grows (likingScale). The most a liked artist gains is less than what a
// song offered four days ago loses, so liking never brings a song back early; a disliked
// artist loses less than a song played or offered in the last two days, so there is still
// something to pick in a small library.
const (
	likedMax    = 0.15
	dislikedMax = 0.3
	likingScale = 2.0
	// dislikedNet is the net liking from which Try new leaves an artist out: one song rated one
	// star is enough while nothing speaks for the artist, one rated two stars is not.
	dislikedNet = -1.5
)

// taste is what the user thinks of songs and artists beyond what a Candidate carries.
type taste struct {
	skips   map[string]float64 // by track id: the skips, each fading by half every skipHalfLife
	artists map[string]float64 // by artist id: the net liking
}

// taste reads the user's taste. Skips before the user's last play of a song don't count: they
// listened to it after all. [Unknown Artist] has no net liking.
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

// skipPenalty is how much score a song loses for its skips.
func (t *taste) skipPenalty(trackID string) float64 {
	return min(skipCost*t.skips[trackID], skipCostMax)
}

// artistBonus is how much score the songs of an artist gain, or lose when it is negative.
func (t *taste) artistBonus(artistID string) float64 {
	net := t.artists[artistID]
	if net >= 0 {
		return likedMax * (1 - math.Exp(-net/likingScale))
	}
	return -dislikedMax * (1 - math.Exp(net/likingScale))
}

// dislikes reports whether the user clearly dislikes an artist, everything considered.
func (t *taste) dislikes(artistID string) bool { return t.artists[artistID] <= dislikedNet }
