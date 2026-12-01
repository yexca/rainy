package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rainy/internal/demo"
)

// CodeDemoReadOnly answers a request demo mode refuses (403).
const CodeDemoReadOnly = "demo_read_only"

// demoReadPosts are the POST endpoints that only read: they compute an answer from the
// request body and store nothing, so demo mode lets them through.
var demoReadPosts = map[string]bool{
	"/recommend/mix":            true,
	"/manage/rename/preview":    true,
	"/playlists/import/preview": true,
}

// demoOutboundReads are the GET endpoints that contact another server. Demo mode turns
// their settings off, and refuses them here as well so a visitor never starts a request
// to another server.
var demoOutboundReads = map[string]bool{
	"/manage/metadata/search": true,
	"/manage/metadata/lyrics": true,
	"/manage/metadata/cover":  true,
	"/manage/online/search":   true,
	"/manage/online/cover":    true,
}

// demoAllows reports whether demo mode lets a request with method to path (relative to
// /api) reach its handler. It fails closed: every method but GET, HEAD and OPTIONS is
// refused unless the endpoint is listed in demoReadPosts.
func demoAllows(method, path string) bool {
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

// demoReadOnly refuses, before any handler runs, every request demoAllows rejects.
func demoReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !demoAllows(r.Method, routePath(r)) {
			writeError(w, http.StatusForbidden, CodeDemoReadOnly, "this is a read-only demo")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// routePath returns the request path below the /api mount point.
func routePath(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePath != "" {
		return rctx.RoutePath
	}
	return r.URL.Path
}

// demo reports whether the server runs in demo mode.
func (a *API) demo() bool { return a.app.Cfg.Demo() }

// demoInfoResponse is what the web app shows a demo visitor besides the library.
type demoInfoResponse struct {
	Contact string        `json:"contact"` // RAINY_DEMO_CONTACT: an email address, an http(s) link, or ""
	Credits *demo.Credits `json:"credits"`
}

// demoInfo answers GET /demo: the copyright contact and the music credits of a demo server,
// or 404 on any other server.
func (a *API) demoInfo(w http.ResponseWriter, r *http.Request) {
	if !a.demo() || a.app.DemoCredits == nil {
		writeErr(w, r, notFound("not a demo server"))
		return
	}
	writeJSON(w, http.StatusOK, demoInfoResponse{Contact: a.app.Cfg.DemoContact, Credits: a.app.DemoCredits})
}
