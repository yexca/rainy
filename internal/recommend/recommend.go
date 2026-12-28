// Package recommend picks songs for a user from their own library and listening history:
// mixes that continue a queue (the web player's infinite mode and similar songs), a daily and a
// weekly mix, and the song shelves of the home page (docs/architecture/contract.md §5.18). It only
// reads local data; nothing leaves the server.
package recommend

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

// Limits of the mix, the daily and weekly mix and the song picks.
const (
	DefaultMixSize = 10
	MaxMixSize     = 50
	MaxSeeds       = 10
	MaxExclude     = 1000
	DailySize      = 30
	WeeklySize     = 50
	PicksSize      = 12 // songs per shelf of SongPicks
	day            = 24 * time.Hour
	// dailyKeep and weeklyKeep are how long stored mixes are kept.
	dailyKeep  = 30 * day
	weeklyKeep = 12 * 7 * day
)

// ErrInvalid reports a bad request.
var ErrInvalid = errors.New("invalid recommendation request")

// Service picks songs.
type Service struct {
	st   *store.Store
	now  func() time.Time
	rand func() float64 // in [0, 1)
	// daily and weekly keep the daily and weekly mixes: the database unless KeepMixesInMemory.
	daily, weekly mixRows
}

// New creates the service.
func New(st *store.Store) *Service {
	return &Service{st: st, now: time.Now, rand: rand.Float64, daily: dailyRows{st}, weekly: weeklyRows{st}}
}

// KeepMixesInMemory keeps the daily and weekly mixes in memory instead of the database, for a
// server that writes nothing for a request (demo mode); call it before serving. A mix still
// stays the same all day (week), and is made again after a restart.
func (s *Service) KeepMixesInMemory() { s.daily, s.weekly = newMemoryRows(), newMemoryRows() }

// MixQuery asks for songs that follow the seed tracks (the songs just played, newest last).
// Exclude lists tracks that must not be picked (the queue); the seeds are never picked. Similar
// asks for songs like the seeds only: others fill up a mix that these leave short.
type MixQuery struct {
	Seeds   []string
	Exclude []string
	Limit   int // DefaultMixSize when 0, at most MaxMixSize
	Similar bool
}

// Mix returns songs that suit the seeds: by the same artists, songs the user plays or lists
// together with them (store.PlayedTogether), by artists sharing their genres, then from the
// same genres, then anything, favoring songs the user starred, rated highly or plays often,
// avoiding songs played in the last day and songs rated one star, with at most two songs per
// artist when the library allows. Without usable seeds the user's top artists of the last 90
// days act as seeds. With Similar, songs from anywhere in the library come only after every song
// with something in common with the seeds, however much the user likes them.
func (s *Service) Mix(ctx context.Context, userID string, q MixQuery) ([]model.Track, error) {
	return s.mix(ctx, userID, q, nil)
}

