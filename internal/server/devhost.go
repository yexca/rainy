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

// Browsers never ask DNS for loopback names or IP addresses, so a rebound page cannot send one as Host.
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
