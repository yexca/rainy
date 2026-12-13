package server

import (
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"rainy/internal/auth"
)

// devHostGuard refuses, in development mode, every request whose Host is not a loopback name
// (localhost or a name under .localhost), an IP address or one of extra (RAINY_DEV_HOSTS).
// Development mode signs requests without a session in as the development user, and a page
// whose name an attacker points at this server after it loaded (DNS rebinding) is
// same-origin with it, so its Host header is the only thing that tells it from the web app.
// An IP address cannot be rebound, so a phone may still use the machine's LAN address.
func devHostGuard(extra []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !devHostAllowed(r.Host, extra) {
				host := r.Host
				if len(host) > 100 {
					host = host[:100] + "…"
				}
				slog.Warn("development mode: refused a request for a host name it does not serve; add your own to RAINY_DEV_HOSTS",
					"host", host)
				auth.WriteError(w, http.StatusForbidden, "forbidden", "host not allowed")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// devHostAllowed reports whether a Host header names localhost, a name under .localhost, an
// IP address (IPv6 in brackets), or one of extra (lower case, without a port). Browsers never
// look loopback names up in DNS and never resolve an IP address, so none can be rebound.
func devHostAllowed(hostport string, extra []string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if _, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")); err == nil {
		return true
	}
	return slices.Contains(extra, host)
}
