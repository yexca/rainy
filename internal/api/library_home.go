package api

import (
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"

	"rainy/internal/model"
	"rainy/internal/store"
)

// homeShelfSize is the number of albums per home shelf.
const homeShelfSize = 12

// homeRecentWindow is how long a newly added album stays on the home "Recently added" shelf.
const homeRecentWindow = 14 * 24 * time.Hour

// homeStats are the library totals shown on the home page.
type homeStats struct {
	Tracks  int `json:"tracks"`
	Albums  int `json:"albums"`
	Artists int `json:"artists"`
}

// home is the GET /api/home response.
type home struct {
	RecentlyAdded  []model.Album `json:"recentlyAdded"`
	RecentlyPlayed []model.Album `json:"recentlyPlayed"`
	Random         []model.Album `json:"random"`
	Stats          homeStats     `json:"stats"`
}

// libHome serves the home page shelves and totals, leaving program shows and episodes out;
// the queries run concurrently on the reader pool. Discover keeps its albums for discoverTTL
// unless ?reshuffle=1 asks for new ones.
func (a *API) libHome(w http.ResponseWriter, r *http.Request) {
	uid := userFrom(r).ID
	st := a.app.Store
	g, ctx := errgroup.WithContext(r.Context())
	var h home

	shelf := func(dst *[]model.Album, q store.AlbumQuery) {
		g.Go(func() error {
			q.UserID, q.Limit, q.Programs, q.NoTotal = uid, homeShelfSize, store.ProgramsExclude, true
			albums, _, err := st.ListAlbums(ctx, q)
			*dst = nonNil(albums)
			return err
		})
	}
	recent := time.Now().Add(-homeRecentWindow).UnixMilli()
	shelf(&h.RecentlyAdded, store.AlbumQuery{Sort: "recent", CreatedAfter: recent})
	shelf(&h.RecentlyPlayed, store.AlbumQuery{Played: true, Sort: "played"})
	g.Go(func() error {
		albums, err := a.discoverShelf(ctx, uid, queryBool(r, "reshuffle"))
		h.Random = nonNil(albums)
		return err
	})
	g.Go(func() error {
		n, err := st.CountAlbums(ctx, store.AlbumQuery{Programs: store.ProgramsExclude})
		h.Stats.Albums = n
		return err
	})
	g.Go(func() error {
		n, err := st.CountTracks(ctx)
		h.Stats.Tracks = n
		return err
	})
	g.Go(func() error {
		_, n, err := st.ListArtists(ctx, store.ArtistQuery{AlbumArtistsOnly: true, ExcludePrograms: true, Limit: 1})
		h.Stats.Artists = n
		return err
	})
	if err := g.Wait(); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}
