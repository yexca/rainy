package api

import (
	"net/http"
	"slices"
	"strings"

	"rainy/internal/model"
)

const maxQueueTracks = 10000

const queueChangedBy = "web"

func (a *API) routesQueue(r routes) {
	r.get("/queue", a.queueGet)
	r.put("/queue", a.queuePut, takes[queueBody]())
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
	TrackIDs     []string `json:"trackIds" v1:"required"`
	CurrentID    *string  `json:"currentId" v1:"required"`
	PositionMs   *int64   `json:"positionMs" v1:"required"`
	CurrentIndex *int     `json:"currentIndex"`
	Segments     []int    `json:"segments"`
	Player       string   `json:"player"`
	AgeMs        *int64   `json:"ageMs" v1:"required"`
}

type queueSaved struct {
	UpdatedAt int64 `json:"updatedAt"`
}

// check refuses what the old /api takes for something else.
func (b *queueBody) check() error {
	switch {
	case *b.PositionMs < 0:
		return badRequest("positionMs must be a non-negative number")
	case b.CurrentIndex != nil && (*b.CurrentIndex < -1 || *b.CurrentIndex >= len(b.TrackIDs)):
		return badRequest("currentIndex must be a position in trackIds, or -1 for none")
	case slices.ContainsFunc(b.Segments, func(position int) bool { return position < 0 }):
		return badRequest("segments must hold positions from 1, or 0 for the whole track")
	}
	return nil
}

func ageOf(ageMs *int64) (int64, error) {
	if ageMs == nil {
		return 0, nil
	}
	if *ageMs < 0 {
		return 0, badRequest("ageMs must be a non-negative number")
	}
	return *ageMs, nil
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
	ageMs, err := ageOf(body.AgeMs)
	if err == nil && isV1(r) {
		err = body.check()
	}
	if err != nil {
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
	var currentID string
	if body.CurrentID != nil {
		currentID = *body.CurrentID
	}
	var positionMs int64
	if body.PositionMs != nil {
		positionMs = max(*body.PositionMs, 0)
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
	q := &model.PlayQueue{TrackIDs: ids, Segments: segs, CurrentID: currentID, PositionMs: positionMs, ChangedBy: player,
		CurrentIndex: index}
	if err := a.app.Store.SavePlayQueue(r.Context(), userFrom(r).ID, q, ageMs); err != nil {
		writeErr(w, r, err)
		return
	}
	if isV1(r) {
		writeJSON(w, http.StatusOK, queueSaved{UpdatedAt: q.UpdatedAt})
		return
	}
	writeNoContent(w)
}
