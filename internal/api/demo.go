package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"rainy/internal/demo"
)

const CodeDemoReadOnly = "demo_read_only"

var demoReadPosts = map[string]bool{
	"/recommend/mix":                 true,
	"/recommend/next":                true,
	"/manage/rename/preview":         true,
	"/admin/settings/rename-preview": true,
	"/admin/settings/split-preview":  true,
	"/playlists/import/preview":      true,
}

var demoOutboundReads = map[string]bool{
	"/manage/metadata/search": true,
	"/manage/metadata/lyrics": true,
	"/manage/metadata/cover":  true,
	"/manage/online/search":   true,
	"/manage/online/cover":    true,
}

// Fails closed: a method or POST path that is not listed is refused. The lists hold for v1 and the old /api alike.
func demoAllows(method, path string) bool {
	path = strings.TrimPrefix(path, v1Prefix)
	switch method {
	case http.MethodGet, http.MethodHead:
		return !demoOutboundReads[path]
	case http.MethodOptions:
		return true
	case http.MethodPost:
		return demoReadPosts[path]
	default:
		return false
	}
}

func demoReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !demoAllows(r.Method, routePath(r)) {
			writeError(w, http.StatusForbidden, CodeDemoReadOnly, "this is a read-only demo")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func routePath(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePath != "" {
		return rctx.RoutePath
	}
	return r.URL.Path
}

func (a *API) demo() bool { return a.app.Cfg.Demo() }

type demoInfoResponse struct {
	Contact string        `json:"contact"`
	Credits *demo.Credits `json:"credits"`
}

func (a *API) demoInfo(w http.ResponseWriter, r *http.Request) {
	if !a.demo() || a.app.DemoCredits == nil {
		writeErr(w, r, notFound("not a demo server"))
		return
	}
	writeJSON(w, http.StatusOK, demoInfoResponse{Contact: a.app.Cfg.DemoContact, Credits: a.app.DemoCredits})
}
