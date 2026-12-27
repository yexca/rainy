package recommend

import (
	"context"
	"math"
	"slices"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

// Try new picks songs the user never played, by artists and in genres they rarely hear.
const (
	tryNewMinPlays = 20   // with fewer plays everything is new: Try new stays empty
	tryNewSample   = 30   // candidates read per song picked
	tryNewTarget   = 0.75 // the novelty aimed at: 0 is what the user plays most, 1 never heard
	tryNewFloor    = 0.4  // songs less novel than this are never picked
	tryNewArtist   = 0.6  // the artists' share of a song's novelty; its genres have the rest
)

// unknownArtistID is the artist of tracks without artist tags (scanner.UnknownArtist): it
// says nothing about a song, so it never makes one new.
var unknownArtistID = util.ArtistID("[Unknown Artist]")

// PickReason says why a song was picked. Name is the genre of a genre reason, else "".
type PickReason struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Kinds of PickReason.
const (
	ReasonNewArtist  = "newArtist"  // the user never played any of the song's artists
	ReasonRareArtist = "rareArtist" // the user rarely plays the song's artists
	ReasonNewGenre   = "newGenre"   // the user never played the genre Name
	ReasonRareGenre  = "rareGenre"  // the user rarely plays the genre Name
)

// novelty is how new an artist or genre heard `plays` times is when the most heard one of
// its kind was heard `top` times: 1 when never heard, 0 for the most heard, on a log scale.
func novelty(plays, top int) float64 {
	if plays <= 0 || top <= 0 {
		return 1
	}
	return 1 - math.Log1p(float64(plays))/math.Log1p(float64(top))
}

// maxValue is the largest value in m, leaving out the key skip.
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

// tryNew picks up to PicksSize never played songs (none in exclude), one per artist and
// album, with a reason for each.
//
// A song's novelty blends how rarely the user plays its track artists (the mean over them)
// and its genres (the mean over them), each from novelty; a song missing one side has the
// other's alone and loses a quarter point, and a song without either (no tags) is never
// picked. Songs by an artist the user rated a song of one or two stars, or rated one star
// themselves, are left out. The score is closeness to tryNewTarget plus a random part in
// [0, 0.3), less the penalty of its skips (skipPenalties): the most novel songs are often
// badly tagged rather than new to the user. The reason names the song's least played genre
// when it is at least as new as its artists, else the artists.
func (s *Service) tryNew(ctx context.Context, userID string, exclude map[string]bool) ([]model.Track, map[string]PickReason, error) {
	exp, err := s.st.ListeningExposure(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if exp.Plays < tryNewMinPlays {
		return []model.Track{}, map[string]PickReason{}, nil
	}
	cands, err := s.st.RecommendCandidates(ctx, userID, store.CandidateQuery{Played: store.PlayedNever, Limit: tryNewSample * PicksSize})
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
	skipped, err := s.skipPenalties(ctx, userID, s.now())
	if err != nil {
		return nil, nil, err
	}
	// The artist scale is the user's most played track artist (exposure counts track artists
	// only, as songs are scored on them); untagged plays ([Unknown Artist]) never set it.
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
		var artistNov float64
		known, heard, disliked := 0, false, false
		for _, a := range artists {
			if a.ID == unknownArtistID {
				continue
			}
			disliked = disliked || exp.Disliked[a.ID]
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
		score := 1 - math.Abs(nov-tryNewTarget) - penalty - skipped[c.ID] + s.rand()*0.3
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
		artist := p.ArtistID
		if artist == "" {
			artist = p.AlbumArtistID
		}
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
