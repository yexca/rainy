package api

import (
	"net/http"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
)

const defaultPlayer = store.WebPlayer

func (a *API) routesAnnotations(r routes) {
	r.post("/star", a.annStar, takes[starBody]())
	r.post("/rating", a.annRating, takes[ratingBody]())
}

func validStarType(t string) bool { return t == "track" || t == "album" || t == "artist" }

type starBody struct {
	Type    string   `json:"type"`
	IDs     []string `json:"ids" v1:"required"`
	Starred *bool    `json:"starred" v1:"required"`
	AgeMs   *int64   `json:"ageMs" v1:"required"`
}

func (a *API) annStar(w http.ResponseWriter, r *http.Request) {
	var body starBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if !validStarType(body.Type) {
		writeErr(w, r, badRequest("type must be track, album or artist"))
		return
	}
	if len(body.IDs) > maxIDsPerRequest {
		writeErr(w, r, badRequest("at most %d ids per request", maxIDsPerRequest))
		return
	}
	ids := make([]string, 0, len(body.IDs))
	for _, id := range body.IDs {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	u := userFrom(r)
	starred := body.Starred != nil && *body.Starred
	ageMs, err := ageOf(body.AgeMs)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Store.SetStarredAgo(r.Context(), u.ID, body.Type, ids, starred, ageMs); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.Type == "track" {
		a.app.Scrobble.Loved(u.ID, ids, starred)
	}
	writeNoContent(w)
}

type ratingBody struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Rating *int   `json:"rating" v1:"required"`
	AgeMs  *int64 `json:"ageMs" v1:"required"`
}

func (a *API) annRating(w http.ResponseWriter, r *http.Request) {
	var body ratingBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	rating := 0
	if body.Rating != nil {
		rating = *body.Rating
	}
	switch {
	case !validStarType(body.Type):
		writeErr(w, r, badRequest("type must be track, album or artist"))
		return
	case strings.TrimSpace(body.ID) == "":
		writeErr(w, r, badRequest("id is required"))
		return
	case rating < 0 || rating > 5:
		writeErr(w, r, badRequest("rating must be between 0 and 5"))
		return
	}
	ageMs, err := ageOf(body.AgeMs)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	body.ID = strings.TrimSpace(body.ID)
	if err := a.app.Store.SetRatingAgo(r.Context(), userFrom(r).ID, body.Type, body.ID, rating, ageMs); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}

type scrobbleBody struct {
	TrackID    string `json:"trackId"`
	Submission bool   `json:"submission"`
	Time       int64  `json:"time"`
	Player     string `json:"player"`
	Origin     string `json:"origin"`
}

func (a *API) annScrobble(w http.ResponseWriter, r *http.Request) {
	var body scrobbleBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if strings.TrimSpace(body.TrackID) == "" {
		writeErr(w, r, badRequest("trackId is required"))
		return
	}
	u := userFrom(r)
	ctx := r.Context()
	player := strings.TrimSpace(body.Player)
	if player == "" || len(player) > 64 {
		player = defaultPlayer
	}
	if !body.Submission {
		a.nowPlaying(w, r, body.TrackID, player)
		return
	}
	if err := a.app.Scrobble.Played(ctx, u.ID, body.TrackID, body.Time, player, model.PlayOrigin(body.Origin)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}

type skipBody struct {
	TrackID string `json:"trackId"`
}

func (a *API) annSkip(w http.ResponseWriter, r *http.Request) {
	var body skipBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if strings.TrimSpace(body.TrackID) == "" {
		writeErr(w, r, badRequest("trackId is required"))
		return
	}
	if err := a.app.Store.RecordSkip(r.Context(), userFrom(r).ID, body.TrackID, 0); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}
