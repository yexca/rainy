package api

import (
	"context"
	"sync"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

const discoverTTL = time.Hour

type discoverCache struct {
	mu    sync.Mutex
	users map[string]discoverPick
}

type discoverPick struct {
	ids     []string
	expires time.Time
}

func (c *discoverCache) get(userID string, now time.Time) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.users[userID]
	if !ok || !now.Before(p.expires) {
		return nil, false
	}
	return p.ids, true
}

func (c *discoverCache) put(userID string, ids []string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.users == nil {
		c.users = map[string]discoverPick{}
	}
	for id, p := range c.users {
		if !now.Before(p.expires) {
			delete(c.users, id)
		}
	}
	c.users[userID] = discoverPick{ids: ids, expires: now.Add(discoverTTL)}
}

func (a *API) discoverShelf(ctx context.Context, userID string, reshuffle bool) ([]model.Album, error) {
	st := a.app.Store
	q := store.AlbumQuery{UserID: userID, Limit: homeShelfSize, Programs: store.ProgramsExclude, NoTotal: true}
	now := time.Now()
	if ids, ok := a.discover.get(userID, now); ok && !reshuffle {
		cached := q
		cached.IDs = ids
		albums, _, err := st.ListAlbums(ctx, cached)
		if err != nil {
			return nil, err
		}
		fresh := len(albums) == len(ids)
		if fresh && len(ids) < homeShelfSize {
			n, err := st.CountAlbums(ctx, store.AlbumQuery{UserID: userID, Programs: store.ProgramsExclude})
			if err != nil {
				return nil, err
			}
			fresh = n == len(ids)
		}
		if fresh {
			return orderAlbumsByIDs(albums, ids), nil
		}
	}
	q.Sort = "random"
	albums, _, err := st.ListAlbums(ctx, q)
	if err != nil {
		return nil, err
	}
	if len(albums) > 0 {
		ids := make([]string, len(albums))
		for i, al := range albums {
			ids[i] = al.ID
		}
		a.discover.put(userID, ids, now)
	}
	return albums, nil
}

func orderAlbumsByIDs(albums []model.Album, ids []string) []model.Album {
	byID := make(map[string]model.Album, len(albums))
	for _, al := range albums {
		byID[al.ID] = al
	}
	out := make([]model.Album, 0, len(albums))
	for _, id := range ids {
		if al, ok := byID[id]; ok {
			out = append(out, al)
			delete(byID, id)
		}
	}
	return out
}
