package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/buildinfo"
	"rainy/internal/model"
)

const (
	maxDisplayNameLen = 100
	maxEmailLen       = 254
)

const CodeSetupCodeInvalid = "setup_code_invalid"

// Held from the user count to the new account, so two requests cannot both create an administrator.
var setupMu sync.Mutex

var passwordChangeLimiter = newPasswordChangeLimiter(time.Now)

func newPasswordChangeLimiter(now func() time.Time) *auth.Limiter {
	return auth.NewLimiter(5, 15*time.Minute, 15*time.Minute, now)
}

func (a *API) routesAuth(r chi.Router) {
	r.Get("/auth/status", a.authStatus)
	r.Post("/auth/setup", a.authSetup)
	r.Post("/auth/login", a.authLogin)
	r.Post("/auth/logout", a.authLogout)

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireUser)
		r.Get("/me", a.meGet)
		r.Put("/me", a.meUpdate)
		r.Put("/me/password", a.meChangePassword)
		r.Post("/me/apikey", a.meCreateAPIKey)
		r.Delete("/me/apikey", a.meDeleteAPIKey)
		r.Post("/me/totp/setup", a.meStartTOTP)
		r.Delete("/me/totp/setup", a.meCancelTOTP)
		r.Put("/me/totp", a.meEnableTOTP)
		r.Delete("/me/totp", a.meDisableTOTP)
		r.Post("/me/app-password", a.meNewAppPassword)
	})
}

type authStatusResponse struct {
	Initialized bool        `json:"initialized"`
	User        *model.User `json:"user"`
	Version     string      `json:"version"`
	Demo        bool        `json:"demo"`
	MayDownload bool        `json:"mayDownload"`
}

func (a *API) authStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, err := a.app.Store.CountUsers(ctx)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	u := userFrom(r)
	writeJSON(w, http.StatusOK, authStatusResponse{
		Initialized: n > 0, User: u, Version: buildinfo.Version, Demo: a.demo(),
		MayDownload: u != nil && u.MayDownload(a.app.Settings(ctx)),
	})
}

type loginBody struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

type setupBody struct {
	loginBody
	SetupCode string `json:"setupCode"`
}

func (c *loginBody) validate() error {
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return badRequest("username and password are required")
	}
	return nil
}

func (a *API) authSetup(w http.ResponseWriter, r *http.Request) {
	var body setupBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := body.validate(); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := auth.ValidateUsername(body.Username); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		writeErr(w, r, err)
		return
	}
	ctx := r.Context()

	setupMu.Lock()
	defer setupMu.Unlock()
	n, err := a.app.Store.CountUsers(ctx)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if n > 0 {
		writeErr(w, r, forbidden("the server is already set up; sign in instead"))
		return
	}
	if err := a.app.Auth.CheckSetupCode(body.SetupCode, auth.ClientIP(r)); err != nil {
		switch {
		case errors.Is(err, auth.ErrRateLimited):
			err = newError(http.StatusTooManyRequests, CodeRateLimited, "too many wrong setup codes; try again later")
		case errors.Is(err, auth.ErrSetupCodeInvalid):
			err = newError(http.StatusUnauthorized, CodeSetupCodeInvalid, "the setup code is not valid; use the latest one from setup-code.txt in the data folder or the server log")
		}
		writeErr(w, r, err)
		return
	}
	u := &model.User{Username: body.Username, IsAdmin: true, CanManage: true, CanDownload: true}
	if err := a.app.Auth.CreateUser(ctx, u, body.Password); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.EndSetup()
	token, err := a.app.Auth.CreateSession(ctx, u.ID, r.UserAgent(), auth.ClientIP(r))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	_ = a.app.Store.TouchUserLogin(ctx, u.ID)
	if fresh, err := a.app.Store.GetUser(ctx, u.ID); err == nil {
		u = fresh
	}
	auth.SetSessionCookie(w, r, token, a.app.Auth.SessionTTL())
	writeJSON(w, http.StatusCreated, u)
}

