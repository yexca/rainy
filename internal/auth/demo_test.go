package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"rainy/internal/model"
)

func TestEnsureDemoUserKeepsStoredRoles(t *testing.T) {
	s, st, _ := newService(t)

	u, err := s.EnsureDemoUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != DemoUsername || u.IsAdmin || u.CanManage || u.CanDownload {
		t.Fatalf("a created demo account must be a plain listener: %+v", u)
	}
	again, err := s.EnsureDemoUser(ctx)
	if err != nil || again.ID != u.ID {
		t.Fatalf("second call must return the same account: %v %+v", err, again)
	}

	// The demo view is granted in memory only: the stored account stays a listener, so the
	// same data directory run in production does not gain an administrator.
	view, err := s.DemoUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !view.IsAdmin || !view.CanManage || view.CanDownload {
		t.Fatalf("demo view = %+v, want admin and manager without downloads", view)
	}
	stored, err := st.GetUser(ctx, u.ID)
	if err != nil || stored.IsAdmin || stored.CanManage {
		t.Fatalf("stored demo account changed: %v %+v", err, stored)
	}
}

func TestDemoMiddlewareIgnoresCredentials(t *testing.T) {
	s, _, _ := newService(t)
	demo, err := s.EnsureDemoUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin := &model.User{Username: "owner", IsAdmin: true}
	if err := s.CreateUser(ctx, admin, "secret1"); err != nil {
		t.Fatal(err)
	}
	adminTok, _, err := s.Login(ctx, "owner", "secret1", "", "")
	if err != nil {
		t.Fatal(err)
	}

	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(UserFrom(r.Context()).Username))
	})
	h := s.DemoMiddleware(demo.ID)(echo)
	for name, mod := range map[string]func(*http.Request){
		"anonymous":      func(*http.Request) {},
		"session cookie": func(r *http.Request) { r.AddCookie(&http.Cookie{Name: CookieName, Value: adminTok}) },
		"bearer token":   func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+adminTok) },
	} {
		r := httptest.NewRequest("GET", "/me", nil)
		mod(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != DemoUsername {
			t.Errorf("%s: %d %q, want the demo account", name, w.Code, w.Body.String())
		}
		if c := w.Result().Cookies(); len(c) != 0 {
			t.Errorf("%s: demo mode must not set cookies: %v", name, c)
		}
	}
}
