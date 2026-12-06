package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/events"
	"rainy/internal/model"
)

// artistMembersBody is the body of PUT /api/manage/artists/{id}/members: the member names
// in order (an empty list removes them all).
type artistMembersBody struct {
	Members []string `json:"members"`
}

// artistMembers is the answer of PUT /api/manage/artists/{id}/members.
type artistMembers struct {
	Members []model.ArtistMember `json:"members"`
}

// manageSetArtistMembers replaces the member list of a group (an artist with songs) and
// answers with the members as the manager sees them.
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

// manageArtistMembersMusicBrainz looks the group up on MusicBrainz (by the artist's
// MusicBrainz id when its tags carry one, else by name) and answers with the candidate
// groups and their members, to prefill the member list. 403 unless online metadata is on.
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

// manageArtistGroups answers GET /api/manage/artist-groups: every group with a member list,
// by name, with its members.
func (a *API) manageArtistGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := a.app.Store.ArtistGroups(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

// manageDeleteArtistMembers removes a group's member list, also for a group that no longer
// has songs (renamed or removed in the tags). 404 when the artist has no members.
func (a *API) manageDeleteArtistMembers(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Store.DeleteArtistMembers(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("artists"))
	writeNoContent(w)
}
