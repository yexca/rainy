// Package api is the native JSON API of the web app: docs/architecture/contract.md §7.
package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/app"
	"rainy/internal/auth"
)

type API struct {
	app      *app.App
	discover discoverCache
	streams  *sseLimiter
}

func New(a *app.App) *API { return &API{app: a, streams: newSSELimiter()} }

func (a *API) Routes() http.Handler {
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint: "+r.Method+" "+r.URL.Path)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method "+r.Method+" not allowed for "+r.URL.Path)
	})
	r.Use(csrfProtect(a.app.Cfg.DevCORS))
	switch {
	case a.demo():
		r.Use(a.app.Auth.DemoMiddleware(a.app.DemoUserID), demoReadOnly)
	case a.app.DevUserID != "":
		r.Use(a.app.Auth.Middleware, a.app.Auth.DevelopmentMiddleware(a.app.DevUserID))
	default:
		r.Use(a.app.Auth.Middleware)
	}

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route(v1Prefix, func(r chi.Router) { a.routesV1(r) })
	a.routesOld(r)

	// With instead of Use inside: the guard also runs for unknown paths below the prefix.
	r.With(auth.RequireManager).Route("/manage", a.routesManage)

	r.With(auth.RequireAdmin).Route("/admin", a.routesAdmin)
	return r
}
