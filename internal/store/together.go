package store

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"rainy/internal/model"
)

// WebPlayer is the play_history client of the web player.
const WebPlayer = "web"

const (
	// Two songs are played together when they start within togetherWindow of each other. The
	// plays of a song whose windows overlap are one occasion.
	togetherWindow = 30 * time.Minute
	// togetherPlays is how many plays of a seed are looked at, the latest ones.
	togetherPlays = 100
	// togetherMin is how often two songs have to come together: once is a coincidence. A
	// playlist holding both counts togetherList times when it has at most togetherListSize
	// songs, less the longer it is, and not at all beyond togetherListMax. At most
	// togetherLists playlists are read, the user's own first, then the latest changed.
	togetherMin      = 2.0
	togetherList     = 2.0
	togetherListSize = 50
	togetherListMax  = 500
	togetherLists    = 300
	// togetherPerArtist caps the songs per artist, so that an album often played after the
	// seeds does not fill the list.
	togetherPerArtist = 2
)

// chosenPlay is the condition that the user chose the song of the play ph. A play the web
// player gives no origin for may be a suggestion (every web play before origins were
// recorded, and queues restored from the server), so it does not count: learning from it
// would teach Rainy its own order. Subsonic clients report no origin and play what the user
// queued.
const chosenPlay = `(ph.origin = '` + model.PlayOriginUser + `' OR (ph.origin = '` + model.PlayOriginUnknown + `' AND ph.client != '` + WebPlayer + `'))`

// TogetherQuery asks for the songs that go together with the seed tracks: from the plays since
// Since (unix ms) and the playlists the user can see. Skip leaves out those songs, SkipArtists
// the songs of those artists.
type TogetherQuery struct {
	Seeds       []string
	Skip        map[string]bool
	SkipArtists []string
	Since       int64
	Limit       int
}

// TogetherCandidate is a candidate with how strongly it goes together with the seeds, in (0, 1].
type TogetherCandidate struct {
	Candidate
	Strength float64
}

// occasion is a stretch of listening around plays of a seed (unix ms, inclusive).
type occasion struct {
	Seed int   `json:"s"` // index in the seeds
	From int64 `json:"f"`
	To   int64 `json:"t"`
}

// shared counts how often something happened to a song, or to a song and a seed.
type shared struct {
	plays float64 // plays the user chose; with a seed, the occasions of the seed the song was played in
	lists float64 // the weights of the playlists holding it
}

func (t shared) sum() float64 { return t.plays + t.lists }

// PlayedTogether returns the songs the user often plays around the same time as the seeds or
// keeps in a playlist with them, the strongest first: at most togetherPerArtist per artist,
// none from an album of a seed, no seed, no song rated one star, no program episode and
// nothing missing or outside the scope. Only the user's own plays of songs they chose count
// (chosenPlay).
//
// A song goes together with a seed when they came together at least togetherMin times, and
// more than chance has it: a song that makes up a share of the user's plays is expected to
// make up the same share of the plays around the seed. The strength is what exceeds that,
// divided by √(how often the seed was played or listed × how often the song was); a song's
// strengths for several seeds add up to at most 1.
func (s *Store) PlayedTogether(ctx context.Context, userID string, q TogetherQuery) ([]TogetherCandidate, error) {
	seeds := dedupe(q.Seeds)
	if len(seeds) == 0 || q.Limit <= 0 {
		return nil, nil
	}
	pairs := make([]map[string]shared, len(seeds)) // by seed and track id
	for i := range pairs {
		pairs[i] = map[string]shared{}
	}
	around, err := s.pairPlays(ctx, userID, seeds, q.Since, pairs)
	if err != nil {
		return nil, fmt.Errorf("songs played together: %w", err)
	}
	totals := map[string]shared{} // by track id
	if err := s.pairPlaylists(ctx, userID, seeds, pairs, totals); err != nil {
		return nil, fmt.Errorf("songs in the same playlist: %w", err)
	}
	found := false
	for i, songs := range pairs {
		// The seed itself stays: how often it was played and listed.
		maps.DeleteFunc(songs, func(id string, p shared) bool {
			return id != seeds[i] && (p.sum() < togetherMin || q.Skip[id] || slices.Contains(seeds, id))
		})
		found = found || len(songs) > 1
	}
	if !found {
		return nil, nil
	}
	all, err := s.chosenPlays(ctx, userID, q.Since, totals)
	if err != nil {
		return nil, fmt.Errorf("songs played together: %w", err)
	}

	strength := map[string]float64{}
	for i, songs := range pairs {
		seed := songs[seeds[i]]
		for id, p := range songs {
			if id == seeds[i] {
				continue
			}
			excess := p.sum() - around[i]*totals[id].plays/max(all, 1)
			if excess >= togetherMin/2 {
				strength[id] += excess / math.Sqrt(seed.sum()*totals[id].sum())
			}
		}
	}
	return s.togetherCandidates(ctx, userID, seeds, q, strength)
}

