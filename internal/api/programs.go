package api

import (
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/store"
)

const maxBookmarkIDs = maxIDsPerRequest

func (a *API) routesPrograms(r routes) {
	r.get("/programs", a.programShows)
	r.get("/bookmarks", a.bookmarkList, list("trackIds", maxBookmarkIDs))
	r.put("/bookmarks/{trackId}", a.bookmarkSet, takes[bookmarkBody]())
	r.delete("/bookmarks/{trackId}", a.bookmarkDelete, integer("ageMs", 0, math.MaxInt64).need())
}

func browsePrograms(r *http.Request, narrowed bool, sort string) string {
	asked := r.URL.Query().Get("programs")
	if asked == "" || !isV1(r) { // the old /api does not listen to it here
		if narrowed {
			return store.ProgramsAll
		}
		if sort == "random" {
			return store.ProgramsExclude
		}
	}
	switch asked {
	case "include":
		return store.ProgramsAll
	case "only":
		return store.ProgramsOnly
	}
	return store.ProgramsExclude
}

func (a *API) programShows(w http.ResponseWriter, r *http.Request) {
	shows, err := a.app.Store.ListProgramShows(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(shows))
}

func (a *API) bookmarkList(w http.ResponseWriter, r *http.Request) {
	ids := queryList(r, "trackIds")
	if len(ids) > maxBookmarkIDs {
		writeErr(w, r, badRequest("at most %d track ids per request", maxBookmarkIDs))
		return
	}
	read := func() ([]model.Bookmark, error) { return a.app.Store.TrackBookmarks(r.Context(), userFrom(r).ID, ids) }
	if len(ids) == 0 && isV1(r) {
		read = func() ([]model.Bookmark, error) { return a.app.Store.ReadableBookmarks(r.Context(), userFrom(r).ID) }
	}
	bms, err := read()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(bms))
}

type bookmarkBody struct {
	PositionMs *int64 `json:"positionMs" v1:"required"`
	AgeMs      *int64 `json:"ageMs" v1:"required"`
}

func (a *API) bookmarkSet(w http.ResponseWriter, r *http.Request) {
	var body bookmarkBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.PositionMs == nil || *body.PositionMs < 0 {
		writeErr(w, r, badRequest("positionMs must be a non-negative number"))
		return
	}
	ageMs, err := ageOf(body.AgeMs)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	ctx, uid, id := r.Context(), userFrom(r).ID, chi.URLParam(r, "trackId")
	if _, err := a.app.Store.GetTrack(ctx, id, ""); err != nil {
		writeErr(w, r, err)
		return
	}
	b, err := a.app.Store.SetBookmarkPosition(ctx, uid, id, *body.PositionMs, ageMs)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (a *API) bookmarkDelete(w http.ResponseWriter, r *http.Request) {
	var ageMs int64
	if q := r.URL.Query(); q.Has("ageMs") {
		n, err := strconv.ParseInt(q.Get("ageMs"), 10, 64)
		if err != nil || n < 0 {
			writeErr(w, r, badRequest("ageMs must be a non-negative number"))
			return
		}
		ageMs = n
	}
	ctx, uid, id := r.Context(), userFrom(r).ID, chi.URLParam(r, "trackId")
	if _, err := a.app.Store.GetTrack(ctx, id, ""); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Store.DeleteBookmark(ctx, uid, id, ageMs); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}

type programFolderBody struct {
	LibraryID int64  `json:"libraryId"`
	Path      string `json:"path"`
}

func (a *API) manageProgramFolders(w http.ResponseWriter, r *http.Request) {
	programs, err := a.app.Store.ListPrograms(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, programs)
}

func (a *API) manageMarkProgramFolder(w http.ResponseWriter, r *http.Request) {
	var body programFolderBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.LibraryID <= 0 {
		writeErr(w, r, badRequest("libraryId is required"))
		return
	}
	if _, ok := model.CleanFolderPath(body.Path); !ok {
		writeErr(w, r, badRequest("path must be a folder of the library"))
		return
	}
	ctx := r.Context()
	var err error
	if r.Method == http.MethodDelete {
		err = a.app.Store.RemoveProgramFolder(ctx, body.LibraryID, body.Path)
	} else {
		err = a.app.Store.AddProgramFolder(ctx, body.LibraryID, body.Path)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("programs"))
	a.manageProgramFolders(w, r)
}
