package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"rainy/internal/listening"
	"rainy/internal/model"
	"rainy/internal/scrobble"
)

func (a *API) routesListening(r chi.Router) {
	r.Get("/listening/report", a.listeningReport)
	r.Get("/listening/history", a.listeningHistory)
	r.Get("/me/scrobbling", a.scrobblingStatus)
	r.Post("/me/scrobbling/lastfm/auth", a.scrobblingLastfmAuth)
	r.Post("/me/scrobbling/lastfm", a.scrobblingLastfmLink)
	r.Post("/me/scrobbling/listenbrainz", a.scrobblingListenBrainzLink)
	r.Put("/me/scrobbling/{service}", a.scrobblingUpdate)
	r.Delete("/me/scrobbling/{service}", a.scrobblingUnlink)
}

func listeningQuery(r *http.Request) (listening.Query, error) {
	params := r.URL.Query()
	q := listening.Query{
		Period: strings.TrimSpace(params.Get("period")),
		From:   queryInt64(r, "from", 0),
		To:     queryInt64(r, "to", 0),
		Loc:    listening.LoadLocation(strings.TrimSpace(params.Get("tz"))),
		Limit:  queryInt(r, "limit", listening.DefaultLimit),
	}
	if q.Period != "" && (params.Get("from") != "" || params.Get("to") != "") {
		return q, badRequest("period cannot be combined with from or to")
	}
	return q, nil
}

func listeningError(err error) error {
	if errors.Is(err, listening.ErrInvalid) {
		return badRequest("%s", err.Error())
	}
	return err
}

func (a *API) listeningReport(w http.ResponseWriter, r *http.Request) {
	q, err := listeningQuery(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	rep, err := a.app.Listening.Report(r.Context(), userFrom(r).ID, q)
	if err != nil {
		writeErr(w, r, listeningError(err))
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (a *API) listeningHistory(w http.ResponseWriter, r *http.Request) {
	offset, limit, _, _ := pageParams(r, 50, 500)
	q, err := listeningQuery(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	from, to, err := a.app.Listening.Bounds(q)
	if err != nil {
		writeErr(w, r, listeningError(err))
		return
	}
	plays, total, err := a.app.Store.ListPlays(r.Context(), userFrom(r).ID, from, to, offset, limit)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writePage[model.Play](w, plays, total)
}

func scrobbleError(err error) error {
	var se *scrobble.Error
	switch {
	case errors.As(err, &se):
		if se.Retryable() {
			return newError(http.StatusServiceUnavailable, CodeUnavailable, "%s", se.Error())
		}
		return badRequest("%s", se.Error())
	case errors.Is(err, scrobble.ErrDisabled):
		return forbidden("%s", err.Error())
	case errors.Is(err, scrobble.ErrNotConfigured):
		return newError(http.StatusConflict, CodeConflict, "%s", err.Error())
	case errors.Is(err, scrobble.ErrNotLinked):
		return notFound("%s", err.Error())
	case errors.Is(err, scrobble.ErrInvalid), errors.Is(err, scrobble.ErrExpired):
		return badRequest("%s", err.Error())
	}
	return err
}

func (a *API) scrobblingStatus(w http.ResponseWriter, r *http.Request) {
	st, err := a.app.Scrobble.Status(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) scrobblingLastfmAuth(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Callback string `json:"callback"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && a.app.Settings(r.Context()).LastfmEnabled {
		if !sameOriginURL(body.Callback, origin) {
			writeErr(w, r, badRequest("the callback must point to this server"))
			return
		}
	}
	u, err := a.app.Scrobble.LastfmAuthURL(r.Context(), userFrom(r).ID, body.Callback)
	if err != nil {
		writeErr(w, r, scrobbleError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": u})
}

func (a *API) scrobblingLastfmLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
		State string `json:"state"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	st, err := a.app.Scrobble.LinkLastfm(r.Context(), userFrom(r).ID, strings.TrimSpace(body.Token), strings.TrimSpace(body.State))
	if err != nil {
		writeErr(w, r, scrobbleError(err))
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) scrobblingListenBrainzLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	st, err := a.app.Scrobble.LinkListenBrainz(r.Context(), userFrom(r).ID, body.Token)
	if err != nil {
		writeErr(w, r, scrobbleError(err))
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) scrobblingUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.Enabled == nil {
		writeErr(w, r, badRequest("enabled is required"))
		return
	}
	st, err := a.app.Scrobble.SetEnabled(r.Context(), userFrom(r).ID, chi.URLParam(r, "service"), *body.Enabled)
	if err != nil {
		writeErr(w, r, scrobbleError(err))
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) scrobblingUnlink(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Scrobble.Unlink(r.Context(), userFrom(r).ID, chi.URLParam(r, "service")); err != nil {
		writeErr(w, r, scrobbleError(err))
		return
	}
	writeNoContent(w)
}

func (a *API) adminScrobbling(w http.ResponseWriter, r *http.Request) {
	info, err := a.app.Scrobble.AdminInfo(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if a.demo() {
		info.Lastfm.APIKey = ""
	}
	writeJSON(w, http.StatusOK, info)
}

func (a *API) adminScrobblingLastfm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		APIKey *string `json:"apiKey"`
		Secret *string `json:"secret"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Scrobble.SetLastfmCredentials(r.Context(), body.APIKey, body.Secret); err != nil {
		writeErr(w, r, scrobbleError(err))
		return
	}
	a.adminScrobbling(w, r)
}