// occasions returns the stretches of time around the latest chosen plays of each seed.
func (s *Store) occasions(ctx context.Context, userID string, seeds []string, since int64) ([]occasion, error) {
	var out []occasion
	for i, id := range seeds {
		var at []int64
		if err := s.db.R.SelectContext(ctx, &at, `SELECT ph.played_at FROM play_history ph
			WHERE ph.user_id = ? AND ph.track_id = ? AND ph.played_at >= ? AND `+chosenPlay+`
			ORDER BY ph.played_at DESC LIMIT ?`, userID, id, since, togetherPlays); err != nil {
			return nil, err
		}
		first := len(out)
		for _, t := range at {
			o := occasion{Seed: i, From: t - togetherWindow.Milliseconds(), To: t + togetherWindow.Milliseconds()}
			if n := len(out); n > first && o.To >= out[n-1].From {
				out[n-1].From = o.From
				continue
			}
			out = append(out, o)
		}
	}
	return out, nil
}

// pairPlays counts for every song the occasions of each seed it was played in, and returns how
// many plays the occasions of each seed hold.
func (s *Store) pairPlays(ctx context.Context, userID string, seeds []string, since int64, pairs []map[string]shared) ([]float64, error) {
	around := make([]float64, len(seeds))
	occasions, err := s.occasions(ctx, userID, seeds, since)
	if err != nil || len(occasions) == 0 {
		return around, err
	}
	list, err := json.Marshal(occasions)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Seed      int     `db:"seed"`
		TrackID   string  `db:"track_id"`
		Occasions float64 `db:"occasions"`
		Plays     float64 `db:"plays"`
	}
	// The CROSS JOIN reads the user's plays occasion by occasion, by time.
	if err := s.db.R.SelectContext(ctx, &rows, `
		SELECT o.value ->> 's' AS seed, ph.track_id, COUNT(DISTINCT o.key) AS occasions, COUNT(*) AS plays
		FROM json_each(?) o CROSS JOIN play_history ph
			ON ph.user_id = ? AND ph.played_at BETWEEN o.value ->> 'f' AND o.value ->> 't'
		WHERE `+chosenPlay+`
		GROUP BY 1, 2`, string(list), userID); err != nil {
		return nil, err
	}
	for _, r := range rows {
		pairs[r.Seed][r.TrackID] = shared{plays: r.Occasions}
		around[r.Seed] += r.Plays
	}
	return around, nil
}

