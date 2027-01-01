package api

import (
	"net/http"

	"rainy/internal/auth"
	"rainy/internal/recommend"
	"rainy/internal/store"
)

func (a *API) routesPreferences(r routes) {
	user := r.with(auth.RequireUser)
	user.get("/me/preferences", a.mePreferences)
	user.put("/me/preferences", a.meUpdatePreferences, takes[preferencesBody]())
}

func (a *API) mePreferences(w http.ResponseWriter, r *http.Request) {
	p, err := a.app.Store.GetPreferences(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

type preferencesBody struct {
	SkipLongTracks    *bool `json:"skipLongTracks"`
	LongTrackMinutes  *int  `json:"longTrackMinutes"`
	SkipInstrumentals *bool `json:"skipInstrumentals"`
}

func (a *API) meUpdatePreferences(w http.ResponseWriter, r *http.Request) {
	var body preferencesBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if m := body.LongTrackMinutes; m != nil && (*m < 1 || *m > recommend.MaxFilterMinutes) {
		writeErr(w, r, badRequest("longTrackMinutes must be 1 to %d", recommend.MaxFilterMinutes))
		return
	}
	p, err := a.app.Store.UpdatePreferences(r.Context(), userFrom(r).ID, store.PreferencesPatch(body))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
