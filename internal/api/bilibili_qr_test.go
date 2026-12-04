package api

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"rainy/internal/app"
	"rainy/internal/auth"
	"rainy/internal/ytdlp"
)

const stubQRKey = "0123456789abcdef0123456789ABCDEF"

// stubBilibili answers bilibili's QR sign-in in memory and counts the requests: nothing
// reaches the network. The code it hands out stays unscanned.
type stubBilibili struct {
	mu    sync.Mutex
	calls int
}

func (b *stubBilibili) RoundTrip(r *http.Request) (*http.Response, error) {
	b.mu.Lock()
	b.calls++
	b.mu.Unlock()
	body := `{"code":-404,"message":"not found","data":null}`
	switch r.URL.Path {
	case "/x/passport-login/web/qrcode/generate":
		body = `{"code":0,"message":"0","data":{"url":"https://account.bilibili.com/h5/account-h5/auth/scan-web?qrcode_key=` +
			stubQRKey + `","qrcode_key":"` + stubQRKey + `"}}`
	case "/x/passport-login/web/qrcode/poll":
		body = `{"code":0,"message":"0","data":{"code":86101}}`
	}
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r,
	}, nil
}

func (b *stubBilibili) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.calls
}

// useStubBilibili gives a its own yt-dlp service whose bilibili requests go to a stub.
func useStubBilibili(t *testing.T, a *app.App) *stubBilibili {
	t.Helper()
	stub := &stubBilibili{}
	svc := ytdlp.New(ytdlp.Options{
		Dir: filepath.Join(a.Cfg.DataDir, "ytdlp"), TmpDir: a.Cfg.TmpDir(),
		Cipher: auth.NewCrypto([]byte("synthetic test key")), Client: &http.Client{Transport: &countingWeb{}},
		BilibiliClient: &http.Client{Transport: stub},
	})
	t.Cleanup(svc.Close)
	a.Ytdlp = svc
	return stub
}

// The QR sign-in is for administrators; starting one asks bilibili for a code, so it needs
// settings.ytdlpEnabled.
func TestBilibiliQREndpoints(t *testing.T) {
	e := newMgEnv(t)
	stub := useStubBilibili(t, e.app)
	const path = "/admin/ytdlp/bilibili/qr"

	for _, tok := range []string{e.userTok, e.mgrTok} {
		for _, method := range []string{"GET", "POST", "DELETE"} {
			if code := mgCode(t, e.do(method, path, tok, nil), http.StatusForbidden); code != CodeForbidden {
				t.Fatalf("%s by a non-administrator: %s", method, code)
			}
		}
	}
	if rec := e.do("GET", path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET without a session: %d", rec.Code)
	}

	if st := mgDecode[ytdlp.QRState](t, e.do("GET", path, e.adminTok, nil), http.StatusOK); st.State != "" || st.QR != nil {
		t.Fatalf("state before any sign-in: %+v", st)
	}
	if code := mgCode(t, e.do("POST", path, e.adminTok, nil), http.StatusForbidden); code != CodeForbidden {
		t.Fatalf("start while yt-dlp is off: %s", code)
	}
	if n := stub.count(); n != 0 {
		t.Fatalf("%d requests to bilibili while yt-dlp is off", n)
	}

	if rec := e.do("PUT", "/admin/settings", e.adminTok, map[string]any{"ytdlpEnabled": true}); rec.Code != http.StatusOK {
		t.Fatalf("enabling: %d %s", rec.Code, rec.Body)
	}
	st := mgDecode[ytdlp.QRState](t, e.do("POST", path, e.adminTok, nil), http.StatusOK)
	if st.State != ytdlp.QRWaiting || st.QR == nil || st.ExpiresAt == 0 {
		t.Fatalf("started: %+v", st)
	}
	if stub.count() == 0 {
		t.Fatal("starting sent nothing to the stub")
	}
	if st := mgDecode[ytdlp.QRState](t, e.do("GET", path, e.adminTok, nil), http.StatusOK); st.State != ytdlp.QRWaiting {
		t.Fatalf("state while waiting: %+v", st)
	}
	// Non-administrators can neither read nor end an open sign-in.
	if rec := e.do("DELETE", path, e.mgrTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("manager canceling: %d", rec.Code)
	}
	st = mgDecode[ytdlp.QRState](t, e.do("DELETE", path, e.adminTok, nil), http.StatusOK)
	if st.State != ytdlp.QRExpired || st.QR != nil {
		t.Fatalf("canceled: %+v", st)
	}
}

// A demo server refuses to start or cancel a sign-in, whoever asks, and contacts nobody.
func TestDemoRefusesBilibiliQR(t *testing.T) {
	e := newDemoEnv(t)
	stub := useStubBilibili(t, e.app)
	for _, method := range []string{"POST", "DELETE"} {
		if code := nativeErrorCode(t, e.do(method, "/admin/ytdlp/bilibili/qr", ""), http.StatusForbidden); code != CodeDemoReadOnly {
			t.Fatalf("%s in demo mode: %s", method, code)
		}
	}
	if n := stub.count(); n != 0 {
		t.Fatalf("%d requests to bilibili in demo mode", n)
	}
}
