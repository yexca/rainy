package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/nowplaying"
)

const (
	maxPlayReports = 100
	maxPlayID      = 64
	maxPlayer      = 64 // bytes
)

func (a *API) routesPlays(r routes) {
	r.post("/plays", a.reportPlays, takes[playsRequest]())
	r.post("/now-playing", a.reportNowPlaying, takes[nowPlayingRequest]())
}

type playReport struct {
	ID        string   `json:"id"`
	TrackID   string   `json:"trackId"`
	StartedAt int64    `json:"startedAt"`
	Listened  *float64 `json:"listened"`
	End       string   `json:"end"`
	Origin    string   `json:"origin"`
}

type playsRequest struct {
	Player string       `json:"player"`
	Plays  []playReport `json:"plays"`
}

type playResult struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

type playsResponse struct {
	Results []playResult `json:"results"`
}

func playerName(raw string) (string, error) {
	player := strings.TrimSpace(raw)
	if player == "" || len(player) > maxPlayer {
		return "", badRequest("player must be 1 to %d bytes", maxPlayer)
	}
	return player, nil
}

func validEndAndOrigin(end, origin string) error {
	if !model.ValidPlayEnd(end) {
		return badRequest("end must be finished, next or other")
	}
	if !model.ValidPlayOrigin(origin) {
		return badRequest("origin must be user, auto, mix or picks")
	}
	return nil
}

func (p playReport) validate() error {
	switch {
	case strings.TrimSpace(p.ID) == "" || utf8.RuneCountInString(p.ID) > maxPlayID:
		return badRequest("id must be 1 to %d characters", maxPlayID)
	case strings.TrimSpace(p.TrackID) == "":
		return badRequest("trackId is required")
	case p.Listened == nil || *p.Listened < 0:
		return badRequest("listened must be 0 or more seconds")
	}
	return validEndAndOrigin(p.End, p.Origin)
}

func (a *API) reportPlays(w http.ResponseWriter, r *http.Request) {
	var req playsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	player, err := playerName(req.Player)
	if err == nil && (len(req.Plays) == 0 || len(req.Plays) > maxPlayReports) {
		err = badRequest("plays must hold 1 to %d plays", maxPlayReports)
	}
	for i := 0; err == nil && i < len(req.Plays); i++ {
		if err = req.Plays[i].validate(); err == nil && isV1(r) && req.Plays[i].StartedAt < 0 {
			err = badRequest("startedAt must be a time in unix milliseconds, or 0 for now")
		}
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	results := make([]playResult, 0, len(req.Plays))
	for _, p := range req.Plays {
		result, err := a.app.Scrobble.Report(r.Context(), userFrom(r).ID, player, model.PlayReport{
			ID: p.ID, TrackID: p.TrackID, StartedAt: p.StartedAt, Listened: *p.Listened, End: p.End, Origin: p.Origin,
		})
		if err != nil {
			writeErr(w, r, err)
			return
		}
		results = append(results, playResult{ID: p.ID, Result: result})
	}
	writeJSON(w, http.StatusOK, playsResponse{Results: results})
}

type nowPlayingRequest struct {
	TrackID string `json:"trackId"`
	Player  string `json:"player"`
}

func (a *API) reportNowPlaying(w http.ResponseWriter, r *http.Request) {
	var req nowPlayingRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	player, err := playerName(req.Player)
	if err == nil && strings.TrimSpace(req.TrackID) == "" {
		err = badRequest("trackId is required")
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.nowPlaying(w, r, req.TrackID, player)
}

func (a *API) nowPlaying(w http.ResponseWriter, r *http.Request, trackID, player string) {
	u := userFrom(r)
	t, err := a.app.Store.GetTrack(r.Context(), trackID, u.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.NowPlaying.Set(nowplaying.Entry{UserID: u.ID, Username: u.Username, TrackID: t.ID, Player: player})
	a.app.Bus.Publish(events.Event{Type: events.TypeNowPlaying, Data: a.app.NowPlaying.List()})
	a.app.Scrobble.NowPlaying(u.ID, t.ID)
	writeNoContent(w)
}
