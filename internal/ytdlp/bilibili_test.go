package ytdlp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rainy/internal/util"
)

// Synthetic sign-in values; none of them may appear in a stored file in plain text or in
// CookieInfo.
const (
	fakeQRKey     = "0123456789abcdef0123456789ABCDEF"
	fakeSess      = "synthetic-qr-sessdata%2C1%2Cabc"
	fakeCSRF      = "syntheticbilijct0000000000000000"
	fakeToken     = "synthetic-refresh-token-0001"
	fakeNextSess  = "synthetic-renewed-sessdata"
	fakeNextCSRF  = "syntheticrenewedjct0000000000000"
	fakeNextToken = "synthetic-refresh-token-0002"
	fakeRefreshID = "0123456789abcdef0123456789abcdef"
)

// fakeBilibili is passport.bilibili.com and www.bilibili.com for one test.
type fakeBilibili struct {
	mu        sync.Mutex
	polls     int
	scanned   int // polls answered "waiting" then "scanned" before the confirmation
	info      func(w http.ResponseWriter, r *http.Request)
	refreshed url.Values
	confirmed url.Values
	cookies   []string // Cookie headers received after the sign-in
	// confirmCode answers confirm/refresh; onRefresh runs before cookie/refresh answers.
	confirmCode int
	onRefresh   func()
}

func (f *fakeBilibili) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /x/passport-login/web/qrcode/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Errorf("QR generate sent cookies")
		}
		writeBili(w, 0, map[string]string{"url": "https://account.bilibili.com/h5/account-h5/auth/scan-web?qrcode_key=" + fakeQRKey, "qrcode_key": fakeQRKey})
	})
	mux.HandleFunc("GET /x/passport-login/web/qrcode/poll", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("qrcode_key") != fakeQRKey {
			t.Errorf("poll key = %q", r.URL.Query().Get("qrcode_key"))
		}
		f.mu.Lock()
		f.polls++
		n := f.polls
		f.mu.Unlock()
		switch {
		case n == 1:
			writeBili(w, 0, map[string]any{"code": 86101})
		case n <= 1+f.scanned:
			writeBili(w, 0, map[string]any{"code": 86090})
		default:
			http.SetCookie(w, &http.Cookie{Name: "SESSDATA", Value: fakeSess, Domain: ".bilibili.com", Path: "/", HttpOnly: true, Expires: time.Now().Add(180 * 24 * time.Hour)})
			http.SetCookie(w, &http.Cookie{Name: "bili_jct", Value: fakeCSRF, Domain: ".bilibili.com", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "DedeUserID", Value: "12345", Domain: ".bilibili.com", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "tracker", Value: "dropped", Domain: ".bilibili.com", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "SESSDATA", Value: "elsewhere", Domain: ".example.com", Path: "/"})
			writeBili(w, 0, map[string]any{"code": 0, "refresh_token": fakeToken, "url": ""})
		}
	})
	mux.HandleFunc("GET /x/passport-login/web/cookie/info", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.cookies = append(f.cookies, r.Header.Get("Cookie"))
		f.mu.Unlock()
		f.info(w, r)
	})
	mux.HandleFunc("GET /correspond/1/{path}", func(w http.ResponseWriter, r *http.Request) {
		if len(r.PathValue("path")) != 256 || !strings.Contains(r.Header.Get("Cookie"), "SESSDATA="+fakeSess) {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`<html><div id="1-name">` + fakeRefreshID + `</div></html>`))
	})
	mux.HandleFunc("POST /x/passport-login/web/cookie/refresh", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.refreshed = r.PostForm
		f.mu.Unlock()
		if f.onRefresh != nil {
			f.onRefresh()
		}
		http.SetCookie(w, &http.Cookie{Name: "SESSDATA", Value: fakeNextSess, Domain: ".bilibili.com", Path: "/", MaxAge: 3600})
		http.SetCookie(w, &http.Cookie{Name: "bili_jct", Value: fakeNextCSRF, Domain: ".bilibili.com", Path: "/"})
		writeBili(w, 0, map[string]any{"status": 0, "refresh_token": fakeNextToken})
	})
	mux.HandleFunc("POST /x/passport-login/web/confirm/refresh", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.confirmed = r.PostForm
		f.mu.Unlock()
		writeBili(w, f.confirmCode, nil)
	})
	return mux
}

func writeBili(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": "0", "data": data})
}

