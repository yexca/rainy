package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"rainy/internal/auth"
)

// csrfProtect rejects cross-origin browser requests (including same-site sibling ports
// and sibling subdomains, which SameSite=Lax cookies still attach to) on state-changing
// methods. Bearer-token requests without a session cookie are exempt because browsers do
// not attach Authorization headers automatically.
func csrfProtect(devOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			// Explicit Bearer authentication without a session cookie is not CSRF-susceptible.
			if token, fromCookie := auth.RequestToken(r); token != "" && !fromCookie {
				next.ServeHTTP(w, r)
				return
			}
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if devOrigin != "" && origin == devOrigin {
				next.ServeHTTP(w, r)
				return
			}
			if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
				if sfs != "same-origin" && sfs != "none" {
					writeErr(w, r, forbidden("cross-origin request blocked"))
					return
				}
			} else if origin != "" && !originMatchesHost(origin, r) {
				writeErr(w, r, forbidden("cross-origin request blocked"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func originMatchesHost(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return normalizeHostPort(u.Host, u.Scheme) == normalizeHostPort(r.Host, u.Scheme)
}

func sameOriginURL(rawURL, origin string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	o, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || (o.Scheme != "http" && o.Scheme != "https") || o.Host == "" {
		return false
	}
	return strings.EqualFold(u.Scheme, o.Scheme) &&
		normalizeHostPort(u.Host, u.Scheme) == normalizeHostPort(o.Host, o.Scheme)
}

func normalizeHostPort(hostport, scheme string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
		port = ""
	}
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return strings.ToLower(host) + ":" + port
}
