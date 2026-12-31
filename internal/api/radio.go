package api

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/model"
)

const (
	maxRadioNameLen = 200
	maxRadioURLLen  = 2048
)

func (a *API) routesRadio(r routes) {
	r.get("/radios", a.radioList)
	admin := r.with(auth.RequireAdmin)
	admin.post("/radios", a.radioCreate, takes[radioBody]())
	admin.put("/radios/{id}", a.radioUpdate, takes[radioBody]())
	admin.delete("/radios/{id}", a.radioDelete)
}

type radioBody struct {
	Name        string `json:"name"`
	StreamURL   string `json:"streamUrl"`
	HomepageURL string `json:"homepageUrl"`
}

func validHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (b *radioBody) validate() error {
	b.Name = strings.TrimSpace(b.Name)
	b.StreamURL = strings.TrimSpace(b.StreamURL)
	b.HomepageURL = strings.TrimSpace(b.HomepageURL)
	switch {
	case b.Name == "":
		return badRequest("name is required")
	case utf8.RuneCountInString(b.Name) > maxRadioNameLen:
		return badRequest("name must be at most %d characters", maxRadioNameLen)
	case len(b.StreamURL) > maxRadioURLLen || !validHTTPURL(b.StreamURL):
		return badRequest("streamUrl must be an http(s) URL")
	case b.HomepageURL != "" && (len(b.HomepageURL) > maxRadioURLLen || !validHTTPURL(b.HomepageURL)):
		return badRequest("homepageUrl must be an http(s) URL")
	}
	return nil
}

func (a *API) radioList(w http.ResponseWriter, r *http.Request) {
	stations, err := a.app.Store.ListRadioStations(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(stations))
}

func (a *API) radioCreate(w http.ResponseWriter, r *http.Request) {
	var body radioBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := body.validate(); err != nil {
		writeErr(w, r, err)
		return
	}
	st := &model.RadioStation{Name: body.Name, StreamURL: body.StreamURL, HomepageURL: body.HomepageURL}
	if err := a.app.Store.CreateRadioStation(r.Context(), st); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

func (a *API) radioUpdate(w http.ResponseWriter, r *http.Request) {
	var body radioBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := body.validate(); err != nil {
		writeErr(w, r, err)
		return
	}
	ctx := r.Context()
	st, err := a.app.Store.GetRadioStation(ctx, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	st.Name, st.StreamURL, st.HomepageURL = body.Name, body.StreamURL, body.HomepageURL
	if err := a.app.Store.UpdateRadioStation(ctx, st); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) radioDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Store.DeleteRadioStation(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}