func (a *API) authLogin(w http.ResponseWriter, r *http.Request) {
	var body loginBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := body.validate(); err != nil {
		writeErr(w, r, err)
		return
	}
	token, u, err := a.app.Auth.LoginWithCode(r.Context(), body.Username, body.Password, body.Code, r.UserAgent(), auth.ClientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			err = newError(http.StatusUnauthorized, CodeUnauthorized, "wrong username or password")
		case errors.Is(err, auth.ErrTOTPRequired):
			err = newError(http.StatusUnauthorized, CodeTOTPRequired, "enter the code from your authenticator app")
		case errors.Is(err, auth.ErrTOTPInvalid):
			err = newError(http.StatusUnauthorized, CodeTOTPInvalid, "the code is not valid")
		}
		writeErr(w, r, err)
		return
	}
	auth.SetSessionCookie(w, r, token, a.app.Auth.SessionTTL())
	writeJSON(w, http.StatusOK, u)
}

func (a *API) authLogout(w http.ResponseWriter, r *http.Request) {
	if token, _ := auth.RequestToken(r); token != "" {
		if err := a.app.Auth.Logout(r.Context(), token); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	auth.ClearSessionCookie(w, r)
	writeNoContent(w)
}

// The stored demo account lacks the roles of the demo view.
func (a *API) freshMe(r *http.Request) (*model.User, error) {
	if a.demo() {
		return userFrom(r), nil
	}
	return a.app.Store.GetUser(r.Context(), userFrom(r).ID)
}

func (a *API) meGet(w http.ResponseWriter, r *http.Request) {
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type meUpdateBody struct {
	DisplayName *string `json:"displayName"`
	Email       *string `json:"email"`
}

func (a *API) meUpdate(w http.ResponseWriter, r *http.Request) {
	var body meUpdateBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	var displayName, email *string
	if body.DisplayName != nil {
		name := strings.TrimSpace(*body.DisplayName)
		if utf8.RuneCountInString(name) > maxDisplayNameLen {
			writeErr(w, r, badRequest("display name must be at most %d characters", maxDisplayNameLen))
			return
		}
		displayName = &name
	}
	if body.Email != nil {
		v := strings.TrimSpace(*body.Email)
		if v != "" {
			if len(v) > maxEmailLen {
				writeErr(w, r, badRequest("email must be at most %d characters", maxEmailLen))
				return
			}
			if addr, err := mail.ParseAddress(v); err != nil || addr.Address != v {
				writeErr(w, r, badRequest("invalid email address"))
				return
			}
		}
		email = &v
	}
	a.app.UsersMu.Lock()
	err := a.app.Store.SetUserProfile(r.Context(), userFrom(r).ID, displayName, email)
	a.app.UsersMu.Unlock()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type changePasswordBody struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func (a *API) meChangePassword(w http.ResponseWriter, r *http.Request) {
	var body changePasswordBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	// A stolen session must not be able to guess the current password.
	if !passwordChangeLimiter.Acquire(u.ID) {
		writeErr(w, r, newError(http.StatusTooManyRequests, CodeRateLimited, "too many wrong passwords; try again later"))
		return
	}
	if !a.app.Auth.CheckPassword(u, body.CurrentPassword) {
		passwordChangeLimiter.Finish(true, u.ID)
		writeErr(w, r, forbidden("the current password is incorrect"))
		return
	}
	passwordChangeLimiter.Finish(false, u.ID)
	passwordChangeLimiter.Reset(u.ID)
	ctx := r.Context()
	if err := a.app.Auth.ChangePassword(ctx, u.ID, body.NewPassword); err != nil {
		writeErr(w, r, err)
		return
	}
	keepHash := ""
	if token, _ := auth.RequestToken(r); token != "" {
		keepHash = auth.HashToken(token)
	}
	if err := a.app.Store.DeleteOtherUserSessions(ctx, u.ID, keepHash); err != nil {
		slog.Warn("auth: revoking other sessions after password change", "user", u.ID, "err", err)
	}
	if err := a.app.Auth.RevokeAPIKey(ctx, u.ID); err != nil {
		slog.Warn("auth: revoking api key after password change", "user", u.ID, "err", err)
	}
	writeNoContent(w)
}

func (a *API) meCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	key, err := a.app.Auth.GenerateAPIKey(r.Context(), userFrom(r).ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"apiKey": key})
}

func (a *API) meDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	if err := a.app.Auth.RevokeAPIKey(r.Context(), userFrom(r).ID); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}