// pairPlaylists adds up the weights of the playlists the user can see, for every song (totals)
// and for every song and seed that share one (pairs).
func (s *Store) pairPlaylists(ctx context.Context, userID string, seeds []string, pairs []map[string]shared, totals map[string]shared) error {
	rows, err := s.db.R.QueryContext(ctx, `
		WITH lists AS MATERIALIZED (
			SELECT p.id FROM playlists p WHERE (p.owner_id = ? OR p.public = 1)
				AND (SELECT COUNT(*) FROM playlist_tracks n WHERE n.playlist_id = p.id) BETWEEN 2 AND ?
			ORDER BY p.owner_id = ? DESC, p.updated_at DESC LIMIT ?
		)
		SELECT l.id, pt.track_id FROM lists l CROSS JOIN playlist_tracks pt ON pt.playlist_id = l.id ORDER BY l.id`,
		userID, togetherListMax, userID, togetherLists)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	add := func(to map[string]shared, id string, weight float64) {
		t := to[id]
		t.lists += weight
		to[id] = t
	}
	songs := map[string]bool{} // of the playlist being read
	count := func() {
		weight := togetherList * min(1, math.Sqrt(togetherListSize/float64(len(songs))))
		for id := range songs {
			add(totals, id, weight)
		}
		for i, seed := range seeds {
			if songs[seed] {
				for id := range songs {
					add(pairs[i], id, weight)
				}
			}
		}
		clear(songs)
	}
	last := ""
	for rows.Next() {
		var list, id string
		if err := rows.Scan(&list, &id); err != nil {
			return err
		}
		if list != last {
			count()
			last = list
		}
		songs[id] = true
	}
	count()
	return rows.Err()
}

// chosenPlays counts the plays the user chose, of every song (totals) and in all.
func (s *Store) chosenPlays(ctx context.Context, userID string, since int64, totals map[string]shared) (all float64, err error) {
	var rows []struct {
		TrackID string  `db:"track_id"`
		N       float64 `db:"n"`
	}
	// The + keeps SQLite from grouping by the index on tracks, which reads the whole history.
	if err := s.db.R.SelectContext(ctx, &rows, `SELECT ph.track_id, COUNT(*) AS n FROM play_history ph
		WHERE ph.user_id = ? AND ph.played_at >= ? AND `+chosenPlay+` GROUP BY +ph.track_id`, userID, since); err != nil {
		return 0, err
	}
	for _, r := range rows {
		t := totals[r.TrackID]
		t.plays = r.N
		totals[r.TrackID] = t
		all += r.N
	}
	return all, nil
}

// togetherCandidates loads the songs of strength that can be recommended, strongest first and
// in random order among equals, such as the songs of one playlist.
func (s *Store) togetherCandidates(ctx context.Context, userID string, seeds []string, q TogetherQuery, strength map[string]float64) ([]TogetherCandidate, error) {
	ids := make([]string, 0, len(strength))
	for id := range strength {
		ids = append(ids, id)
	}
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(strength[b], strength[a]) })
	w := s.candidateWhere(ctx)
	w.add("t.album_id NOT IN (SELECT album_id FROM tracks WHERE id IN ("+placeholders(len(seeds))+"))", anys(seeds)...)
	if skip := dedupe(q.SkipArtists); len(skip) > 0 {
		w.add("NOT ("+linkSet{artists: skip}.match()+")", anys(skip)...)
	}
	var out []TogetherCandidate
	perArtist := map[string]int{}
	for _, chunk := range chunks(ids) {
		cw := &where{conds: slices.Clone(w.conds), args: slices.Clone(w.args)}
		cw.add("t.id IN ("+placeholders(len(chunk))+")", anys(chunk)...)
		cands, err := s.shuffledCandidates(ctx, `tracks t`+annotationJoin("track", "t.id"), []any{userID}, cw, len(chunk))
		if err != nil {
			return nil, err
		}
		byID := make(map[string]Candidate, len(cands))
		for _, c := range cands {
			byID[c.ID] = c
		}
		for _, id := range chunk {
			c, ok := byID[id]
			if !ok || c.Rating == 1 || perArtist[c.ArtistID] >= togetherPerArtist {
				continue
			}
			perArtist[c.ArtistID]++
			if out = append(out, TogetherCandidate{Candidate: c, Strength: min(strength[id], 1)}); len(out) == q.Limit {
				return out, nil
			}
		}
	}
	return out, nil
}
