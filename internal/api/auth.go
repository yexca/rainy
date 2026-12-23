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

// Limits for profile fields.
const (
	maxDisplayNameLen = 100
	maxEmailLen       = 254
)

// CodeSetupCodeInvalid answers first-run setup without the right setup code (401).
const CodeSetupCodeInvalid = "setup_code_invalid"

// setupMu serialises first-run setup so two concurrent requests cannot both create an
// administrator.
var setupMu sync.Mutex

// passwordChangeLimiter limits wrong attempts per user on the endpoints that check the
// signed-in user's own password: 5 within 15 minutes lock them for 15 minutes.
var passwordChangeLimiter = newPasswordChangeLimiter(time.Now)

func newPasswordChangeLimiter(now func() time.Time) *auth.Limiter {
	return auth.NewLimiter(5, 15*time.Minute, 15*time.Minute, now)
}

// routesAuth registers the auth & me endpoints (docs/architecture/contract.md §7.1): public
// /auth/status, /auth/setup, /auth/login and /auth/logout; authenticated /me/*.
func (a *API) routesAuth(r chi.Router) {
	r.Get("/auth/status", a.authStatus)
	r.Post("/auth/setup", a.authSetup)
	r.Post("/auth/login", a.authLogin)
	// Logout is public so an expired session can still clear its cookie.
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
	Demo        bool        `json:"demo"` // RAINY_MODE=demo: read-only, no one signs in
	// MayDownload: the user may download now (model.User.MayDownload, the rule checkDownload
	// enforces); false without a user and in demo mode. User.canDownload is only the role.
	MayDownload bool `json:"mayDownload"`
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
	// Code is the two-factor code; login ignores it for users without two-factor sign-in.
	// Setup ignores it.
	Code string `json:"code"`
}

// setupBody is the first-run setup request: the administrator's username and password,
// and the setup code from the server log.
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

// authSetup creates the first (administrator) account and logs it in. It is only
// available while no user exists, and only with the setup code the server printed in its
// log and data folder at startup; the code stops working once the account exists.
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
	// A username or password the account cannot have does not spend a setup code attempt.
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

// freshMe re-reads the authenticated user from the store (fresh flags and timestamps).
// In demo mode it returns the redacted in-memory demo user view instead of the raw row.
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
	// Only the two profile columns are written: saving the whole user from an earlier read
	// would restore roles or library access an administrator changed in the meantime. The
	// lock keeps this save out of an administrator's read and write of the same user, which
	// would otherwise restore the old name and email.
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
	// A stolen session must not be usable to brute-force the current password.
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
	// Revoke all other web sessions (keeping the caller's own session) and revoke any API key
	// so stolen credentials do not survive. ChangePassword already removed the app password.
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
