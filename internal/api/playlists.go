package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"rainy/internal/model"
	"rainy/internal/store"
)

const (
	maxPlaylistNameLen    = 200
	maxPlaylistCommentLen = 2000
	maxPlaylistTracks     = store.MaxPlaylistTracks
)

func (a *API) routesPlaylists(r routes) {
	r.get("/playlists", a.plList)
	r.post("/playlists", a.plCreate, takes[playlistCreateBody]())
	r.post("/playlists/import/preview", a.plImportPreview, takes[playlistImportBody]())
	r.get("/playlists/{id}/export", a.plExport)
	r.get("/playlists/{id}", a.plGet)
	r.put("/playlists/{id}", a.plUpdate, takes[playlistUpdateBody]())
	r.delete("/playlists/{id}", a.plDelete)
	r.post("/playlists/{id}/tracks", a.plAppendTracks, takes[playlistAppendBody]())
	r.put("/playlists/{id}/tracks", a.plSetTracks, takes[playlistReplaceBody]())
	r.delete("/playlists/{id}/tracks", a.plRemoveTracks, takes[playlistPositionsBody]())
}

type playlistDetail struct {
	model.Playlist
	Tracks   []model.Track `json:"tracks"`
	Readonly bool          `json:"readonly"`
}

func canEditPlaylist(u *model.User, p *model.Playlist) bool {
	return u != nil && (u.IsAdmin || p.OwnerID == u.ID)
}

func canViewPlaylist(u *model.User, p *model.Playlist) bool {
	return p.Public || canEditPlaylist(u, p)
}

func (a *API) loadPlaylist(r *http.Request, forEdit bool) (*model.Playlist, error) {
	p, err := a.app.Store.GetPlaylist(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return nil, err
	}
	u := userFrom(r)
	if !canViewPlaylist(u, p) {
		return nil, notFound("playlist not found")
	}
	if forEdit && !canEditPlaylist(u, p) {
		return nil, forbidden("only the owner of this playlist can change it")
	}
	return p, nil
}

func validatePlaylistFields(name, comment *string) error {
	if name != nil {
		*name = strings.TrimSpace(*name)
		if *name == "" {
			return badRequest("name is required")
		}
		if utf8.RuneCountInString(*name) > maxPlaylistNameLen {
			return badRequest("name must be at most %d characters", maxPlaylistNameLen)
		}
	}
	if comment != nil {
		*comment = strings.TrimSpace(*comment)
		if utf8.RuneCountInString(*comment) > maxPlaylistCommentLen {
			return badRequest("comment must be at most %d characters", maxPlaylistCommentLen)
		}
	}
	return nil
}

func checkPlaylistTrackCount(ids []string) error {
	if len(ids) > maxPlaylistTracks {
		return badRequest("at most %d tracks per request", maxPlaylistTracks)
	}
	return nil
}

func (a *API) plList(w http.ResponseWriter, r *http.Request) {
	pls, err := a.app.Store.ListPlaylists(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(pls))
}

type playlistCreateBody struct {
	Name     string   `json:"name"`
	Comment  string   `json:"comment"`
	Public   bool     `json:"public"`
	TrackIDs []string `json:"trackIds"`
}

func (a *API) plCreate(w http.ResponseWriter, r *http.Request) {
	var body playlistCreateBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := validatePlaylistFields(&body.Name, &body.Comment); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := checkPlaylistTrackCount(body.TrackIDs); err != nil {
		writeErr(w, r, err)
		return
	}
	ctx := r.Context()
	p := &model.Playlist{Name: body.Name, Comment: body.Comment, Public: body.Public, OwnerID: userFrom(r).ID}
	if err := a.app.Store.CreatePlaylist(ctx, p, body.TrackIDs); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func writePlaylist(w http.ResponseWriter, r *http.Request, saved *model.Playlist, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (a *API) plGet(w http.ResponseWriter, r *http.Request) {
	p, err := a.loadPlaylist(r, false)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	u := userFrom(r)
	tracks, err := a.app.Store.PlaylistTracks(r.Context(), p.ID, u.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p.Version = store.PlaylistVersion(tracks)
	writeJSON(w, http.StatusOK, playlistDetail{Playlist: *p, Tracks: nonNil(tracks), Readonly: !canEditPlaylist(u, p)})
}

type playlistUpdateBody struct {
	Name    *string `json:"name"`
	Comment *string `json:"comment"`
	Public  *bool   `json:"public"`
}

func (a *API) plUpdate(w http.ResponseWriter, r *http.Request) {
	var body playlistUpdateBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := validatePlaylistFields(body.Name, body.Comment); err != nil {
		writeErr(w, r, err)
		return
	}
	p, err := a.loadPlaylist(r, true)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	saved, err := a.app.Store.UpdatePlaylist(r.Context(), p.ID, store.PlaylistChanges{Name: body.Name, Comment: body.Comment, Public: body.Public})
	writePlaylist(w, r, saved, err)
}

func (a *API) plDelete(w http.ResponseWriter, r *http.Request) {
	p, err := a.loadPlaylist(r, true)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Store.DeletePlaylist(r.Context(), p.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}

type playlistAppendBody struct {
	TrackIDs []string `json:"trackIds" v1:"required"`
}

type playlistReplaceBody struct {
	TrackIDs  []string `json:"trackIds" v1:"required"`
	IfVersion *string  `json:"ifVersion" v1:"required"`
}

func (a *API) plAppendTracks(w http.ResponseWriter, r *http.Request) {
	var body playlistAppendBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	a.plChangeTracks(w, r, body.TrackIDs, func(id string) (*model.Playlist, error) {
		return a.app.Store.AppendPlaylistTracks(r.Context(), id, body.TrackIDs)
	})
}

func (a *API) plSetTracks(w http.ResponseWriter, r *http.Request) {
	var body playlistReplaceBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	a.plChangeTracks(w, r, body.TrackIDs, func(id string) (*model.Playlist, error) {
		return a.app.Store.SetPlaylistTracks(r.Context(), id, body.TrackIDs, body.IfVersion)
	})
}

func (a *API) plChangeTracks(w http.ResponseWriter, r *http.Request, trackIDs []string, change func(id string) (*model.Playlist, error)) {
	if err := checkPlaylistTrackCount(trackIDs); err != nil {
		writeErr(w, r, err)
		return
	}
	p, err := a.loadPlaylist(r, true)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p, err = change(p.ID)
	writePlaylist(w, r, p, err)
}

type playlistPositionsBody struct {
	Positions []int   `json:"positions" v1:"required"`
	IfVersion *string `json:"ifVersion" v1:"required"`
}

func (a *API) plRemoveTracks(w http.ResponseWriter, r *http.Request) {
	var body playlistPositionsBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if len(body.Positions) > maxPlaylistTracks {
		writeErr(w, r, badRequest("at most %d positions per request", maxPlaylistTracks))
		return
	}
	p, err := a.loadPlaylist(r, true)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	p, err = a.app.Store.RemovePlaylistPositions(r.Context(), p.ID, body.Positions, body.IfVersion, isV1(r))
	writePlaylist(w, r, p, err)
}
