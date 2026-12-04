package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/util/qrsvg"
)

// Two-factor sign-in (docs/architecture/contract.md §7.1). A user turns it on in two
// steps: POST /me/totp/setup returns a new secret and its QR code, and PUT /me/totp
// confirms it with a code and the account password and returns the app password Subsonic
// clients use from then on. The secret is returned only by the setup; the app password only
// when it is made.

// Error codes of the two-factor sign-in.
const (
	CodeTOTPRequired = "totp_required" // 401: the password is right; send the code too
	CodeTOTPInvalid  = "totp_invalid"  // 401 at login, 400 elsewhere: wrong, expired or used code
)

type totpSetupResponse struct {
	Secret    string         `json:"secret"` // base32, for typing into an authenticator app
	URI       string         `json:"uri"`    // otpauth:// address the QR code holds
	QR        *qrsvg.Picture `json:"qr"`
	ExpiresAt int64          `json:"expiresAt"` // ms
}

type totpBody struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

type appPasswordResponse struct {
	AppPassword string `json:"appPassword"`
}

// writeTOTPErr maps the two-factor errors of the /me endpoints.
func writeTOTPErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeErr(w, r, forbidden("the password is incorrect"))
	case errors.Is(err, auth.ErrTOTPInvalid):
		writeErr(w, r, newError(http.StatusBadRequest, CodeTOTPInvalid, "the code is not valid; enter the current code from your authenticator app"))
	case errors.Is(err, auth.ErrNoEnrollment):
		writeErr(w, r, newError(http.StatusConflict, CodeConflict, "%s", err.Error()))
	case errors.Is(err, auth.ErrTwoFactorOn), errors.Is(err, auth.ErrTwoFactorOff):
		writeErr(w, r, newError(http.StatusConflict, CodeConflict, "%s", err.Error()))
	default:
		writeErr(w, r, err)
	}
}

// meStartTOTP opens a two-factor setup with a new secret (replacing an open one).
func (a *API) meStartTOTP(w http.ResponseWriter, r *http.Request) {
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	e, err := a.app.Auth.BeginTwoFactor(u)
	if err != nil {
		writeTOTPErr(w, r, err)
		return
	}
	picture, err := qrsvg.Encode(e.URI)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, totpSetupResponse{Secret: e.Secret, URI: e.URI, QR: picture, ExpiresAt: e.ExpiresAt.UnixMilli()})
}

// meCancelTOTP ends the open setup.
func (a *API) meCancelTOTP(w http.ResponseWriter, r *http.Request) {
	a.app.Auth.CancelTwoFactor(userFrom(r).ID)
	writeNoContent(w)
}

// meEnableTOTP turns two-factor sign-in on and ends the user's other sessions.
func (a *API) meEnableTOTP(w http.ResponseWriter, r *http.Request) {
	var body totpBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !passwordChangeLimiter.acquire(u.ID) {
		writeErr(w, r, newError(http.StatusTooManyRequests, CodeRateLimited, "too many wrong attempts; try again later"))
		return
	}
	appPassword, err := a.app.Auth.EnableTwoFactor(r.Context(), u, body.Password, body.Code)
	failed := errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrTOTPInvalid)
	passwordChangeLimiter.finish(u.ID, failed)
	if err != nil {
		writeTOTPErr(w, r, err)
		return
	}
	passwordChangeLimiter.reset(u.ID)
	a.endOtherSessions(r, u.ID)
	writeJSON(w, http.StatusOK, appPasswordResponse{AppPassword: appPassword})
}

// meDisableTOTP turns two-factor sign-in off (password and a current code required).
func (a *API) meDisableTOTP(w http.ResponseWriter, r *http.Request) {
	var body totpBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !passwordChangeLimiter.acquire(u.ID) {
		writeErr(w, r, newError(http.StatusTooManyRequests, CodeRateLimited, "too many wrong attempts; try again later"))
		return
	}
	err = a.app.Auth.DisableTwoFactor(r.Context(), u, body.Password, body.Code)
	failed := errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrTOTPInvalid)
	passwordChangeLimiter.finish(u.ID, failed)
	if err != nil {
		writeTOTPErr(w, r, err)
		return
	}
	passwordChangeLimiter.reset(u.ID)
	a.meGet(w, r)
}

// meNewAppPassword replaces the app password; the old one stops working at once.
func (a *API) meNewAppPassword(w http.ResponseWriter, r *http.Request) {
	u, err := a.freshMe(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	appPassword, err := a.app.Auth.NewAppPassword(r.Context(), u)
	if err != nil {
		writeTOTPErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, appPasswordResponse{AppPassword: appPassword})
}

// endOtherSessions deletes the user's web sessions except the caller's.
func (a *API) endOtherSessions(r *http.Request, userID string) {
	keepHash := ""
	if token, _ := auth.RequestToken(r); token != "" {
		keepHash = auth.HashToken(token)
	}
	if err := a.app.Store.DeleteOtherUserSessions(r.Context(), userID, keepHash); err != nil {
		slog.Warn("auth: ending other sessions", "user", userID, "err", err)
	}
}

// adminResetTOTP turns another user's two-factor sign-in off, for a lost authenticator.
// The user signs in with the password alone afterwards and Subsonic takes it again. An
// administrator's own is refused: turning it off needs the password and a code (meDisableTOTP),
// so a stolen session must not be able to skip them here. An administrator who lost their
// authenticator asks another administrator, or runs `rainy user reset-totp` on the host.
func (a *API) adminResetTOTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if id == userFrom(r).ID {
		writeErr(w, r, forbidden("turn off your own two-factor sign-in in Settings → Account"))
		return
	}
	if _, err := a.app.Store.GetUser(ctx, id); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Auth.ResetTwoFactor(ctx, id); err != nil {
		writeErr(w, r, err)
		return
	}
	u, err := a.app.Store.GetUser(ctx, id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}
