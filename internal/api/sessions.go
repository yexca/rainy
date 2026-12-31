package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/model"
)

type tokenBody struct {
	loginBody
	Device string `json:"device"`
}

type tokenResponse struct {
	Token     string      `json:"token"`
	ExpiresAt int64       `json:"expiresAt"`
	User      *model.User `json:"user"`
}

func (a *API) routesSessions(r routes) {
	r.post("/auth/token", a.authToken, takes[tokenBody]())

	user := r.with(auth.RequireUser)
	user.get("/me/sessions", a.meSessions)
	user.delete("/me/sessions", a.meEndOtherSessions)
	user.delete("/me/sessions/{id}", a.meEndSession)
}

func (a *API) authToken(w http.ResponseWriter, r *http.Request) {
	// The middleware may have refreshed the cookie of another session.
	w.Header().Del("Set-Cookie")
	var body tokenBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := body.validate(); err != nil {
		writeErr(w, r, err)
		return
	}
	name, err := auth.CleanDeviceName(body.Device)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	in, err := a.app.Auth.SignIn(r.Context(), body.Username, body.Password, body.Code,
		auth.Device{Name: name, UserAgent: r.UserAgent(), IP: auth.ClientIP(r)})
	if err != nil {
		writeErr(w, r, signInError(err))
		return
	}
	writeJSON(w, http.StatusCreated, tokenResponse{Token: in.Token, ExpiresAt: in.ExpiresAt, User: in.User})
}

func requestTokenHash(r *http.Request) string {
	token, _ := auth.RequestToken(r)
	if token == "" {
		return ""
	}
	return auth.HashToken(token)
}

func (a *API) endOtherSessions(r *http.Request, userID string) error {
	return a.app.Store.DeleteOtherUserSessions(r.Context(), userID, requestTokenHash(r))
}

func (a *API) meSessions(w http.ResponseWriter, r *http.Request) {
	if a.demo() {
		writeJSON(w, http.StatusOK, []model.SessionInfo{})
		return
	}
	sessions, err := a.app.Auth.Sessions(r.Context(), userFrom(r).ID, requestTokenHash(r))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sessions)
}

func (a *API) meEndOtherSessions(w http.ResponseWriter, r *http.Request) {
	if err := a.endOtherSessions(r, userFrom(r).ID); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}

func (a *API) meEndSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := a.app.Auth.EndSession(r.Context(), userFrom(r).ID, id); err != nil {
		writeErr(w, r, err)
		return
	}
	if token, bearer := auth.RequestToken(r); !bearer && id == auth.SessionID(auth.HashToken(token)) {
		auth.ClearSessionCookie(w, r)
	}
	writeNoContent(w)
}
