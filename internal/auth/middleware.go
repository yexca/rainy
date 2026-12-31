package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

type ctxKey struct{}
type trustedProxyKey struct{}

func WithTrustedProxy(ctx context.Context) context.Context {
	return context.WithValue(ctx, trustedProxyKey{}, true)
}

func isTrustedProxy(ctx context.Context) bool {
	v, _ := ctx.Value(trustedProxyKey{}).(bool)
	return v
}

func WithUser(ctx context.Context, u *model.User) context.Context {
	if ids, folders, restricted := u.RestrictedLibraries(); restricted {
		ctx = store.WithLibraryScope(ctx, ids, folders...)
	}
	return context.WithValue(ctx, ctxKey{}, u)
}

func UserFrom(ctx context.Context) *model.User {
	u, _ := ctx.Value(ctxKey{}).(*model.User)
	return u
}

func RequestToken(r *http.Request) (token string, bearer bool) {
	scheme, credentials, _ := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if strings.EqualFold(scheme, "bearer") {
		return strings.TrimSpace(credentials), true
	}
	if c, err := r.Cookie(CookieName); err == nil {
		return c.Value, false
	}
	return "", false
}

func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, bearer := RequestToken(r)
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		u, touched, err := s.sessionUser(r.Context(), token)
		if err != nil && bearer {
			u, err = s.UserByAPIKey(r.Context(), token)
		}
		if err != nil {
			if !errors.Is(err, ErrInvalidCredentials) {
				slog.Error("auth: resolving session", "err", err)
			}
			next.ServeHTTP(w, r)
			return
		}
		if touched && !bearer {
			SetSessionCookie(w, r, token, s.ttl)
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
	})
}

func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r.Context()) == nil {
			WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireManager(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := UserFrom(r.Context())
		switch {
		case u == nil:
			WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		case !u.CanEdit():
			WriteError(w, http.StatusForbidden, "forbidden", "library management permission required")
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := UserFrom(r.Context())
		switch {
		case u == nil:
			WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		case !u.IsAdmin:
			WriteError(w, http.StatusForbidden, "forbidden", "administrator permission required")
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func isSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return isTrustedProxy(r.Context()) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl / time.Second),
		Expires:  time.Now().Add(ttl),
		HttpOnly: true,
		Secure:   isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func ClientIP(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	if a, err := netip.ParseAddr(strings.TrimSpace(host)); err == nil {
		return a.Unmap().WithZone("").String()
	}
	return host
}

func WriteError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
}
