package server

import (
	"net/http"
	"net/netip"
	"strings"

	"rainy/internal/auth"
)

// realIP replaces r.RemoteAddr with the client address reported by a trusted
// reverse proxy and marks the request context as arriving via a trusted proxy
// (so X-Forwarded-Proto is honoured only when RAINY_TRUST_PROXY=true).
// Unlike chi's middleware.RealIP it ignores True-Client-IP and prefers the last
// hop of X-Forwarded-For (appended by the proxy directly in front of Rainy) over
// X-Real-IP, because proxies such as Caddy, Traefik, Apache, HAProxy and AWS ALB
// forward client-supplied X-Real-IP untouched while appending to X-Forwarded-For.
func realIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(auth.WithTrustedProxy(r.Context()))
		if ip := forwardedIP(r.Header); ip != "" {
			r.RemoteAddr = ip
		}
		next.ServeHTTP(w, r)
	})
}

func forwardedIP(h http.Header) string {
	if xff := h.Values("X-Forwarded-For"); len(xff) > 0 {
		hops := strings.Split(xff[len(xff)-1], ",")
		if ip, ok := canonicalIP(hops[len(hops)-1]); ok {
			return ip
		}
	}
	if ip, ok := canonicalIP(h.Get("X-Real-IP")); ok {
		return ip
	}
	return ""
}

func canonicalIP(raw string) (string, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return a.Unmap().WithZone("").String(), true
}