// mix is Mix with the user's taste, read when nil.
func (s *Service) mix(ctx context.Context, userID string, q MixQuery, likes *taste) ([]model.Track, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultMixSize
	}
	if limit > MaxMixSize {
		return nil, ErrInvalid
	}
	if len(q.Seeds) > MaxSeeds || len(q.Exclude) > MaxExclude {
		return nil, ErrInvalid
	}
	now := s.now()
	seedTracks, err := s.st.GetTracks(ctx, q.Seeds, userID)
	if err != nil {
		return nil, err
	}
	var seedIDs, artists []string
	for _, t := range seedTracks {
		if t.Missing || t.Program {
			continue
		}
		seedIDs = append(seedIDs, t.ID)
		artists = append(artists, t.ArtistID, t.AlbumArtistID)
		for _, a := range append(slices.Clone(t.Artists), t.AlbumArtists...) {
			artists = append(artists, a.ID)
		}
	}
	if len(artists) == 0 {
		if artists, err = s.topIDs(ctx, userID, store.TopArtists, now.Add(-90*day), 5); err != nil {
			return nil, err
		}
	}
	genres, err := s.st.TrackGenreIDs(ctx, seedIDs)
	if err != nil {
		return nil, err
	}
	similar, err := s.st.SimilarArtistIDs(ctx, artists, 10)
	if err != nil {
		return nil, err
	}

	exclude := make(map[string]bool, len(q.Exclude)+len(q.Seeds))
	for _, id := range append(slices.Clone(q.Exclude), q.Seeds...) {
		exclude[id] = true
	}
	p := newPicker(s, now, exclude)
	p.taste = likes
	sample := 4 * limit
	sources := []source{
		{weight: 1.0, q: store.CandidateQuery{ArtistIDs: artists, Limit: sample}, narrow: true},
		{weight: 0.8, q: store.CandidateQuery{ArtistIDs: similar, Limit: sample}, narrow: true},
		{weight: 0.55, q: store.CandidateQuery{GenreIDs: genres, Limit: sample}, narrow: true},
	}
	anything := source{weight: 0.25, q: store.CandidateQuery{Limit: 2 * limit}}
	if !q.Similar {
		sources = append(sources, anything)
	}
	if err := p.load(ctx, userID, sources); err != nil {
		return nil, err
	}
	// The seeds' own artists are left out: the first source has them.
	together, err := s.st.PlayedTogether(ctx, userID, store.TogetherQuery{Seeds: seedIDs, Skip: exclude, SkipArtists: artists,
		Since: now.Add(-togetherSpan).UnixMilli(), Limit: 2 * limit})
	if err != nil {
		return nil, err
	}
	for _, c := range together {
		p.add("", togetherWeight(c.Strength), []store.Candidate{c.Candidate})
	}
	ids := p.spread(p.pick(limit, 2))
	if q.Similar && len(ids) < limit {
		if err := p.load(ctx, userID, []source{anything}); err != nil {
			return nil, err
		}
		// Spread on their own, these stay behind the similar songs.
		ids = append(ids, p.spread(p.pick(limit-len(ids), 2))...)
	}
	return s.tracks(ctx, userID, ids)
}

// togetherSpan is how far back plays count for songs played together with a seed.
const togetherSpan = 2 * 365 * day

// togetherWeight is the source weight of a song that goes together with the seeds: between a
// song of the seeds' genres (0.55) and one by their artists (1), the most from half the full
// strength on, which already means that the two are mostly played together.
func togetherWeight(strength float64) float64 { return 0.6 + 0.3*min(2*strength, 1) }

// DailyMix is the user's mix of one local day.
type DailyMix struct {
	Date      string        `json:"date"`      // local day, YYYY-MM-DD
	CreatedAt int64         `json:"createdAt"` // unix ms
	Tracks    []model.Track `json:"tracks"`
}

// Daily returns the user's mix of today in loc (nil = UTC), making and storing it on the first
// request of the day so it stays the same all day and on every device. Songs removed since
// are left out; when fewer than half are left, the mix is made again. Songs come from four
// sources: artists similar to the user's top artists of
// the last 30 days, favorites not played for 30 days ("rediscover"), never played songs of
// the user's top genres of the last 90 days, and the top artists and starred songs
// themselves; random songs fill the rest (a new user gets random songs). Songs the user's
// mixes of the last days offered are pushed back, played or not (dailyPlan.offered).
func (s *Service) Daily(ctx context.Context, userID string, loc *time.Location) (*DailyMix, error) {
	if loc == nil {
		loc = time.UTC
	}
	now := s.now()
	m, tracks, err := s.kept(ctx, s.daily, userID, now.In(loc).Format(time.DateOnly), now, dailyPlan, dailyKeep)
	if err != nil {
		return nil, err
	}
	return &DailyMix{Date: m.period, CreatedAt: m.createdAt, Tracks: tracks}, nil
}

