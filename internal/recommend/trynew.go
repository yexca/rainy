package recommend

import (
	"context"
	"math"
	"slices"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

const (
	tryNewMinPlays = 20
	tryNewSample   = 30
	tryNewTarget   = 0.75
	tryNewFloor    = 0.4
	tryNewArtist   = 0.6
)

// Has to match scanner.UnknownArtist.
var unknownArtistID = util.ArtistID("[Unknown Artist]")

type PickReason struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

const (
	ReasonNewArtist  = "newArtist"
	ReasonRareArtist = "rareArtist"
	ReasonNewGenre   = "newGenre"
	ReasonRareGenre  = "rareGenre"
)

func novelty(plays, top int) float64 {
	if plays <= 0 || top <= 0 {
		return 1
	}
	return 1 - math.Log1p(float64(plays))/math.Log1p(float64(top))
}

func maxValue(m map[string]int, skip string) int {
	top := 0
	for k, v := range m {
		if k != skip {
			top = max(top, v)
		}
	}
	return top
}

type tryNewPick struct {
	store.Candidate
	score  float64
	reason PickReason
}

func (s *Service) tryNew(ctx context.Context, userID string, likes *taste, wanted store.CandidateFilter, exclude map[string]bool) ([]model.Track, map[string]PickReason, error) {
	exp, err := s.st.ListeningExposure(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if exp.Plays < tryNewMinPlays {
		return []model.Track{}, map[string]PickReason{}, nil
	}
	tracks, reasons, err := s.pickNew(ctx, userID, exp, likes, wanted, exclude)
	if err != nil || len(tracks) > 0 || !leavesOut(wanted) {
		return tracks, reasons, err
	}
	return s.pickNew(ctx, userID, exp, likes, store.CandidateFilter{}, exclude)
}

func (s *Service) pickNew(ctx context.Context, userID string, exp *store.ListeningExposure, likes *taste, wanted store.CandidateFilter, exclude map[string]bool) ([]model.Track, map[string]PickReason, error) {
	cands, err := s.st.RecommendCandidates(ctx, userID, store.CandidateQuery{Played: store.PlayedNever, Limit: tryNewSample * PicksSize, Only: &wanted})
	if err != nil {
		return nil, nil, err
	}
	ids := make([]string, len(cands))
	for i, c := range cands {
		ids[i] = c.ID
	}
	links, err := s.st.TrackLinksOf(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	topArtist, topGenre := maxValue(exp.Artists, unknownArtistID), maxValue(exp.Genres, "")

	var picks []tryNewPick
	for _, c := range cands {
		if exclude[c.ID] || c.Rating == 1 {
			continue
		}
		l := links[c.ID]
		if l == nil {
			l = &store.TrackLinks{}
		}
		artists := l.Artists
		if len(artists) == 0 && c.ArtistID != "" {
			artists = []store.LinkName{{ID: c.ArtistID}}
		}
		var artistNov, bonus float64
		known, heard, disliked := 0, false, false
		for _, a := range artists {
			if a.ID == unknownArtistID {
				continue
			}
			disliked = disliked || likes.dislikes(a.ID)
			bonus += likes.artistBonus(a.ID)
			heard = heard || exp.Artists[a.ID] > 0
			artistNov += novelty(exp.Artists[a.ID], topArtist)
			known++
		}
		if disliked || (known == 0 && len(l.Genres) == 0) {
			continue
		}
		var genreNov float64
		best, bestNov := store.LinkName{}, -1.0
		for _, g := range l.Genres {
			n := novelty(exp.Genres[g.ID], topGenre)
			genreNov += n
			if n > bestNov {
				best, bestNov = g, n
			}
		}

		var nov, penalty float64
		switch {
		case known > 0 && len(l.Genres) > 0:
			artistNov /= float64(known)
			genreNov /= float64(len(l.Genres))
			nov = tryNewArtist*artistNov + (1-tryNewArtist)*genreNov
		case known > 0:
			artistNov /= float64(known)
			nov, penalty = artistNov, 0.25
		default:
			genreNov /= float64(len(l.Genres))
			nov, penalty = genreNov, 0.25
		}
		if nov < tryNewFloor {
			continue
		}

		var reason PickReason
		switch {
		case len(l.Genres) > 0 && (known == 0 || bestNov >= artistNov):
			reason = PickReason{Kind: ReasonRareGenre, Name: best.Name}
			if exp.Genres[best.ID] == 0 {
				reason.Kind = ReasonNewGenre
			}
		case heard:
			reason = PickReason{Kind: ReasonRareArtist}
		default:
			reason = PickReason{Kind: ReasonNewArtist}
		}
		score := 1 - math.Abs(nov-tryNewTarget) - penalty + bonus/float64(max(known, 1)) - likes.skipPenalty(c.ID) + s.rand()*0.3
		picks = append(picks, tryNewPick{Candidate: c, score: score, reason: reason})
	}
	slices.SortStableFunc(picks, func(a, b tryNewPick) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})

	var picked []string
	reasons := map[string]PickReason{}
	artistTaken, albumTaken := map[string]bool{}, map[string]bool{}
	for _, p := range picks {
		if len(picked) >= PicksSize {
			break
		}
		artist := artistOf(p.Candidate)
		if artistTaken[artist] || (p.AlbumID != "" && albumTaken[p.AlbumID]) {
			continue
		}
		artistTaken[artist], albumTaken[p.AlbumID] = true, true
		picked = append(picked, p.ID)
		reasons[p.ID] = p.reason
	}
	tracks, err := s.tracks(ctx, userID, picked)
	if err != nil {
		return nil, nil, err
	}
	kept := make(map[string]PickReason, len(tracks))
	for _, t := range tracks {
		kept[t.ID] = reasons[t.ID]
	}
	return tracks, kept, nil
}
