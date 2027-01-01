package api

import (
	"errors"
	"net/http"
	"strings"

	"rainy/internal/listening"
	"rainy/internal/model"
	"rainy/internal/recommend"
)

func (a *API) routesRecommend(r routes) {
	r.post("/recommend/next", a.recommendNext, takes[nextRequest]())
	r.get("/recommend/daily", a.recommendDaily, timeZone("tz"))
	r.get("/recommend/weekly", a.recommendWeekly, timeZone("tz"))
	r.get("/recommend/picks", a.recommendPicks)
}

type mixRequest struct {
	Seeds   []string `json:"seeds"`
	Exclude []string `json:"exclude"`
	Limit   int      `json:"limit"`
	Similar bool     `json:"similar"`
}

func (a *API) recommendMix(w http.ResponseWriter, r *http.Request) {
	var req mixRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	if len(req.Seeds) > recommend.MaxSeeds || len(req.Exclude) > recommend.MaxExclude ||
		req.Limit < 0 || req.Limit > recommend.MaxMixSize {
		writeErr(w, r, badRequest("at most %d seeds, %d excluded tracks and a limit of %d",
			recommend.MaxSeeds, recommend.MaxExclude, recommend.MaxMixSize))
		return
	}
	tracks, err := a.app.Recommend.Mix(r.Context(), userFrom(r).ID, recommend.MixQuery{
		Seeds: req.Seeds, Exclude: req.Exclude, Limit: req.Limit, Similar: req.Similar,
	})
	if errors.Is(err, recommend.ErrInvalid) {
		err = badRequest("%s", err.Error())
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(tracks))
}

type nextRequest struct {
	Queue []struct {
		TrackID  string   `json:"trackId"`
		Origin   string   `json:"origin"`
		Listened *float64 `json:"listened"`
		End      string   `json:"end"`
	} `json:"queue"`
	Current   *int   `json:"current" v1:"required"`
	SimilarTo string `json:"similarTo"`
	Limit     *int   `json:"limit"`
	// The fields of preferencesBody, with the same meaning.
	Filter struct {
		SkipLongTracks    bool `json:"skipLongTracks"`
		LongTrackMinutes  *int `json:"longTrackMinutes"`
		SkipInstrumentals bool `json:"skipInstrumentals"`
	} `json:"filter"`
}

type nextResponse struct {
	Tracks []model.Track `json:"tracks"`
}

func (req *nextRequest) query() (recommend.NextQuery, error) {
	q := recommend.NextQuery{SimilarTo: req.SimilarTo, NoInstrumentals: req.Filter.SkipInstrumentals}
	if req.Limit != nil {
		q.Limit = *req.Limit
	}
	n := len(req.Queue)
	if n > recommend.MaxQueue || q.Limit < 0 || q.Limit > recommend.MaxMixSize {
		return q, badRequest("at most %d queued tracks and a limit of %d", recommend.MaxQueue, recommend.MaxMixSize)
	}
	if req.Current == nil || *req.Current >= n || *req.Current < -1 || (*req.Current == -1 && n > 0) {
		return q, badRequest("current must be a position in the queue, or -1 for an empty one")
	}
	q.Current = *req.Current
	m := req.Filter.LongTrackMinutes
	if m != nil && (*m < 1 || *m > recommend.MaxFilterMinutes) {
		return q, badRequest("longTrackMinutes must be 1 to %d", recommend.MaxFilterMinutes)
	}
	if req.Filter.SkipLongTracks {
		if m == nil {
			return q, badRequest("longTrackMinutes is required with skipLongTracks")
		}
		q.Minutes = *m
	}
	q.Queue = make([]recommend.QueueEntry, n)
	for i, e := range req.Queue {
		if strings.TrimSpace(e.TrackID) == "" {
			return q, badRequest("trackId is required")
		}
		if e.Listened != nil && *e.Listened < 0 {
			return q, badRequest("listened must be 0 or more seconds")
		}
		if err := validEndAndOrigin(e.End, e.Origin); err != nil {
			return q, err
		}
		q.Queue[i] = recommend.QueueEntry{TrackID: e.TrackID, Origin: e.Origin, Listened: e.Listened, End: e.End}
	}
	return q, nil
}

func (a *API) recommendNext(w http.ResponseWriter, r *http.Request) {
	var req nextRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	q, err := req.query()
	if err == nil && isV1(r) && req.Limit != nil && *req.Limit == 0 {
		err = badRequest("limit must be 1 to %d", recommend.MaxMixSize)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	tracks, err := a.app.Recommend.Next(r.Context(), userFrom(r).ID, q)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nextResponse{Tracks: nonNil(tracks)})
}

func (a *API) recommendDaily(w http.ResponseWriter, r *http.Request) {
	loc := listening.LoadLocation(strings.TrimSpace(r.URL.Query().Get("tz")))
	mix, err := a.app.Recommend.Daily(r.Context(), userFrom(r).ID, loc)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mix)
}

func (a *API) recommendWeekly(w http.ResponseWriter, r *http.Request) {
	loc := listening.LoadLocation(strings.TrimSpace(r.URL.Query().Get("tz")))
	mix, err := a.app.Recommend.Weekly(r.Context(), userFrom(r).ID, loc)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mix)
}

func (a *API) recommendPicks(w http.ResponseWriter, r *http.Request) {
	picks, err := a.app.Recommend.Picks(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, picks)
}