func newBiliTestService(t *testing.T, f *fakeBilibili) *Service {
	t.Helper()
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	s := newTestService(t)
	s.biliPassport, s.biliWWW = srv.URL, srv.URL
	s.qrPoll = 5 * time.Millisecond
	return s
}

func waitQR(t *testing.T, s *Service, want string) QRState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := s.BilibiliQR()
		if st.State == want {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("QR state = %+v, want %s", st, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func bilibiliInfo(t *testing.T, s *Service) CookieInfo {
	t.Helper()
	for _, c := range s.Cookies() {
		if c.Site == SiteBilibili {
			return c
		}
	}
	t.Fatal("no bilibili cookie info")
	return CookieInfo{}
}

func signInByQR(t *testing.T, s *Service) {
	t.Helper()
	st, err := s.StartBilibiliQR(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != QRWaiting || st.QR == nil || st.QR.Size == 0 || st.ExpiresAt == 0 {
		t.Fatalf("started QR = %+v", st)
	}
	waitQR(t, s, QRSignedIn)
}

func TestBilibiliQRSignInStoresTheCookies(t *testing.T) {
	f := &fakeBilibili{scanned: 2}
	s := newBiliTestService(t, f)
	signInByQR(t, s)

	if st := s.BilibiliQR(); st.QR != nil || st.ExpiresAt != 0 || st.Error != "" {
		t.Errorf("finished sign-in still shows its code: %+v", st)
	}
	kept, _, ok := s.loadCookies(SiteBilibili)
	if !ok {
		t.Fatal("no stored cookies")
	}
	if cookieValue(kept, "SESSDATA") != fakeSess || cookieValue(kept, "bili_jct") != fakeCSRF || cookieValue(kept, "DedeUserID") != "12345" {
		t.Errorf("stored cookies = %v", kept)
	}
	if hasCookie(kept, "tracker") || len(kept) != 3 {
		t.Errorf("stored a cookie other than the account cookies: %v", kept)
	}
	info := bilibiliInfo(t, s)
	if !info.SignedIn || info.Via != ViaQR || !info.Refreshable || info.ExpiresAt == 0 {
		t.Errorf("cookie info = %+v", info)
	}
	for _, p := range []string{s.cookiePath(SiteBilibili), s.biliLoginPath()} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{fakeSess, fakeCSRF, fakeToken} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("%s holds a secret in plain text", p)
			}
		}
	}
	if login, ok := s.loadBiliLogin(); !ok || login.RefreshToken != fakeToken {
		t.Errorf("stored sign-in = %+v, %v", login, ok)
	}
}

