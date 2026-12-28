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

// List limits (docs/architecture/contract.md §7).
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

// routesLibrary registers the library browsing endpoints (docs/architecture/contract.md §7.2); mounted
// behind auth.RequireUser.
func (a *API) routesLibrary(r chi.Router) {
	r.Get("/home", a.libHome)
	r.Get("/albums", a.libAlbums)
	r.Get("/albums/{id}", a.libAlbum)
	r.Get("/artists", a.libArtists)
	r.Get("/artists/index", a.libArtistIndex)
	r.Get("/artists/{id}", a.libArtist)
	r.Get("/artists/{id}/similar", a.libSimilarArtists)
	r.Get("/tracks", a.libTracks)
	r.Get("/tracks/{id}", a.libTrack)
	r.Get("/tracks/{id}/segments", a.libTrackSegments)
	r.Get("/genres", a.libGenres)
	r.Get("/search", a.libSearch)
	r.Get("/starred", a.libStarred)
	r.Get("/random", a.libRandom)
	r.Get("/recent-tracks", a.libRecentTracks)
}

// yearRange reads ?fromYear and ?toYear (0 = unbounded).
func yearRange(r *http.Request) (from, to int) {
	return max(queryInt(r, "fromYear", 0), 0), max(queryInt(r, "toYear", 0), 0)
}

// ---- albums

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

// albumDetail is `Album & {tracks, discs, discArt, coverIsDisc}`.
type albumDetail struct {
	model.Album
	Tracks  []model.Track   `json:"tracks"`
	Discs   []int           `json:"discs"`
	DiscArt []model.DiscArt `json:"discArt"`
	// CoverIsDisc: the album has no folder image or embedded picture, so its cover is the
	// disc art of its lowest disc.
	CoverIsDisc bool `json:"coverIsDisc"`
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
	writeJSON(w, http.StatusOK, albumDetail{
		Album: *album, Tracks: nonNil(tracks), Discs: discNumbers(tracks), DiscArt: art,
		CoverIsDisc: len(art) > 0 && album.CoverPath == "" && album.CoverTrackID == "",
	})
}

// discNumbers returns the distinct disc numbers of tracks in ascending order (never nil).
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

// ---- artists

// artistQuery reads the filters, sort and page of an artist list request; /artists/index
// reads the same filters, so its letters match the list.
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

// libArtistIndex returns the letters of the artist list sorted by name, with the same
// filters as /artists: the A–Z rail of the web artists page.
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

// artistDetail is `Artist & {albums, appearsOn, groupAlbums, programs, topTracks, members, memberOf, names}`.
type artistDetail struct {
	model.Artist
	Albums      []model.Album        `json:"albums"`
	AppearsOn   []model.Album        `json:"appearsOn"`
	GroupAlbums []model.Album        `json:"groupAlbums"` // of the groups in MemberOf, neither in Albums nor AppearsOn
	Programs    []model.Album        `json:"programs"`    // program shows of the artist, then those it appears in
	TopTracks   []model.Track        `json:"topTracks"`
	Members     []model.ArtistMember `json:"members"`  // when the artist is a group
	MemberOf    []model.ArtistMember `json:"memberOf"` // the groups the artist is a member of
	Names       *model.ArtistAliases `json:"names"`    // when other names are merged into the artist, else null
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
	// The page counts music only, like its albums and top songs.
	if artist.AlbumCount, artist.SongCount, err = a.app.Store.ArtistMusicCounts(ctx, artist.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	// Program shows stay out of the albums and top songs but get a list of their own, so the
	// page of an artist known only from programs is not empty.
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

// libSimilarArtists answers apart from the artist's page, which does not wait for it.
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

// artistTopTracks returns up to n of the artist's tracks outside program folders: the
// user's most played first, then random others to fill up.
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

// ---- tracks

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
	// Missing files are only visible to library managers.
	if m := q.Get("missing"); u.CanEdit() && (m == "include" || m == "only") {
		tq.Missing = m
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
		// No explicit sort: keep the order of the requested ids.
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

// orderByIDs orders tracks like ids (first occurrence wins; tracks not in ids dropped).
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

// libTrackSegments lists the songs inside a readable track's file (empty without a sheet).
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

// ---- genres, search, starred, random, recent

func (a *API) libGenres(w http.ResponseWriter, r *http.Request) {
	genres, err := a.app.Store.ListGenres(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(genres))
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

// randomSeed reads ?seed, which fixes the order of a list with sort=random: an integer from
// 1 to 4294967295, 0 when absent (a new order for every request).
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
