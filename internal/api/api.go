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
}

func New(a *app.App) *API { return &API{app: a} }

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

	a.routesAuth(r)

	// The routesX functions share this router, so none may call r.Use: chi panics when middleware follows routes.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireUser)
		a.routesLibrary(r)
		a.routesAnnotations(r)
		a.routesPlays(r)
		a.routesPlaylists(r)
		a.routesQueue(r)
		a.routesMedia(r)
		a.routesRadio(r)
		a.routesEvents(r)
		a.routesListening(r)
		a.routesRecommend(r)
		a.routesPrograms(r)
		r.Get("/demo", a.demoInfo)
	})

	// With instead of Use inside: the guard also runs for unknown paths below the prefix.
	r.With(auth.RequireManager).Route("/manage", a.routesManage)

	r.With(auth.RequireAdmin).Route("/admin", a.routesAdmin)
	return r
}