// WeeklyMix is the user's mix of one local week.
type WeeklyMix struct {
	Week      string        `json:"week"`      // local date of the week's Monday, YYYY-MM-DD
	CreatedAt int64         `json:"createdAt"` // unix ms
	Tracks    []model.Track `json:"tracks"`
}

// Weekly returns the user's mix of this week in loc (nil = UTC); weeks start on Monday. It is
// made and stored on the first request of the week, so it stays the same until the next
// Monday and on every device. Songs removed since are left out, and the mix is made again
// when fewer than half are left. It draws on the sources of
// the daily mix but is longer and leans towards songs the user has not heard: never played
// songs first, and nothing played in the last week when the library allows.
func (s *Service) Weekly(ctx context.Context, userID string, loc *time.Location) (*WeeklyMix, error) {
	if loc == nil {
		loc = time.UTC
	}
	now := s.now()
	m, tracks, err := s.kept(ctx, s.weekly, userID, weekStart(now, loc), now, weeklyPlan, weeklyKeep)
	if err != nil {
		return nil, err
	}
	return &WeeklyMix{Week: m.period, CreatedAt: m.createdAt, Tracks: tracks}, nil
}

// kept returns the user's mix of period from rows with its playable tracks, making and keeping
// it on the first request. A mix with fewer than half of its songs left (a library was removed
// or purged) is made again; the first request to replace it wins, and every device then gets
// that one. Mixes created more than keep ago are dropped.
func (s *Service) kept(ctx context.Context, rows mixRows, userID, period string, now time.Time, plan mixPlan,
	keep time.Duration) (storedMix, []model.Track, error) {
	m, err := rows.get(ctx, userID, period)
	if errors.Is(err, store.ErrNotFound) {
		var ids []string
		if ids, err = s.makeStored(ctx, rows, userID, period, now, plan); err != nil {
			return storedMix{}, nil, err
		}
		m, err = rows.save(ctx, userID, storedMix{period: period, ids: ids, createdAt: now.UnixMilli()}, now.Add(-keep).UnixMilli())
	}
	if err != nil {
		return storedMix{}, nil, err
	}
	tracks, err := s.tracks(ctx, userID, m.ids)
	if err != nil {
		return storedMix{}, nil, err
	}
	if broken(m.ids, tracks) {
		ids, err := s.makeStored(ctx, rows, userID, period, now, plan)
		if err != nil {
			return storedMix{}, nil, err
		}
		if m, err = rows.replace(ctx, userID, storedMix{period: period, ids: ids, createdAt: now.UnixMilli()}, m.createdAt); err != nil {
			return storedMix{}, nil, err
		}
		if tracks, err = s.tracks(ctx, userID, m.ids); err != nil {
			return storedMix{}, nil, err
		}
	}
	return m, tracks, nil
}

// broken reports whether fewer than half of a stored mix's songs are still playable; such a
// mix is made again.
func broken(stored []string, playable []model.Track) bool {
	return len(stored) > 0 && 2*len(playable) < len(stored)
}

// weekStart returns the local date of the Monday of t's week in loc.
func weekStart(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	back := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, loc).Format(time.DateOnly)
}

// Sources of the stored mixes.
const (
	srcSimilar    = "similar"
	srcRediscover = "rediscover"
	srcDiscover   = "discover"
	srcFamiliar   = "familiar"
	srcFill       = "fill"
)

// mixPlan shapes a stored mix: its size, how many songs each source contributes (in the
// order they are interleaved), the per-artist cap, how recent a play pushes a song back, and
// how much the songs of the user's daily mixes of the days before lose, yesterday's first.
type mixPlan struct {
	size          int
	perArtist     int
	recentPenalty time.Duration
	offered       []float64
	quota         []quota
}

type quota struct {
	src string
	n   int
}

