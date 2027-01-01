// Package recommend picks songs for a user from their own library: docs/architecture/contract.md §5.18.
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

const (
	DefaultMixSize = 10
	MaxMixSize     = 50
	MaxSeeds       = 10
	MaxExclude     = 1000
	DailySize      = 30
	WeeklySize     = 50
	PicksSize      = 12
	day            = 24 * time.Hour
	dailyKeep      = 30 * day
	weeklyKeep     = 12 * 7 * day
)

var ErrInvalid = errors.New("invalid recommendation request")

type Service struct {
	st            *store.Store
	now           func() time.Time
	rand          func() float64
	daily, weekly mixRows
}

func New(st *store.Store) *Service {
	return &Service{st: st, now: time.Now, rand: rand.Float64, daily: dailyRows{st}, weekly: weeklyRows{st}}
}

func (s *Service) KeepMixesInMemory() { s.daily, s.weekly = newMemoryRows(), newMemoryRows() }

type MixQuery struct {
	Seeds   []string
	Exclude []string
	Limit   int
	Similar bool
	only    *store.CandidateFilter
}

func (s *Service) Mix(ctx context.Context, userID string, q MixQuery) ([]model.Track, error) {
	return s.mix(ctx, userID, q, nil)
}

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
		{weight: 1.0, q: store.CandidateQuery{ArtistIDs: artists, Limit: sample, Only: q.only}, narrow: true},
		{weight: 0.8, q: store.CandidateQuery{ArtistIDs: similar, Limit: sample, Only: q.only}, narrow: true},
		{weight: 0.55, q: store.CandidateQuery{GenreIDs: genres, Limit: sample, Only: q.only}, narrow: true},
	}
	anything := source{weight: 0.25, q: store.CandidateQuery{Limit: 2 * limit, Only: q.only}}
	if !q.Similar {
		sources = append(sources, anything)
	}
	if err := p.load(ctx, userID, sources); err != nil {
		return nil, err
	}
	together, err := s.st.PlayedTogether(ctx, userID, store.TogetherQuery{Seeds: seedIDs, Skip: exclude, SkipArtists: artists,
		Since: now.Add(-togetherSpan).UnixMilli(), Limit: 2 * limit, Only: q.only})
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
		ids = append(ids, p.spread(p.pick(limit-len(ids), 2))...)
	}
	return s.tracks(ctx, userID, ids)
}

const togetherSpan = 2 * 365 * day

func togetherWeight(strength float64) float64 { return 0.6 + 0.3*min(2*strength, 1) }

type DailyMix struct {
	Date      string        `json:"date"`
	CreatedAt int64         `json:"createdAt"`
	Tracks    []model.Track `json:"tracks"`
}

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

type WeeklyMix struct {
	Week      string        `json:"week"`
	CreatedAt int64         `json:"createdAt"`
	Tracks    []model.Track `json:"tracks"`
}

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

func broken(stored []string, playable []model.Track) bool {
	return len(stored) > 0 && 2*len(playable) < len(stored)
}

func weekStart(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	back := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, loc).Format(time.DateOnly)
}

const (
	srcSimilar    = "similar"
	srcRediscover = "rediscover"
	srcDiscover   = "discover"
	srcFamiliar   = "familiar"
	srcFill       = "fill"
)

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
	dailyPlan = mixPlan{size: DailySize, perArtist: 2, recentPenalty: 3 * day, offered: []float64{0.8, 0.6, 0.4, 0.2},
		quota: []quota{{srcSimilar, 9}, {srcRediscover, 8}, {srcDiscover, 7}, {srcFamiliar, 6}}}
	weeklyPlan = mixPlan{size: WeeklySize, perArtist: 3, recentPenalty: 7 * day,
		quota: []quota{{srcDiscover, 16}, {srcSimilar, 14}, {srcRediscover, 12}, {srcFamiliar, 8}}}
)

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
	sample := func(n int) int { return n * plan.size / DailySize }
	sources := func(only *store.CandidateFilter) []source {
		return []source{
			{src: srcSimilar, weight: 0.9, q: store.CandidateQuery{ArtistIDs: similar, Limit: sample(150), Only: only}, narrow: true},
			{src: srcRediscover, weight: 0.9, q: store.CandidateQuery{Favorites: true, Played: store.PlayedBefore,
				Before: now.Add(-30 * day).UnixMilli(), Limit: sample(150), Only: only}},
			{src: srcDiscover, weight: 0.8, q: store.CandidateQuery{GenreIDs: genres, Played: store.PlayedNever, Limit: sample(150), Only: only}, narrow: true},
			{src: srcFamiliar, weight: 0.7, q: store.CandidateQuery{ArtistIDs: top, Limit: sample(100), Only: only}, narrow: true},
			{src: srcFamiliar, weight: 0.7, q: store.CandidateQuery{Favorites: true, Limit: sample(60), Only: only}},
			{src: srcFill, weight: 0.2, q: store.CandidateQuery{Limit: sample(120), Only: only}},
		}
	}
	wanted, err := s.wanted(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := p.load(ctx, userID, sources(&wanted)); err != nil {
		return nil, err
	}

	var groups [][]string
	for _, qt := range plan.quota {
		groups = append(groups, p.pickFrom(qt.src, qt.n, plan.perArtist))
	}
	picked := interleave(groups)
	picked = append(picked, p.pick(plan.size-len(picked), plan.perArtist)...)
	picked = p.spread(picked)
	if short := plan.size - len(picked); short > 0 && leavesOut(wanted) {
		if err := p.load(ctx, userID, sources(nil)); err != nil {
			return nil, err
		}
		picked = append(picked, p.spread(p.pick(short, plan.perArtist))...)
	}
	return picked, nil
}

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

