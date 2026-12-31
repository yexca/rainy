package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/util/qrsvg"
)

const (
	CodeTOTPRequired = "totp_required"
	CodeTOTPInvalid  = "totp_invalid"
)

type totpSetupResponse struct {
	Secret    string         `json:"secret"`
	URI       string         `json:"uri"`
	QR        *qrsvg.Picture `json:"qr"`
	ExpiresAt int64          `json:"expiresAt"`
}

type totpBody struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

type appPasswordResponse struct {
	AppPassword string `json:"appPassword"`
}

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

func (a *API) meCancelTOTP(w http.ResponseWriter, r *http.Request) {
	a.app.Auth.CancelTwoFactor(userFrom(r).ID)
	writeNoContent(w)
}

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
	if !passwordChangeLimiter.Acquire(u.ID) {
		writeErr(w, r, newError(http.StatusTooManyRequests, CodeRateLimited, "too many wrong attempts; try again later"))
		return
	}
	appPassword, err := a.app.Auth.EnableTwoFactor(r.Context(), u, body.Password, body.Code)
	failed := errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrTOTPInvalid)
	passwordChangeLimiter.Finish(failed, u.ID)
	if err != nil {
		writeTOTPErr(w, r, err)
		return
	}
	passwordChangeLimiter.Reset(u.ID)
	a.endOtherSessions(r, u.ID)
	writeJSON(w, http.StatusOK, appPasswordResponse{AppPassword: appPassword})
}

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
	if !passwordChangeLimiter.Acquire(u.ID) {
		writeErr(w, r, newError(http.StatusTooManyRequests, CodeRateLimited, "too many wrong attempts; try again later"))
		return
	}
	err = a.app.Auth.DisableTwoFactor(r.Context(), u, body.Password, body.Code)
	failed := errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrTOTPInvalid)
	passwordChangeLimiter.Finish(failed, u.ID)
	if err != nil {
		writeTOTPErr(w, r, err)
		return
	}
	passwordChangeLimiter.Reset(u.ID)
	a.meGet(w, r)
}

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

func (a *API) endOtherSessions(r *http.Request, userID string) {
	keepHash := ""
	if token, _ := auth.RequestToken(r); token != "" {
		keepHash = auth.HashToken(token)
	}
	if err := a.app.Store.DeleteOtherUserSessions(r.Context(), userID, keepHash); err != nil {
		slog.Warn("auth: ending other sessions", "user", userID, "err", err)
	}
}

// Not for your own account: a stolen session must not skip the password and code meDisableTOTP asks for.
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
