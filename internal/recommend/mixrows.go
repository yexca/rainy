package recommend

import (
	"context"
	"slices"
	"sync"

	"rainy/internal/store"
)

type storedMix struct {
	period    string
	ids       []string
	createdAt int64
}

type mixRows interface {
	get(ctx context.Context, userID, period string) (storedMix, error)
	save(ctx context.Context, userID string, m storedMix, pruneBefore int64) (storedMix, error)
	replace(ctx context.Context, userID string, m storedMix, prevCreatedAt int64) (storedMix, error)
}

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

type memoryRows struct {
	mu    sync.Mutex
	mixes map[string]map[string]storedMix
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
