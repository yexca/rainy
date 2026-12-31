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

const DemoUsername = "demo"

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

// The roles only open pages: demo mode refuses writes before a handler runs.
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