type SongPicks struct {
	Quick      []model.Track         `json:"quick"`
	TryNew     []model.Track         `json:"tryNew"`
	OnRepeat   []model.Track         `json:"onRepeat"`
	Rediscover []model.Track         `json:"rediscover"`
	Reasons    map[string]PickReason `json:"reasons"`
}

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
	wanted, err := s.wanted(ctx, userID)
	if err != nil {
		return nil, err
	}
	p := newPicker(s, now, nil)
	p.taste = likes
	p.scorer = p.rediscoverScore
	unheard, err := s.candidates(ctx, userID, store.CandidateQuery{Favorites: true, Played: store.PlayedBefore,
		Before: now.Add(-rediscoverAfter).UnixMilli(), Limit: rediscoverSample}, wanted)
	if err != nil {
		return nil, err
	}
	p.add("", 1, unheard)
	rediscover, err := s.tracks(ctx, userID, p.spread(p.pick(PicksSize, 2)))
	if err != nil {
		return nil, err
	}

	tryNew, reasons, err := s.tryNew(ctx, userID, likes, wanted, nil)
	if err != nil {
		return nil, err
	}

	var exclude []string
	for _, t := range slices.Concat(onRepeat, rediscover, tryNew) {
		exclude = append(exclude, t.ID)
	}
	quick, err := s.quick(ctx, userID, exclude, likes, wanted)
	if err != nil {
		return nil, err
	}
	return &SongPicks{Quick: quick, TryNew: tryNew, OnRepeat: onRepeat, Rediscover: rediscover, Reasons: reasons}, nil
}

func (s *Service) quick(ctx context.Context, userID string, exclude []string, likes *taste, wanted store.CandidateFilter) ([]model.Track, error) {
	// Left out of the samples too, or a sample of a small library holds little else.
	wanted.Exclude = exclude
	quick, err := s.mix(ctx, userID, MixQuery{Exclude: exclude, Limit: PicksSize, only: &wanted}, likes)
	if err != nil {
		return nil, err
	}
	short := PicksSize - len(quick)
	if short == 0 || !leavesOut(wanted) {
		return quick, nil
	}
	for _, t := range quick {
		exclude = append(exclude, t.ID)
	}
	rest, err := s.mix(ctx, userID, MixQuery{Exclude: exclude, Limit: short, only: &store.CandidateFilter{Exclude: exclude}}, likes)
	if err != nil {
		return nil, err
	}
	return append(quick, rest...), nil
}

// wanted is what the user's preferences let into recommendations.
func (s *Service) wanted(ctx context.Context, userID string) (store.CandidateFilter, error) {
	p, err := s.st.GetPreferences(ctx, userID)
	if err != nil {
		return store.CandidateFilter{}, err
	}
	f := store.CandidateFilter{NoInstrumentals: p.SkipInstrumentals}
	if p.SkipLongTracks {
		f.ShorterThan = float64(p.LongTrackMinutes) * 60
	}
	return f, nil
}

func leavesOut(f store.CandidateFilter) bool { return f.NoInstrumentals || f.ShorterThan > 0 }

// candidates: like in the player's queue, preferences that would leave no song leave nothing out.
func (s *Service) candidates(ctx context.Context, userID string, q store.CandidateQuery, wanted store.CandidateFilter) ([]store.Candidate, error) {
	q.Only = &wanted
	cands, err := s.st.RecommendCandidates(ctx, userID, q)
	if err != nil || len(cands) > 0 || !leavesOut(wanted) {
		return cands, err
	}
	q.Only = nil
	return s.st.RecommendCandidates(ctx, userID, q)
}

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

type scored struct {
	store.Candidate
	src   string
	score float64
}

func (c *scored) artist() string { return artistOf(c.Candidate) }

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
	recentPenalty time.Duration
	offered       map[string]float64
	taste         *taste
	scorer        func(c store.Candidate, weight float64) float64
	cands         map[string]*scored
	order         []string
	taken         map[string]bool
	perArtist     map[string]int
}

func newPicker(s *Service, now time.Time, exclude map[string]bool) *picker {
	p := &picker{s: s, now: now, exclude: exclude, recentPenalty: day,
		cands: map[string]*scored{}, taken: map[string]bool{}, perArtist: map[string]int{}}
	p.scorer = p.score
	return p
}

// narrow: skipped without artists or genres, as an empty filter would sample the whole library.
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

const (
	rediscoverAfter  = 30 * day
	rediscoverFull   = 365 * day
	rediscoverSample = 25 * PicksSize
)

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
