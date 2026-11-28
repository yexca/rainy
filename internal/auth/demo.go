package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"

	"rainy/internal/model"
	"rainy/internal/store"
)

// DemoUsername is the account every request uses in RAINY_MODE=demo.
const DemoUsername = "demo"

// EnsureDemoUser returns the account RAINY_MODE=demo serves every request as. A missing
// account is created as a listener with a random password nobody knows. The stored roles
// are never changed: DemoUser grants the demo view in memory only, so switching the same
// data directory back to production leaves the account as it was.
func (s *Service) EnsureDemoUser(ctx context.Context) (*model.User, error) {
	u, err := s.st.GetUserByUsername(ctx, DemoUsername)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	u = &model.User{Username: DemoUsername}
	if err := s.CreateUser(ctx, u, hex.EncodeToString(secret)); err != nil {
		return nil, err
	}
	return u, nil
}

// DemoUser loads the demo account with userID and gives it the demo view: it may read
// every administration and management page and every library, and may not download.
// Demo mode refuses writes before a handler runs, so these roles only open pages.
func (s *Service) DemoUser(ctx context.Context, userID string) (*model.User, error) {
	u, err := s.st.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	u.IsAdmin, u.CanManage, u.CanDownload = true, true, false
	u.RestrictLibraries, u.LibraryIDs, u.LibraryFolders = false, []int64{}, []model.LibraryFolder{}
	u.HasAPIKey = false
	return u, nil
}

// DemoMiddleware serves every request as the demo account with userID. It replaces
// Middleware in demo mode: session cookies and API keys are ignored, so no other account
// can be used, and nothing about a request's credentials is looked up or refreshed.
func (s *Service) DemoMiddleware(userID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, err := s.DemoUser(r.Context(), userID)
			if err != nil {
				slog.Error("auth: loading the demo user", "err", err)
				WriteError(w, http.StatusInternalServerError, "internal", "internal server error")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		})
	}
}
