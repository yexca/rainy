package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/events"
	"rainy/internal/model"
)

type artistAliasesBody struct {
	Aliases []string `json:"aliases"`
	Display string   `json:"display"`
}

type artistAliases struct {
	Artist model.Artist         `json:"artist"`
	Names  *model.ArtistAliases `json:"names"`
}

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
	// With aliases, artist.Name is the shown name; SetArtistAliases needs the one the id comes from.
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

func (a *API) manageMergedArtists(w http.ResponseWriter, r *http.Request) {
	merged, err := a.app.Store.ListMergedArtists(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, merged)
}

func (a *API) manageDeleteArtistAliases(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Store.DeleteArtistAliases(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("artists"))
	writeNoContent(w)
}