var (
	// A daily mix should not repeat yesterday, nor what the mixes of the last four days offered.
	// Yesterday's penalty outweighs the random part twice and puts a song of the best source
	// behind a random one, but stays below the penalty of a recent play: when a small library
	// has to repeat songs, those not heard come first.
	dailyPlan = mixPlan{size: DailySize, perArtist: 2, recentPenalty: 3 * day, offered: []float64{0.8, 0.6, 0.4, 0.2},
		quota: []quota{{srcSimilar, 9}, {srcRediscover, 8}, {srcDiscover, 7}, {srcFamiliar, 6}}}
	// A weekly mix is for finding songs: never played ones lead, last week's plays stay out.
	weeklyPlan = mixPlan{size: WeeklySize, perArtist: 3, recentPenalty: 7 * day,
		quota: []quota{{srcDiscover, 16}, {srcSimilar, 14}, {srcRediscover, 12}, {srcFamiliar, 8}}}
)

// makeStored picks the songs of a daily or weekly mix of period; rows holds the user's
// earlier ones.
func (s *Service) makeStored(ctx context.Context, rows mixRows, userID, period string, now time.Time, plan mixPlan) ([]string, error) {
	top, err := s.topIDs(ctx, userID, store.TopArtists, now.Add(-30*day), 8)
	if err != nil {
		return nil, err
	}
	if len(top) == 0 {
		if top, err = s.topIDs(ctx, userID, store.TopArtists, time.Time{}, 8); err != nil {
			return nil, err
		}
	}
	genres, err := s.topIDs(ctx, userID, store.TopGenres, now.Add(-90*day), 5)
	if err != nil {
		return nil, err
	}
	similar, err := s.st.SimilarArtistIDs(ctx, top, 15)
	if err != nil {
		return nil, err
	}

	offered, err := offeredBefore(ctx, rows, userID, period, plan.offered)
	if err != nil {
		return nil, err
	}

	p := newPicker(s, now, nil)
	p.recentPenalty = plan.recentPenalty
	p.offered = offered
	sample := func(n int) int { return n * plan.size / DailySize } // sample sizes grow with the mix
	sources := []source{
		{src: srcSimilar, weight: 0.9, q: store.CandidateQuery{ArtistIDs: similar, Limit: sample(150)}, narrow: true},
		{src: srcRediscover, weight: 0.9, q: store.CandidateQuery{Favorites: true, Played: store.PlayedBefore,
			Before: now.Add(-30 * day).UnixMilli(), Limit: sample(150)}},
		{src: srcDiscover, weight: 0.8, q: store.CandidateQuery{GenreIDs: genres, Played: store.PlayedNever, Limit: sample(150)}, narrow: true},
		{src: srcFamiliar, weight: 0.7, q: store.CandidateQuery{ArtistIDs: top, Limit: sample(100)}, narrow: true},
		{src: srcFamiliar, weight: 0.7, q: store.CandidateQuery{Favorites: true, Limit: sample(60)}},
		{src: srcFill, weight: 0.2, q: store.CandidateQuery{Limit: sample(120)}},
	}
	if err := p.load(ctx, userID, sources); err != nil {
		return nil, err
	}

	// Fill each source's quota, then the rest from every source by score, and interleave
	// the sources so the mix doesn't play in blocks.
	var groups [][]string
	for _, qt := range plan.quota {
		groups = append(groups, p.pickFrom(qt.src, qt.n, plan.perArtist))
	}
	picked := interleave(groups)
	picked = append(picked, p.pick(plan.size-len(picked), plan.perArtist)...)
	return p.spread(picked), nil
}

