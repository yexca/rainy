package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/events"
	"rainy/internal/model"
)

// artistAliasesBody is the body of PUT /api/manage/artists/{id}/aliases: the other names
// merged into the artist, in order (an empty list splits them all off), and the name it is
// shown with ("" or its own name, else one of the aliases).
type artistAliasesBody struct {
	Aliases []string `json:"aliases"`
	Display string   `json:"display"`
}

// artistAliases is the answer of PUT /api/manage/artists/{id}/aliases: the artist as the
// manager now sees it and its names (null when it has no aliases).
type artistAliases struct {
	Artist model.Artist         `json:"artist"`
	Names  *model.ArtistAliases `json:"names"`
}

// manageSetArtistAliases merges names into an artist with songs (the id of one of its
// aliases names it too), relinking their songs, and sets the name it is shown with.
func (a *API) manageSetArtistAliases(w http.ResponseWriter, r *http.Request) {
	var body artistAliasesBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	ctx, uid := r.Context(), userFrom(r).ID
	artist, err := a.app.Store.GetArtist(ctx, chi.URLParam(r, "id"), uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	// The name its id comes from: an artist with aliases is shown with any of its names.
	name := artist.Name
	if cur, err := a.app.Store.ArtistAliases(ctx, artist.ID); err != nil {
		writeErr(w, r, err)
		return
	} else if cur != nil {
		name = cur.Name
	}
	if err := a.app.Store.SetArtistAliases(ctx, artist.ID, name, body.Aliases, body.Display); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("artists"))
	updated, err := a.app.Store.GetArtist(ctx, artist.ID, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	names, err := a.app.Store.ArtistAliases(ctx, artist.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, artistAliases{Artist: *updated, Names: names})
}

// manageMergedArtists answers GET /api/manage/merged-artists: every artist with aliases, by
// shown name, with its names.
func (a *API) manageMergedArtists(w http.ResponseWriter, r *http.Request) {
	merged, err := a.app.Store.ListMergedArtists(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, merged)
}

// manageDeleteArtistAliases splits every alias off an artist again, also for an artist that
// no longer has songs. 404 when it has no aliases.
func (a *API) manageDeleteArtistAliases(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Store.DeleteArtistAliases(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("artists"))
	writeNoContent(w)
}
