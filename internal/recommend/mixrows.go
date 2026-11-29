package recommend

import (
	"context"
	"slices"
	"sync"

	"rainy/internal/store"
)

// storedMix is a daily or weekly mix as kept between requests. period is its local day, or
// the local date of its week's Monday.
type storedMix struct {
	period    string
	ids       []string
	createdAt int64
}

// mixRows keeps the daily or the weekly mixes: in the database, or in memory on a read-only
// server (KeepMixesInMemory).
type mixRows interface {
	// get returns the user's mix of period (store.ErrNotFound when none was made).
	get(ctx context.Context, userID, period string) (storedMix, error)
	// save keeps m unless the user already has a mix of its period (the first one wins),
	// drops the user's mixes created before pruneBefore (unix ms), and returns the kept mix.
	save(ctx context.Context, userID string, m storedMix, pruneBefore int64) (storedMix, error)
	// replace swaps the user's mix of m's period for m unless another request replaced it
	// first (only a mix still created at prevCreatedAt changes), and returns the kept mix.
	replace(ctx context.Context, userID string, m storedMix, prevCreatedAt int64) (storedMix, error)
}

// dailyRows keeps daily mixes in the database.
type dailyRows struct{ st *store.Store }

func (r dailyRows) get(ctx context.Context, userID, period string) (storedMix, error) {
	return fromDaily(r.st.GetDailyMix(ctx, userID, period))
}

func (r dailyRows) save(ctx context.Context, userID string, m storedMix, pruneBefore int64) (storedMix, error) {
	return fromDaily(r.st.SaveDailyMix(ctx, userID, store.DailyMixRow{Day: m.period, TrackIDs: m.ids, CreatedAt: m.createdAt}, pruneBefore))
}

func (r dailyRows) replace(ctx context.Context, userID string, m storedMix, prevCreatedAt int64) (storedMix, error) {
	return fromDaily(r.st.ReplaceDailyMix(ctx, userID, store.DailyMixRow{Day: m.period, TrackIDs: m.ids, CreatedAt: m.createdAt}, prevCreatedAt))
}

func fromDaily(row *store.DailyMixRow, err error) (storedMix, error) {
	if err != nil {
		return storedMix{}, err
	}
	return storedMix{period: row.Day, ids: row.TrackIDs, createdAt: row.CreatedAt}, nil
}

// weeklyRows keeps weekly mixes in the database.
type weeklyRows struct{ st *store.Store }

func (r weeklyRows) get(ctx context.Context, userID, period string) (storedMix, error) {
	return fromWeekly(r.st.GetWeeklyMix(ctx, userID, period))
}

func (r weeklyRows) save(ctx context.Context, userID string, m storedMix, pruneBefore int64) (storedMix, error) {
	return fromWeekly(r.st.SaveWeeklyMix(ctx, userID, store.WeeklyMixRow{Week: m.period, TrackIDs: m.ids, CreatedAt: m.createdAt}, pruneBefore))
}

func (r weeklyRows) replace(ctx context.Context, userID string, m storedMix, prevCreatedAt int64) (storedMix, error) {
	return fromWeekly(r.st.ReplaceWeeklyMix(ctx, userID, store.WeeklyMixRow{Week: m.period, TrackIDs: m.ids, CreatedAt: m.createdAt}, prevCreatedAt))
}

func fromWeekly(row *store.WeeklyMixRow, err error) (storedMix, error) {
	if err != nil {
		return storedMix{}, err
	}
	return storedMix{period: row.Week, ids: row.TrackIDs, createdAt: row.CreatedAt}, nil
}

// memoryRows keeps mixes in memory with the database's rules: one per user and period, the
// first one wins, older ones are dropped. They are lost on restart.
type memoryRows struct {
	mu    sync.Mutex
	mixes map[string]map[string]storedMix // user id → period → mix
}

func newMemoryRows() *memoryRows { return &memoryRows{mixes: map[string]map[string]storedMix{}} }

func (r *memoryRows) get(_ context.Context, userID, period string) (storedMix, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.mixes[userID][period]
	if !ok {
		return storedMix{}, store.ErrNotFound
	}
	return clone(m), nil
}

func (r *memoryRows) save(_ context.Context, userID string, m storedMix, pruneBefore int64) (storedMix, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	user := r.mixes[userID]
	if user == nil {
		user = map[string]storedMix{}
		r.mixes[userID] = user
	}
	for period, old := range user {
		if old.createdAt < pruneBefore {
			delete(user, period)
		}
	}
	if old, ok := user[m.period]; ok {
		return clone(old), nil
	}
	user[m.period] = clone(m)
	return clone(m), nil
}

func (r *memoryRows) replace(_ context.Context, userID string, m storedMix, prevCreatedAt int64) (storedMix, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.mixes[userID][m.period]
	if !ok {
		return storedMix{}, store.ErrNotFound
	}
	if old.createdAt != prevCreatedAt {
		return clone(old), nil
	}
	r.mixes[userID][m.period] = clone(m)
	return clone(m), nil
}

func clone(m storedMix) storedMix {
	m.ids = slices.Clone(m.ids)
	if m.ids == nil {
		m.ids = []string{}
	}
	return m
}
