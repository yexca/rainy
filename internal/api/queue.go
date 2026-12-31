package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"rainy/internal/model"
)

const maxQueueTracks = 10000

const queueChangedBy = "web"

func (a *API) routesQueue(r chi.Router) {
	r.Get("/queue", a.queueGet)
	r.Put("/queue", a.queuePut)
}

type queueResponse struct {
	model.PlayQueue
	CurrentIndex int           `json:"currentIndex"`
	Tracks       []model.Track `json:"tracks"`
}

func (a *API) queueGet(w http.ResponseWriter, r *http.Request) {
	ctx, uid := r.Context(), userFrom(r).ID
	q, err := a.app.Store.GetPlayQueue(ctx, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tracks, err := a.app.Store.GetTracks(ctx, q.TrackIDs, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	playable := make([]model.Track, 0, len(tracks))
	for _, t := range tracks {
		if !t.Missing {
			playable = append(playable, t)
		}
	}
	writeJSON(w, http.StatusOK, queueResponse{PlayQueue: *q, CurrentIndex: q.CurrentPos(), Tracks: playable})
}

type queueBody struct {
	TrackIDs     []string `json:"trackIds"`
	CurrentID    string   `json:"currentId"`
	PositionMs   int64    `json:"positionMs"`
	CurrentIndex *int     `json:"currentIndex"`
	Segments     []int    `json:"segments"`
	Player       string   `json:"player"`
	AgeMs        int64    `json:"ageMs"`
}

func checkAge(ageMs int64) error {
	if ageMs < 0 {
		return badRequest("ageMs must be a non-negative number")
	}
	return nil
}

func (a *API) queuePut(w http.ResponseWriter, r *http.Request) {
	var body queueBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if len(body.TrackIDs) > maxQueueTracks {
		writeErr(w, r, badRequest("the queue may hold at most %d tracks", maxQueueTracks))
		return
	}
	if err := checkAge(body.AgeMs); err != nil {
		writeErr(w, r, err)
		return
	}
	player := strings.TrimSpace(body.Player)
	if len(player) > maxPlayer {
		writeErr(w, r, badRequest("player must be at most %d bytes", maxPlayer))
		return
	}
	if player == "" {
		player = queueChangedBy
	}
	if body.PositionMs < 0 {
		body.PositionMs = 0
	}
	if body.Segments != nil && len(body.Segments) != len(body.TrackIDs) {
		writeErr(w, r, badRequest("segments must hold one position per track id"))
		return
	}
	ids := make([]string, 0, len(body.TrackIDs))
	segs := make([]int, 0, len(body.TrackIDs))
	index := -1
	for i, id := range body.TrackIDs {
		if id != "" {
			if body.CurrentIndex != nil && *body.CurrentIndex == i {
				index = len(ids)
			}
			ids = append(ids, id)
			seg := 0
			if body.Segments != nil {
				seg = max(body.Segments[i], 0)
			}
			segs = append(segs, seg)
		}
	}
	q := &model.PlayQueue{TrackIDs: ids, Segments: segs, CurrentID: body.CurrentID, PositionMs: body.PositionMs, ChangedBy: player,
		CurrentIndex: index}
	if err := a.app.Store.SavePlayQueue(r.Context(), userFrom(r).ID, q, body.AgeMs); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}
