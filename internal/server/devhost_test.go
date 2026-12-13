package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rainy/internal/app"
	"rainy/internal/config"
	"rainy/internal/demo"
)

// modeApp is an app in the given RAINY_MODE; demo mode gets the credits file it requires.
func modeApp(t *testing.T, mode string, devHosts ...string) *app.App {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = filepath.Join(t.TempDir(), "data")
	cfg.MusicDir = t.TempDir()
	cfg.Mode = mode
	cfg.DevHosts = devHosts
	if mode == config.ModeDemo {
		credits := `{"albums":[{"title":"Example Album","artist":"Example Artist","license":{"name":"CC0 1.0"},
  "sources":[{"name":"Example Archive","url":"https://archive.example.org/example-album"}]}]}`
		if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg.DataDir, demo.CreditsFile), []byte(credits), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := app.New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

// atHost sends a request the way a browser on a page of that host would: same-origin, no
// cookie.
func atHost(h http.Handler, method, path, host string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Host = host
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// Development mode signs every request without a session in as an administrator. A page
// whose name an attacker rebinds to the server is same-origin with it, so development mode
// serves only host names that cannot be rebound (localhost, *.localhost, IP addresses) and
// RAINY_DEV_HOSTS. The Vite proxy forwards the backend's own host (localhost or 127.0.0.1).
func TestDevelopmentServesOnlyUnrebindableHosts(t *testing.T) {
	h := Handler(modeApp(t, config.ModeDevelopment, "rainy.test"))

	for _, host := range []string{
		"localhost:7650", "LocalHost", "localhost.:7650", "app.localhost:5173",
		"127.0.0.1:7650", "192.0.2.10:7650", "[::1]:7650", "[2001:db8::1]",
		"rainy.test:7650", "Rainy.Test",
	} {
		if w := atHost(h, "GET", "/api/admin/users", host); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"dev"`) {
			t.Errorf("host %q: %d %s, want the development user's answer", host, w.Code, w.Body)
		}
	}

	for _, host := range []string{
		"rebind.example.com:7650", "rebind.example.com", "localhost.example.com", "127.0.0.1.example.com",
		"app.localhost.example.com", "notlocalhost", "rainy.test.example.com", "",
	} {
		for _, p := range []string{"/api/admin/users", "/api/health", "/api/auth/status", "/rest/ping", "/"} {
			w := atHost(h, "GET", p, host)
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"code":"forbidden"`) {
				t.Errorf("host %q %s: %d %s, want 403 forbidden", host, p, w.Code, w.Body)
			}
			if host != "" && strings.Contains(w.Body.String(), host) {
				t.Errorf("host %q %s: the answer repeats the host: %s", host, p, w.Body)
			}
		}
		if w := atHost(h, "POST", "/api/admin/libraries", host); w.Code != http.StatusForbidden {
			t.Errorf("host %q POST: %d %s, want 403", host, w.Code, w.Body)
		}
	}
}

// Production and demo servers are reached by their own domain names: any Host is served.
func TestProductionAndDemoServeAnyHost(t *testing.T) {
	const host = "rebind.example.com:7650"
	prod := Handler(modeApp(t, config.ModeProduction))
	if w := atHost(prod, "GET", "/api/health", host); w.Code != http.StatusOK {
		t.Errorf("production health: %d %s", w.Code, w.Body)
	}
	if w := atHost(prod, "GET", "/api/admin/users", host); w.Code != http.StatusUnauthorized {
		t.Errorf("production admin: %d %s, want 401", w.Code, w.Body)
	}

	dmo := Handler(modeApp(t, config.ModeDemo))
	if w := atHost(dmo, "GET", "/api/auth/status", host); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"demo":true`) {
		t.Errorf("demo status: %d %s", w.Code, w.Body)
	}
}
