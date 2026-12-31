package api

import (
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

const (
	defaultPageLimit = 50
	maxPageLimit     = 1000
	maxRandomSize    = 500
	maxSearchLimit   = 500
	maxIDsPerRequest = 1000
	topTracksCount   = 10
	defaultSimilar   = 12
	maxSimilar       = 50
)

func (a *API) routesLibrary(r routes) {
	r.get("/home", a.libHome, flag("reshuffle"))
	r.get("/albums", a.libAlbums, text("q"), text("artistId"), text("genre"), libraryID(), years(), flag("starred"),
		oneOf("programs", "include", "only"), sorting(store.AlbumSorts()), paging(maxPageLimit))
	r.get("/albums/{id}", a.libAlbum)
	artistFilters := inputs{text("q"), libraryID(), flag("all"), flag("starred"), oneOf("programs", "include")}
	r.get("/artists", a.libArtists, artistFilters, sorting(store.ArtistSorts()), paging(maxPageLimit))
	r.get("/artists/index", a.libArtistIndex, artistFilters, ordering())
	r.get("/artists/{id}", a.libArtist)
	r.get("/artists/{id}/similar", a.libSimilarArtists, integer("limit", 1, maxSimilar))
	r.get("/tracks", a.libTracks, text("q"), text("albumId"), text("artistId"), text("genre"), libraryID(), text("dir"),
		text("dirPrefix"), years(), flag("starred"), oneOf("missing", "include", "only"), list("ids", maxIDsPerRequest),
		oneOf("programs", "include", "only"), sorting(store.TrackSorts()), paging(maxPageLimit))
	r.get("/tracks/{id}", a.libTrack)
	r.get("/tracks/{id}/segments", a.libTrackSegments)
	r.get("/genres", a.libGenres)
	r.get("/years", a.libYears)
	r.get("/search", a.libSearch, text("q"), libraryID(), integer("artists", 0, maxSearchLimit), integer("albums", 0, maxSearchLimit),
		integer("tracks", 0, maxSearchLimit))
	r.get("/starred", a.libStarred)
	r.get("/random", a.libRandom, integer("size", 1, maxRandomSize), text("genre"), years())
	r.get("/recent-tracks", a.libRecentTracks, integer("limit", 1, maxRandomSize))
}

func yearRange(r *http.Request) (from, to int) {
	return max(queryInt(r, "fromYear", 0), 0), max(queryInt(r, "toYear", 0), 0)
}

func (a *API) libAlbums(w http.ResponseWriter, r *http.Request) {
	offset, limit, sort, order := pageParams(r, defaultPageLimit, maxPageLimit)
	seed, err := randomSeed(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	from, to := yearRange(r)
	q := r.URL.Query()
	albums, total, err := a.app.Store.ListAlbums(r.Context(), store.AlbumQuery{
		UserID:    userFrom(r).ID,
		Q:         strings.TrimSpace(q.Get("q")),
		ArtistID:  q.Get("artistId"),
		Genre:     q.Get("genre"),
		LibraryID: queryInt64(r, "libraryId", 0),
		FromYear:  from,
		ToYear:    to,
		Starred:   queryBool(r, "starred"),
		Programs:  browsePrograms(r, queryBool(r, "starred"), sort),
		Sort:      sort,
		Order:     order,
		Seed:      seed,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writePage(w, albums, total)
}

type albumDetail struct {
	model.Album
	Tracks         []model.Track    `json:"tracks"`
	Discs          []int            `json:"discs"`
	DiscArt        []model.DiscArt  `json:"discArt"`
	CoverIsDisc    bool             `json:"coverIsDisc"`
	EpisodesByDate bool             `json:"episodesByDate"`
	Bookmarks      []model.Bookmark `json:"bookmarks"`
}

func (a *API) libAlbum(w http.ResponseWriter, r *http.Request) {
	ctx, uid := r.Context(), userFrom(r).ID
	album, err := a.app.Store.GetAlbum(ctx, chi.URLParam(r, "id"), uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tracks, _, err := a.app.Store.ListTracks(ctx, store.TrackQuery{UserID: uid, AlbumID: album.ID, Sort: "track"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	art, err := a.app.Store.AlbumDiscArt(ctx, album.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if _, restricted := store.LibraryScope(ctx); restricted && len(art) > 0 {
		if lib, lerr := a.app.Store.GetLibrary(ctx, album.LibraryID); lerr == nil {
			filtered := art[:0]
			for _, d := range art {
				if rel, rerr := util.ToRel(lib.Path, d.Path); rerr == nil && store.CanReadPath(ctx, lib.ID, rel) {
					filtered = append(filtered, d)
				}
			}
			art = filtered
		} else {
			art = []model.DiscArt{}
		}
	}
	for i := range art {
		art[i].CoverArt = util.DiscCoverArtID(album.ID, art[i].Disc, album.UpdatedAt)
	}
	episodesByDate, bookmarks := false, []model.Bookmark{}
	if album.Program {
		episodesByDate = store.OrderEpisodes(tracks)
		ids := make([]string, len(tracks))
		for i := range tracks {
			ids[i] = tracks[i].ID
		}
		if bookmarks, err = a.app.Store.TrackBookmarks(ctx, uid, ids); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, albumDetail{
		Album: *album, Tracks: nonNil(tracks), Discs: discNumbers(tracks), DiscArt: art,
		CoverIsDisc:    len(art) > 0 && album.CoverPath == "" && album.CoverTrackID == "",
		EpisodesByDate: episodesByDate, Bookmarks: nonNil(bookmarks),
	})
}

func discNumbers(tracks []model.Track) []int {
	discs := []int{}
	for _, t := range tracks {
		if !slices.Contains(discs, t.DiscNumber) {
			discs = append(discs, t.DiscNumber)
		}
	}
	slices.Sort(discs)
	return discs
}

func artistQuery(r *http.Request) (store.ArtistQuery, error) {
	offset, limit, sort, order := pageParams(r, defaultPageLimit, maxPageLimit)
	seed, err := randomSeed(r)
	return store.ArtistQuery{
		UserID:           userFrom(r).ID,
		Q:                strings.TrimSpace(r.URL.Query().Get("q")),
		LibraryID:        queryInt64(r, "libraryId", 0),
		AlbumArtistsOnly: !queryBool(r, "all"),
		Starred:          queryBool(r, "starred"),
		ExcludePrograms:  browsePrograms(r, queryBool(r, "starred"), sort) == store.ProgramsExclude,
		Sort:             sort,
		Order:            order,
		Seed:             seed,
		Offset:           offset,
		Limit:            limit,
	}, err
}

func (a *API) libArtists(w http.ResponseWriter, r *http.Request) {
	q, err := artistQuery(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	artists, total, err := a.app.Store.ListArtists(r.Context(), q)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writePage(w, artists, total)
}

func (a *API) libArtistIndex(w http.ResponseWriter, r *http.Request) {
	q, err := artistQuery(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	q.Sort = "name"
	letters, err := a.app.Store.ArtistIndex(r.Context(), q)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, letters)
}

type artistDetail struct {
	model.Artist
	Albums      []model.Album        `json:"albums"`
	AppearsOn   []model.Album        `json:"appearsOn"`
	GroupAlbums []model.Album        `json:"groupAlbums"`
	Programs    []model.Album        `json:"programs"`
	TopTracks   []model.Track        `json:"topTracks"`
	Members     []model.ArtistMember `json:"members"`
	MemberOf    []model.ArtistMember `json:"memberOf"`
	Names       *model.ArtistAliases `json:"names"`
}

func (a *API) libArtist(w http.ResponseWriter, r *http.Request) {
	ctx, uid := r.Context(), userFrom(r).ID
	artist, err := a.app.Store.GetArtist(ctx, chi.URLParam(r, "id"), uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	albums, _, err := a.app.Store.ListAlbums(ctx, store.AlbumQuery{UserID: uid, ArtistID: artist.ID, Programs: store.ProgramsExclude,
		Sort: "year", Order: "desc"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if artist.AlbumCount, artist.SongCount, err = a.app.Store.ArtistMusicCounts(ctx, artist.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	programs, _, err := a.app.Store.ListAlbums(ctx, store.AlbumQuery{UserID: uid, ArtistID: artist.ID, Programs: store.ProgramsOnly,
		Sort: "recent"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	appearsOn, err := a.app.Store.AlbumsAppearsOn(ctx, artist.ID, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	music := make([]model.Album, 0, len(appearsOn))
	for _, al := range appearsOn {
		if al.Program {
			programs = append(programs, al)
		} else {
			music = append(music, al)
		}
	}
	top, err := a.artistTopTracks(r, artist.ID, topTracksCount)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	members, memberOf, err := a.app.Store.ArtistMembers(ctx, artist.ID, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	groupAlbums := []model.Album{}
	if len(memberOf) > 0 {
		if groupAlbums, err = a.app.Store.GroupAlbums(ctx, artist.ID, uid); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	names, err := a.app.Store.ArtistAliases(ctx, artist.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, artistDetail{Artist: *artist, Albums: nonNil(albums), AppearsOn: music, GroupAlbums: groupAlbums,
		Programs: nonNil(programs), TopTracks: top, Members: members, MemberOf: memberOf, Names: names})
}

func (a *API) libSimilarArtists(w http.ResponseWriter, r *http.Request) {
	ctx, uid := r.Context(), userFrom(r).ID
	artist, err := a.app.Store.GetArtist(ctx, chi.URLParam(r, "id"), uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	similar, err := a.app.Store.SimilarArtists(ctx, artist.ID, uid, min(max(queryInt(r, "limit", defaultSimilar), 0), maxSimilar))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, similar)
}

func (a *API) artistTopTracks(r *http.Request, artistID string, n int) ([]model.Track, error) {
	ctx, uid := r.Context(), userFrom(r).ID
	top, _, err := a.app.Store.ListTracks(ctx, store.TrackQuery{UserID: uid, ArtistID: artistID, Played: true,
		Programs: store.ProgramsExclude, Sort: "frequent", Limit: n})
	if err != nil {
		return nil, err
	}
	top = nonNil(top)
	if len(top) >= n {
		return top, nil
	}
	fill, _, err := a.app.Store.ListTracks(ctx, store.TrackQuery{UserID: uid, ArtistID: artistID,
		Programs: store.ProgramsExclude, Sort: "random", Limit: n + len(top)})
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(top))
	for _, t := range top {
		seen[t.ID] = true
	}
	for _, t := range fill {
		if len(top) >= n {
			break
		}
		if !seen[t.ID] {
			seen[t.ID] = true
			top = append(top, t)
		}
	}
	return top, nil
}

func (a *API) libTracks(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	offset, limit, sort, order := pageParams(r, defaultPageLimit, maxPageLimit)
	seed, err := randomSeed(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	from, to := yearRange(r)
	q := r.URL.Query()
	tq := store.TrackQuery{
		UserID:    u.ID,
		Q:         strings.TrimSpace(q.Get("q")),
		AlbumID:   q.Get("albumId"),
		ArtistID:  q.Get("artistId"),
		Genre:     q.Get("genre"),
		LibraryID: queryInt64(r, "libraryId", 0),
		Dir:       q.Get("dir"),
		DirPrefix: q.Get("dirPrefix"),
		FromYear:  from,
		ToYear:    to,
		Starred:   queryBool(r, "starred"),
		Sort:      sort,
		Order:     order,
		Seed:      seed,
		Offset:    offset,
		Limit:     limit,
	}
	switch m := q.Get("missing"); {
	case u.CanEdit() && (m == "include" || m == "only"):
		tq.Missing = m
	case m != "" && isV1(r):
		writeErr(w, r, forbidden("only library managers can list missing tracks"))
		return
	}
	ids := queryList(r, "ids")
	if q.Has("ids") {
		if len(ids) > maxIDsPerRequest {
			writeErr(w, r, badRequest("at most %d ids per request", maxIDsPerRequest))
			return
		}
		tq.IDs = nonNil(ids)
	}
	narrowed := tq.IDs != nil || tq.AlbumID != "" || tq.Dir != "" || tq.DirPrefix != "" || tq.Starred
	tq.Programs = browsePrograms(r, narrowed, sort)
	if tq.IDs != nil && sort == "" {
		tq.Offset, tq.Limit = 0, 0
		tracks, _, err := a.app.Store.ListTracks(r.Context(), tq)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		tracks = orderByIDs(tracks, ids)
		total := len(tracks)
		start := min(offset, total)
		writePage(w, tracks[start:min(start+limit, total)], total)
		return
	}
	tracks, total, err := a.app.Store.ListTracks(r.Context(), tq)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writePage(w, tracks, total)
}

func orderByIDs(tracks []model.Track, ids []string) []model.Track {
	byID := make(map[string]model.Track, len(tracks))
	for _, t := range tracks {
		byID[t.ID] = t
	}
	out := make([]model.Track, 0, len(tracks))
	for _, id := range ids {
		if t, ok := byID[id]; ok {
			out = append(out, t)
			delete(byID, id)
		}
	}
	return out
}

func (a *API) libTrack(w http.ResponseWriter, r *http.Request) {
	t, err := a.app.Store.GetTrack(r.Context(), chi.URLParam(r, "id"), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *API) libTrackSegments(w http.ResponseWriter, r *http.Request) {
	t, err := a.app.Store.GetTrack(r.Context(), chi.URLParam(r, "id"), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	segs, err := a.app.Store.ListSegments(r.Context(), t.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, segs)
}

func (a *API) libGenres(w http.ResponseWriter, r *http.Request) {
	genres, err := a.app.Store.ListGenres(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(genres))
}

func (a *API) libYears(w http.ResponseWriter, r *http.Request) {
	years, err := a.app.Store.ListYears(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(years))
}

func (a *API) libSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, store.SearchResult{Artists: []model.Artist{}, Albums: []model.Album{}, Tracks: []model.Track{}})
		return
	}
	limit := func(name string, def int) int { return min(max(queryInt(r, name, def), 0), maxSearchLimit) }
	res, err := a.app.Store.Search(r.Context(), store.SearchQuery{
		UserID:      userFrom(r).ID,
		Q:           q,
		LibraryID:   queryInt64(r, "libraryId", 0),
		ArtistLimit: limit("artists", 6),
		AlbumLimit:  limit("albums", 12),
		TrackLimit:  limit("tracks", 30),
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) libStarred(w http.ResponseWriter, r *http.Request) {
	ctx, uid := r.Context(), userFrom(r).ID
	artists, _, err := a.app.Store.ListArtists(ctx, store.ArtistQuery{UserID: uid, Starred: true, Sort: "starred"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	albums, _, err := a.app.Store.ListAlbums(ctx, store.AlbumQuery{UserID: uid, Starred: true, Sort: "starred"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tracks, _, err := a.app.Store.ListTracks(ctx, store.TrackQuery{UserID: uid, Starred: true, Sort: "starred"})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, store.SearchResult{Artists: nonNil(artists), Albums: nonNil(albums), Tracks: nonNil(tracks)})
}

func (a *API) libRandom(w http.ResponseWriter, r *http.Request) {
	size := queryInt(r, "size", defaultPageLimit)
	if size <= 0 {
		size = defaultPageLimit
	}
	from, to := yearRange(r)
	tracks, _, err := a.app.Store.ListTracks(r.Context(), store.TrackQuery{
		UserID:   userFrom(r).ID,
		Genre:    r.URL.Query().Get("genre"),
		FromYear: from,
		ToYear:   to,
		Programs: store.ProgramsExclude,
		Sort:     "random",
		Limit:    min(size, maxRandomSize),
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(tracks))
}

func (a *API) libRecentTracks(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", defaultPageLimit)
	if limit <= 0 {
		limit = defaultPageLimit
	}
	tracks, err := a.app.Store.RecentlyPlayedTracks(r.Context(), userFrom(r).ID, min(limit, maxRandomSize))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(tracks))
}

func randomSeed(r *http.Request) (uint32, error) {
	v := strings.TrimSpace(r.URL.Query().Get("seed"))
	if v == "" {
		return 0, nil
	}
	seed, err := strconv.ParseUint(v, 10, 32)
	if err != nil || seed == 0 {
		return 0, badRequest("seed must be an integer from 1 to %d", uint32(math.MaxUint32))
	}
	return uint32(seed), nil
}