func TestBilibiliQRExpiresAndCancels(t *testing.T) {
	f := &fakeBilibili{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/generate") {
			f.handler(t).ServeHTTP(w, r)
			return
		}
		writeBili(w, 0, map[string]any{"code": 86038})
	}))
	t.Cleanup(srv.Close)
	s := newTestService(t)
	s.biliPassport = srv.URL
	s.qrPoll = 5 * time.Millisecond

	if _, err := s.StartBilibiliQR(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitQR(t, s, QRExpired)
	if _, _, ok := s.loadCookies(SiteBilibili); ok {
		t.Error("an expired sign-in stored cookies")
	}

	s.qrPoll = time.Hour
	if _, err := s.StartBilibiliQR(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := s.CancelBilibiliQR(); st.State != QRExpired || st.QR != nil {
		t.Errorf("canceled sign-in = %+v", st)
	}
}

func TestBilibiliQRCanceledAfterItsConfirmationStoresNothing(t *testing.T) {
	f := &fakeBilibili{}
	s := newBiliTestService(t, f)
	// Hold the poller between bilibili's confirmation and storing it.
	s.biliMu.Lock()
	if _, err := s.StartBilibiliQR(context.Background()); err != nil {
		s.biliMu.Unlock()
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.mu.Lock()
		n := f.polls
		f.mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			s.biliMu.Unlock()
			t.Fatal("the sign-in was never confirmed")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // let the poller read the confirmation
	st := s.CancelBilibiliQR()
	s.biliMu.Unlock()
	s.Close() // waits for the poller
	if st.State != QRExpired || s.BilibiliQR().State != QRExpired {
		t.Errorf("canceled sign-in = %+v, now %+v", st, s.BilibiliQR())
	}
	if _, _, ok := s.loadCookies(SiteBilibili); ok {
		t.Error("a canceled sign-in stored its cookies")
	}
	if _, ok := s.loadBiliLogin(); ok {
		t.Error("a canceled sign-in stored its record")
	}
}

func TestBilibiliQRRefusesUnexpectedAnswers(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.1:1/x", http.StatusFound)
		},
		"foreign address": func(w http.ResponseWriter, _ *http.Request) {
			writeBili(w, 0, map[string]string{"url": "https://attacker.example/scan", "qrcode_key": fakeQRKey})
		},
		"bad key": func(w http.ResponseWriter, _ *http.Request) {
			writeBili(w, 0, map[string]string{"url": "https://passport.bilibili.com/scan", "qrcode_key": "../x"})
		},
		"risk control": func(w http.ResponseWriter, _ *http.Request) { writeBili(w, -412, nil) },
		"too large": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"data":"` + strings.Repeat("a", biliMaxBody) + `"}`))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			t.Cleanup(srv.Close)
			s := newTestService(t)
			s.biliPassport = srv.URL
			st, err := s.StartBilibiliQR(context.Background())
			if !errors.Is(err, ErrUpstream) {
				t.Fatalf("err = %v, want ErrUpstream", err)
			}
			if st.QR != nil || s.BilibiliQR().State != "" {
				t.Errorf("a refused start opened a sign-in: %+v", s.BilibiliQR())
			}
		})
	}
}

func TestBilibiliQRCanceledRequest(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); srv.Close() })
	s := newTestService(t)
	s.biliPassport = srv.URL
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, err := s.StartBilibiliQR(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestBilibiliRefreshRenewsTheCookies(t *testing.T) {
	f := &fakeBilibili{}
	f.info = func(w http.ResponseWriter, _ *http.Request) {
		writeBili(w, 0, map[string]any{"refresh": true, "timestamp": util.NowMs()})
	}
	s := newBiliTestService(t, f)
	signInByQR(t, s)

	if err := s.RefreshBilibili(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.refreshed; got.Get("csrf") != fakeCSRF || got.Get("refresh_csrf") != fakeRefreshID || got.Get("refresh_token") != fakeToken || got.Get("source") != "main_web" {
		t.Errorf("refresh form = %v", got)
	}
	if got := f.confirmed; got.Get("csrf") != fakeNextCSRF || got.Get("refresh_token") != fakeToken {
		t.Errorf("confirm form = %v", got)
	}
	kept, _, _ := s.loadCookies(SiteBilibili)
	if cookieValue(kept, "SESSDATA") != fakeNextSess || cookieValue(kept, "bili_jct") != fakeNextCSRF || cookieValue(kept, "DedeUserID") != "12345" {
		t.Errorf("renewed cookies = %v", kept)
	}
	login, _ := s.loadBiliLogin()
	if login.RefreshToken != fakeNextToken || login.PendingConfirm != "" || login.RefreshedAt == 0 || login.CheckedAt == 0 || login.Error != "" {
		t.Errorf("stored sign-in after the refresh = %+v", login)
	}
	if info := bilibiliInfo(t, s); info.RefreshedAt == 0 || info.RefreshError != "" {
		t.Errorf("cookie info = %+v", info)
	}
	if s.biliRefreshDue(time.Now()) {
		t.Error("a sign-in checked just now is due again")
	}
}

func TestBilibiliRefreshNotNeeded(t *testing.T) {
	f := &fakeBilibili{}
	f.info = func(w http.ResponseWriter, _ *http.Request) { writeBili(w, 0, map[string]any{"refresh": false}) }
	s := newBiliTestService(t, f)
	signInByQR(t, s)
	if !s.biliRefreshDue(time.Now()) {
		t.Fatal("a sign-in never checked is not due")
	}
	if err := s.RefreshBilibili(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.refreshed != nil {
		t.Error("refreshed a login bilibili did not ask to refresh")
	}
	if len(f.cookies) != 1 || !strings.Contains(f.cookies[0], "SESSDATA="+fakeSess) {
		t.Errorf("cookie/info did not carry the sign-in: %q", f.cookies)
	}
	if login, _ := s.loadBiliLogin(); login.CheckedAt == 0 || login.RefreshedAt != 0 {
		t.Errorf("stored sign-in = %+v", login)
	}
}

func TestBilibiliRefreshEndedSession(t *testing.T) {
	f := &fakeBilibili{}
	f.info = func(w http.ResponseWriter, _ *http.Request) { writeBili(w, -101, nil) }
	s := newBiliTestService(t, f)
	signInByQR(t, s)
	if err := s.RefreshBilibili(context.Background()); err == nil {
		t.Fatal("an ended session refreshed without an error")
	}
	if info := bilibiliInfo(t, s); info.RefreshError != RefreshExpired || !info.Configured {
		t.Errorf("cookie info = %+v", info)
	}
	if s.biliRefreshDue(time.Now().Add(48 * time.Hour)) {
		t.Error("an ended session is checked again")
	}
}

func TestBilibiliRefreshPendingConfirmation(t *testing.T) {
	const pending = "synthetic-refresh-token-0000"
	cases := []struct {
		name        string
		code        int
		wantErr     bool
		wantPending string
	}{
		{"refused token is dropped", -400, false, ""},
		{"risk control is retried", -412, true, pending},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBilibili{confirmCode: tc.code}
			f.info = func(w http.ResponseWriter, _ *http.Request) { writeBili(w, 0, map[string]any{"refresh": false}) }
			s := newBiliTestService(t, f)
			signInByQR(t, s)
			login, _ := s.loadBiliLogin()
			login.PendingConfirm = pending
			if err := s.saveBiliLogin(login); err != nil {
				t.Fatal(err)
			}

			err := s.RefreshBilibili(context.Background())
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if got := f.confirmed.Get("refresh_token"); got != pending {
				t.Errorf("confirmed token = %q", got)
			}
			login, _ = s.loadBiliLogin()
			if login.PendingConfirm != tc.wantPending {
				t.Errorf("pending confirmation = %q, want %q", login.PendingConfirm, tc.wantPending)
			}
			if checked, wantChecked := len(f.cookies) == 1, !tc.wantErr; checked != wantChecked {
				t.Errorf("cookie/info requests = %d", len(f.cookies))
			}
		})
	}
}

func TestBilibiliRefreshKeepsTheRecordWhenTheCookiesCannotBeStored(t *testing.T) {
	f := &fakeBilibili{}
	f.info = func(w http.ResponseWriter, _ *http.Request) {
		writeBili(w, 0, map[string]any{"refresh": true, "timestamp": util.NowMs()})
	}
	s := newBiliTestService(t, f)
	signInByQR(t, s)
	// Writing the renewed cookies fails: a directory now holds their path.
	f.onRefresh = func() {
		p := s.cookiePath(SiteBilibili)
		if err := os.Remove(p); err != nil {
			t.Error(err)
		}
		if err := os.MkdirAll(filepath.Join(p, "blocker"), 0o700); err != nil {
			t.Error(err)
		}
	}

	if err := s.RefreshBilibili(context.Background()); err == nil {
		t.Fatal("a refresh whose cookies were not stored succeeded")
	}
	if f.confirmed != nil {
		t.Error("confirmed a refresh whose cookies were not stored")
	}
	login, _ := s.loadBiliLogin()
	if login.RefreshToken != fakeToken || login.PendingConfirm != "" || login.RefreshedAt != 0 || login.Error != RefreshFailed {
		t.Errorf("stored sign-in = %+v", login)
	}
}

func TestPastedCookiesReplaceTheQRSignIn(t *testing.T) {
	f := &fakeBilibili{}
	f.info = func(w http.ResponseWriter, _ *http.Request) { t.Error("checked a sign-in that was replaced") }
	s := newBiliTestService(t, f)
	signInByQR(t, s)
	if _, err := s.SetCookies(SiteBilibili, cookieFile(".bilibili.com\tTRUE\t/\tFALSE\t"+future()+"\tSESSDATA\t"+valueSess)); err != nil {
		t.Fatal(err)
	}
	if info := bilibiliInfo(t, s); info.Via != ViaFile || info.Refreshable {
		t.Errorf("cookie info = %+v", info)
	}
	if err := s.RefreshBilibili(context.Background()); err != nil {
		t.Fatal(err)
	}

	signInByQR(t, s)
	if err := s.DeleteCookies(SiteBilibili); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.biliLoginPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("removing the cookies kept the sign-in record: %v", err)
	}
	if info := bilibiliInfo(t, s); info.Configured || info.Via != "" {
		t.Errorf("cookie info = %+v", info)
	}
}
