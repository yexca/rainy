package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/events"
	"rainy/internal/model"
)

type artistMembersBody struct {
	Members []string `json:"members"`
}

type artistMembers struct {
	Members []model.ArtistMember `json:"members"`
}

func (a *API) manageSetArtistMembers(w http.ResponseWriter, r *http.Request) {
	var body artistMembersBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	ctx, uid := r.Context(), userFrom(r).ID
	group, err := a.app.Store.GetArtist(ctx, chi.URLParam(r, "id"), uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Store.SetArtistMembers(ctx, group.ID, group.Name, body.Members); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("artists"))
	members, _, err := a.app.Store.ArtistMembers(ctx, group.ID, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, artistMembers{Members: members})
}

func (a *API) manageArtistMembersMusicBrainz(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.metadataOptions(w, r); !ok {
		return
	}
	ctx := r.Context()
	group, err := a.app.Store.GetArtist(ctx, chi.URLParam(r, "id"), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	candidates, err := a.app.Metadata.GroupMembers(ctx, group.Name, group.MbzArtistID)
	if err != nil {
		writeMetadataErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": candidates})
}

func (a *API) manageArtistGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := a.app.Store.ArtistGroups(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

func (a *API) manageDeleteArtistMembers(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Store.DeleteArtistMembers(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("artists"))
	writeNoContent(w)
}
