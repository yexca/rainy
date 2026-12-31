package server

import (
	"net/http"
	"net/netip"
	"strings"

	"rainy/internal/auth"
)

// Not chi's middleware.RealIP: it trusts True-Client-IP and X-Real-IP, which most proxies pass on as the
// client sent them; only the last X-Forwarded-For hop comes from the proxy itself.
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
