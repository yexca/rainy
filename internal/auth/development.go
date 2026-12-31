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

func (s *Service) EnsureDevelopmentUser(ctx context.Context, username string) (*model.User, error) {
	u, err := s.st.GetUserByUsername(ctx, username)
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
	u = &model.User{Username: username, IsAdmin: true, CanManage: true, CanDownload: true}
	if err := s.CreateUser(ctx, u, hex.EncodeToString(secret)); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) DevelopmentMiddleware(userID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if UserFrom(r.Context()) == nil {
				u, err := s.st.GetUser(r.Context(), userID)
				if err != nil {
					slog.Error("auth: loading the development user", "err", err)
				} else {
					r = r.WithContext(WithUser(r.Context(), u))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
