// Package nowplaying remembers what each user is playing: docs/architecture/contract.md §5.6.
package nowplaying

import (
	"sort"
	"sync"
	"time"
)

const TTL = 15 * time.Minute

type Entry struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	TrackID  string `json:"trackId"`
	Player   string `json:"player"`
	Since    int64  `json:"since"`
}

type Tracker struct {
	mu      sync.Mutex
	entries map[string]Entry
	now     func() time.Time
}

func New() *Tracker { return &Tracker{entries: map[string]Entry{}, now: time.Now} }

func key(e Entry) string { return e.UserID + "\x00" + e.Player }

func (t *Tracker) Set(e Entry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e.Since == 0 {
		e.Since = t.now().UnixMilli()
	}
	t.entries[key(e)] = e
}

func (t *Tracker) Remove(userID, player string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.entries, key(Entry{UserID: userID, Player: player}))
}

func (t *Tracker) List() []Entry {
	t.mu.Lock()
	defer t.mu.Unlock()
	cutoff := t.now().Add(-TTL).UnixMilli()
	out := make([]Entry, 0, len(t.entries))
	for k, e := range t.entries {
		if e.Since < cutoff {
			delete(t.entries, k)
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Since != out[j].Since {
			return out[i].Since > out[j].Since
		}
		return key(out[i]) < key(out[j])
	})
	return out
}