// offeredBefore returns the penalty of each song the user's mixes of the days before date (a
// daily mix's period) offered: penalties[0] for the day before, and so on. A song offered on
// several days gets the penalty of the latest. The mix of date itself, which is there when it
// is made again, does not count.
func offeredBefore(ctx context.Context, rows mixRows, userID, date string, penalties []float64) (map[string]float64, error) {
	if len(penalties) == 0 {
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for i, penalty := range penalties {
		m, err := rows.get(ctx, userID, d.AddDate(0, 0, -1-i).Format(time.DateOnly))
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, id := range m.ids {
			if _, ok := out[id]; !ok {
				out[id] = penalty
			}
		}
	}
	return out, nil
}

// SongPicks are the song shelves of the home page, PicksSize songs each at most. A song is
// on one shelf only.
type SongPicks struct {
	Quick      []model.Track `json:"quick"`      // songs that suit what the user plays
	TryNew     []model.Track `json:"tryNew"`     // never played songs by artists and in genres the user rarely hears
	OnRepeat   []model.Track `json:"onRepeat"`   // the user's most played songs of the last 30 days
	Rediscover []model.Track `json:"rediscover"` // favorites not played for 30 days
	// Reasons says why a song was picked, by track id: every TryNew song has one.
	Reasons map[string]PickReason `json:"reasons"`
}

// Picks returns the song shelves. OnRepeat lists the songs played at least twice in the last
// 30 days, most played first. Rediscover picks from the favorites (starred or played twice)
// not played for 30 days, the most liked and longest unheard first (rediscoverScore), TryNew
// from the songs never played (see tryNew), and Quick is a mix without seeds (see Mix) that
// leaves out the songs of the others. Every shelf but OnRepeat differs on every call; a new
// user only gets Quick, from the whole library.
func (s *Service) Picks(ctx context.Context, userID string) (*SongPicks, error) {
	now := s.now()
	top, err := s.st.ListeningTop(ctx, userID, store.TopTracks, now.Add(-30*day).UnixMilli(), 0, 2*PicksSize)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, it := range top {
		if it.Plays >= 2 {
			ids = append(ids, it.ID)
		}
	}
	onRepeat, err := s.tracks(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	onRepeat = onRepeat[:min(len(onRepeat), PicksSize)]

	likes, err := s.taste(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	p := newPicker(s, now, nil)
	p.taste = likes
	p.scorer = p.rediscoverScore
	if err := p.load(ctx, userID, []source{{weight: 1, q: store.CandidateQuery{Favorites: true, Played: store.PlayedBefore,
		Before: now.Add(-rediscoverAfter).UnixMilli(), Limit: rediscoverSample}}}); err != nil {
		return nil, err
	}
	rediscover, err := s.tracks(ctx, userID, p.spread(p.pick(PicksSize, 2)))
	if err != nil {
		return nil, err
	}

	tryNew, reasons, err := s.tryNew(ctx, userID, likes, nil)
	if err != nil {
		return nil, err
	}

	var exclude []string
	for _, t := range slices.Concat(onRepeat, rediscover, tryNew) {
		exclude = append(exclude, t.ID)
	}
	quick, err := s.mix(ctx, userID, MixQuery{Exclude: exclude, Limit: PicksSize}, likes)
	if err != nil {
		return nil, err
	}
	return &SongPicks{Quick: quick, TryNew: tryNew, OnRepeat: onRepeat, Rediscover: rediscover, Reasons: reasons}, nil
}

// topIDs returns the ids of the user's favorite artists or genres since `since` (zero = all
// time); plays of songs Rainy suggested count less (store.ListeningFavorites).
func (s *Service) topIDs(ctx context.Context, userID, kind string, since time.Time, n int) ([]string, error) {
	var from int64
	if !since.IsZero() {
		from = since.UnixMilli()
	}
	items, err := s.st.ListeningFavorites(ctx, userID, kind, from, 0, n)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids, nil
}

// tracks loads the picked tracks in order, leaving out missing ones and program episodes
// (a stored mix may predate the marking of their folder).
func (s *Service) tracks(ctx context.Context, userID string, ids []string) ([]model.Track, error) {
	tracks, err := s.st.GetTracks(ctx, ids, userID)
	if err != nil {
		return nil, err
	}
	out := make([]model.Track, 0, len(tracks))
	for _, t := range tracks {
		if !t.Missing && !t.Program {
			out = append(out, t)
		}
	}
	return out, nil
}

// ---- scoring and picking

type scored struct {
	store.Candidate
	src   string
	score float64
}

func (c *scored) artist() string { return artistOf(c.Candidate) }

// artistOf is the candidate's artist for the per-artist cap and the user's liking: the track
// artist (the album artist of a compilation would group unrelated songs), else the album
// artist.
func artistOf(c store.Candidate) string {
	if c.ArtistID != "" {
		return c.ArtistID
	}
	return c.AlbumArtistID
}

type picker struct {
	s             *Service
	now           time.Time
	exclude       map[string]bool
	recentPenalty time.Duration      // songs played this recently are pushed back
	offered       map[string]float64 // by track id: how much score a song recently offered loses
	taste         *taste             // the user's, read by load unless set
	// scorer scores a candidate: score unless set.
	scorer    func(c store.Candidate, weight float64) float64
	cands     map[string]*scored
	order     []string // candidate ids in arrival order
	taken     map[string]bool
	perArtist map[string]int
}

func newPicker(s *Service, now time.Time, exclude map[string]bool) *picker {
	p := &picker{s: s, now: now, exclude: exclude, recentPenalty: day,
		cands: map[string]*scored{}, taken: map[string]bool{}, perArtist: map[string]int{}}
	p.scorer = p.score
	return p
}

// source is one candidate query of a mix. A narrow source is skipped when it has no artists
// or genres to narrow by (an empty filter would sample the whole library).
type source struct {
	src    string
	weight float64
	q      store.CandidateQuery
	narrow bool
}

func (p *picker) load(ctx context.Context, userID string, sources []source) error {
	if p.taste == nil {
		likes, err := p.s.taste(ctx, userID, p.now)
		if err != nil {
			return err
		}
		p.taste = likes
	}
	for _, src := range sources {
		if src.narrow && len(src.q.ArtistIDs) == 0 && len(src.q.GenreIDs) == 0 {
			continue
		}
		cands, err := p.s.st.RecommendCandidates(ctx, userID, src.q)
		if err != nil {
			return err
		}
		p.add(src.src, src.weight, cands)
	}
	return nil
}

// add scores candidates of a source; a track found by several sources keeps its best score.
func (p *picker) add(src string, weight float64, cands []store.Candidate) {
	for _, c := range cands {
		if p.exclude[c.ID] || c.Rating == 1 {
			continue
		}
		sc := p.scorer(c, weight)
		if old, ok := p.cands[c.ID]; ok {
			if sc > old.score {
				old.score, old.src = sc, src
			}
			continue
		}
		p.cands[c.ID] = &scored{Candidate: c, src: src, score: sc}
		p.order = append(p.order, c.ID)
	}
}

// Rediscover offers the favorites not played for rediscoverAfter, from a sample of
// rediscoverSample, and counts time unheard up to rediscoverFull.
const (
	rediscoverAfter  = 30 * day
	rediscoverFull   = 365 * day
	rediscoverSample = 25 * PicksSize
)

// rediscoverScore ranks a favorite by how much the user likes it times how long it has gone
// unheard. Liking: 1 + 0.5 × min(ln(1 + plays), 3), + 1 when starred, + 0.5 × (rating − 3)
// when rated, at least 0.1, times 1 − the penalty of its skips. Time unheard: 0.5 +
// ln(1 + d / 30 days) / ln(1 + 365 / 30) for d days since the last play, from about 0.77 at 30
// days to 1.5 at a year and beyond. A random factor in [0.75, 1.25) keeps the shelf changing.
func (p *picker) rediscoverScore(c store.Candidate, _ float64) float64 {
	like := 1 + math.Min(math.Log1p(float64(c.Plays)), 3)*0.5
	if c.Starred {
		like++
	}
	if c.Rating > 0 {
		like += float64(c.Rating-3) * 0.5
	}
	like = math.Max(like, 0.1) * (1 - p.taste.skipPenalty(c.ID))
	unheard := max(p.now.Sub(time.UnixMilli(c.PlayedAt)), rediscoverAfter)
	since := math.Min(math.Log1p(float64(unheard)/float64(rediscoverAfter))/math.Log1p(float64(rediscoverFull)/float64(rediscoverAfter)), 1)
	return like * (0.5 + since) * (0.75 + 0.5*p.s.rand())
}

// score: the source weight, the user's signals (star, rating, play count, net liking of the
// artist) and a random part for variety, minus penalties for songs played, offered or
// skipped recently.
func (p *picker) score(c store.Candidate, weight float64) float64 {
	sc := weight
	if c.Starred {
		sc += 0.35
	}
	if c.Rating > 0 {
		sc += float64(c.Rating-3) * 0.15
	}
	sc += math.Min(math.Log1p(float64(c.Plays)), 3) * 0.08
	if c.PlayedAt > 0 {
		since := p.now.Sub(time.UnixMilli(c.PlayedAt))
		switch {
		case since < p.recentPenalty:
			sc -= 1
		case since < 7*day:
			sc -= 0.25
		}
	}
	return sc + p.taste.artistBonus(artistOf(c)) - p.taste.skipPenalty(c.ID) - p.offered[c.ID] + p.s.rand()*0.4
}

// ranked returns the untaken candidates of src ("" = any source), best first.
func (p *picker) ranked(src string) []*scored {
	var out []*scored
	for _, id := range p.order {
		c := p.cands[id]
		if !p.taken[id] && (src == "" || c.src == src) {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b *scored) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	return out
}

// pickFrom takes up to n songs of src, at most perArtist per artist across everything picked.
func (p *picker) pickFrom(src string, n, perArtist int) []string {
	var out []string
	for _, c := range p.ranked(src) {
		if len(out) >= n {
			break
		}
		if p.perArtist[c.artist()] >= perArtist {
			continue
		}
		p.take(c)
		out = append(out, c.ID)
	}
	return out
}

// pick takes up to n songs from any source; when the per-artist cap leaves it short (a small
// library) the cap is lifted for the rest.
func (p *picker) pick(n, perArtist int) []string {
	if n <= 0 {
		return nil
	}
	out := p.pickFrom("", n, perArtist)
	for _, c := range p.ranked("") {
		if len(out) >= n {
			break
		}
		p.take(c)
		out = append(out, c.ID)
	}
	return out
}

func (p *picker) take(c *scored) {
	p.taken[c.ID] = true
	p.perArtist[c.artist()]++
}

// interleave merges groups round robin.
func interleave(groups [][]string) []string {
	var out []string
	for i := 0; ; i++ {
		added := false
		for _, g := range groups {
			if i < len(g) {
				out = append(out, g[i])
				added = true
			}
		}
		if !added {
			return out
		}
	}
}

// spread reorders picks so the same artist doesn't play twice in a row when another song can
// go in between: a later song by someone else is swapped in, or, when only that artist is
// left (a run at the end), the song moves back to the earliest gap between two other artists.
func (p *picker) spread(ids []string) []string {
	artist := func(id string) string { return p.cands[id].artist() }
	for i := 1; i < len(ids); i++ {
		a := artist(ids[i])
		if a != artist(ids[i-1]) {
			continue
		}
		swapped := false
		for j := i + 1; j < len(ids); j++ {
			if artist(ids[j]) != a {
				ids[i], ids[j] = ids[j], ids[i]
				swapped = true
				break
			}
		}
		if swapped {
			continue
		}
		for k := 0; k < i; k++ {
			if (k == 0 || artist(ids[k-1]) != a) && artist(ids[k]) != a {
				id := ids[i]
				copy(ids[k+1:i+1], ids[k:i])
				ids[k] = id
				break
			}
		}
	}
	return ids
}
