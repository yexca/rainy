package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"rainy/internal/model"
	"rainy/internal/store"
)

func TestBrowserName(t *testing.T) {
	const (
		win    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
		mac    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
		iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) "
		chrome = "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 "
	)
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0": "Firefox · Windows",
		win + chrome + "Safari/537.36":                                                                         "Chrome · Windows",
		win + chrome + "Safari/537.36 Edg/140.0":                                                               "Edge · Windows",
		win + chrome + "Safari/537.36 OPR/120.0":                                                               "Opera · Windows",
		mac + "AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15":                          "Safari · macOS",
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                               "Firefox · Linux",
		"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) " + chrome + "Safari/537.36":                                 "Chrome · ChromeOS",
		"Mozilla/5.0 (Linux; Android 10; K) " + chrome + "Mobile Safari/537.36":                                "Chrome · Android",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 SamsungBrowser/28.0 Chrome/130.0 Safari/537.36": "Samsung Internet · Android",
		iphone + "Version/18.0 Mobile/15E148 Safari/604.1":                                                     "Safari · iOS",
		iphone + "CriOS/140.0 Mobile/15E148 Safari/604.1":                                                      "Chrome · iOS",
		iphone + "FxiOS/140.0 Mobile/15E148 Safari/605.1.15":                                                   "Firefox · iOS",
		// An app installed to the home screen names no browser.
		iphone + "Mobile/15E148": "iOS",
		"Mozilla/5.0 (iPad; CPU OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1": "Safari · iPadOS",
		"curl/8.0.0": "",
		"":           "",
	} {
		if got := browserName(ua); got != want {
			t.Errorf("browserName(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestCleanDeviceName(t *testing.T) {
	for in, want := range map[string]string{
		"Example phone":                        "Example phone",
		"  手机 📱\n":                             "手机 📱",
		strings.Repeat("机", 100):               strings.Repeat("机", 100),
		" " + strings.Repeat("x", 100) + "\t ": strings.Repeat("x", 100),
	} {
		if got, err := CleanDeviceName(in); err != nil || got != want {
			t.Errorf("CleanDeviceName(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", " \t\n", strings.Repeat("机", 101), "a\nb", "a\x00b", "a\x7fb", "a\u0085b"} {
		if got, err := CleanDeviceName(in); !errors.Is(err, ErrValidation) || got != "" {
			t.Errorf("CleanDeviceName(%q) = %q, %v", in, got, err)
		}
	}
}

func TestSessions(t *testing.T) {
	s, st, clk := newService(t)
	alice, bob := &model.User{Username: "alice"}, &model.User{Username: "bob"}
	for _, u := range []*model.User{alice, bob} {
		if err := s.CreateUser(ctx, u, "secret1"); err != nil {
			t.Fatal(err)
		}
	}
	signIn := func(username string, d Device) string {
		t.Helper()
		in, err := s.SignIn(ctx, username, "secret1", "", d)
		if err != nil {
			t.Fatal(err)
		}
		if want := clk.now().Add(s.SessionTTL()).UnixMilli(); in.ExpiresAt != want || in.User.Username != username {
			t.Fatalf("signed in: %+v, want it to expire at %d", in, want)
		}
		return in.Token
	}
	const firefox = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"
	old := signIn("alice", Device{UserAgent: "Example/1.0", IP: "192.0.2.1"})
	clk.add(30 * time.Minute)
	web := signIn("alice", Device{UserAgent: firefox, IP: "192.0.2.2"})
	clk.add(5 * time.Minute)
	phone := signIn("alice", Device{Name: "Example phone", UserAgent: firefox, IP: "192.0.2.3"})
	bobs := signIn("bob", Device{Name: "Example tablet"})

	list := func(current string) []model.SessionInfo {
		t.Helper()
		got, err := s.Sessions(ctx, alice.ID, HashToken(current))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	summary := func(sessions []model.SessionInfo) []string {
		var out []string
		for _, e := range sessions {
			mark := ""
			if e.Current {
				mark = "*"
			}
			out = append(out, e.Name+"@"+e.IP+mark)
		}
		return out
	}
	if got := summary(list(web)); !slices.Equal(got, []string{"Example phone@192.0.2.3", "Firefox · Windows@192.0.2.2*", "@192.0.2.1"}) {
		t.Fatalf("sessions = %q", got)
	}
	// Using a session moves it up and its end back.
	clk.add(5 * time.Minute)
	if _, err := s.SessionUser(ctx, web); err != nil {
		t.Fatal(err)
	}
	all := list("no session")
	if got := summary(all); !slices.Equal(got, []string{"Firefox · Windows@192.0.2.2", "Example phone@192.0.2.3", "@192.0.2.1"}) {
		t.Fatalf("sessions after use = %q", got)
	}
	if now := clk.now().UnixMilli(); all[0].LastSeenAt != now || all[0].ExpiresAt != now+s.SessionTTL().Milliseconds() || all[0].CreatedAt >= now {
		t.Fatalf("used session = %+v", all[0])
	}
	ids := map[string]bool{}
	for _, e := range all {
		ids[e.ID] = true
		for _, tok := range []string{old, web, phone} {
			if e.ID == tok || strings.Contains(HashToken(tok), e.ID) || HashToken(e.ID) == HashToken(tok) {
				t.Fatalf("id %q gives a credential away", e.ID)
			}
		}
	}
	if len(ids) != 3 {
		t.Fatalf("ids = %v", ids)
	}

	// Somebody else's session is as unknown as one that does not exist.
	for _, id := range []string{SessionID(HashToken(bobs)), HashToken(phone), phone, "nope", ""} {
		if err := s.EndSession(ctx, alice.ID, id); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("ending %q: %v", id, err)
		}
	}
	if _, err := s.SessionUser(ctx, bobs); err != nil {
		t.Fatalf("bob was signed out: %v", err)
	}
	phoneID := SessionID(HashToken(phone))
	if err := s.EndSession(ctx, alice.ID, phoneID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, phone); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("ended session: %v", err)
	}
	if err := s.EndSession(ctx, alice.ID, phoneID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("ending twice: %v", err)
	}

	// An expired session is not listed, even while its row is still there.
	clk.add(20 * time.Minute)
	if got := summary(list(web)); !slices.Equal(got, []string{"Firefox · Windows@192.0.2.2*"}) {
		t.Fatalf("with an expired session = %q", got)
	}
	if _, err := st.GetSession(ctx, HashToken(old)); err != nil {
		t.Fatalf("the expired row should still exist here: %v", err)
	}
	if err := s.EndSession(ctx, alice.ID, SessionID(HashToken(old))); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("ending an expired session: %v", err)
	}
}

func TestRequestToken(t *testing.T) {
	for _, c := range []struct {
		name, header, cookie, token string
		bearer                      bool
	}{
		{"nothing", "", "", "", false},
		{"cookie", "", "c", "c", false},
		{"bearer", "Bearer b", "", "b", true},
		{"bearer beats the cookie", "Bearer b", "c", "b", true},
		{"any case and spaces", "bEaReR   b ", "c", "b", true},
		{"bearer without a token", "Bearer", "c", "", true},
		{"bearer with spaces only", "Bearer   ", "c", "", true},
		{"basic leaves the cookie alone", "Basic dTpw", "c", "c", false},
		{"digest leaves the cookie alone", `Digest username="u"`, "c", "c", false},
		{"another scheme that starts alike", "BearerX b", "c", "c", false},
		{"no scheme", "b", "c", "c", false},
		{"basic alone", "Basic dTpw", "", "", false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		if c.header != "" {
			r.Header.Set("Authorization", c.header)
		}
		if c.cookie != "" {
			r.AddCookie(&http.Cookie{Name: CookieName, Value: c.cookie})
		}
		if token, bearer := RequestToken(r); token != c.token || bearer != c.bearer {
			t.Errorf("%s: %q, %v, want %q, %v", c.name, token, bearer, c.token, c.bearer)
		}
	}
}

func wantRetry(t *testing.T, err error, want time.Duration) {
	t.Helper()
	var re *RetryError
	if !errors.As(err, &re) || !errors.Is(err, ErrRateLimited) || re.After != want {
		t.Fatalf("error %v (%+v), want one to retry after %v", err, re, want)
	}
}

// The wait of a refused sign-in is what is left of the longest lock among the address and the
// username, and is the same for a username nobody has.
func TestSignInRetryAfter(t *testing.T) {
	s, _, clk := newService(t)
	if err := s.CreateUser(ctx, &model.User{Username: "alice"}, "secret1"); err != nil {
		t.Fatal(err)
	}
	signIn := func(username, ip string) error {
		_, err := s.SignIn(ctx, username, "wrong", "", Device{IP: ip})
		return err
	}
	fail := func(username, ip string) {
		t.Helper()
		for range maxFailures {
			if err := signIn(username, ip); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatal(err)
			}
		}
	}
	fail("alice", "192.0.2.1")
	fail("nobody", "192.0.2.2")
	clk.add(time.Minute + 300*time.Millisecond)
	left := lockoutPeriod - time.Minute - 300*time.Millisecond
	wantRetry(t, signIn("alice", "192.0.2.9"), left)
	wantRetry(t, signIn("nobody", "192.0.2.9"), left)
	wantRetry(t, signIn("somebody", "192.0.2.1"), left)

	fail("later", "192.0.2.3")
	wantRetry(t, signIn("alice", "192.0.2.3"), lockoutPeriod)
	wantRetry(t, signIn("later", "192.0.2.1"), lockoutPeriod)
}

func TestLimiterRetryAfterInFlight(t *testing.T) {
	l, _ := newTestLimiter()
	for range testMax {
		if !l.Acquire("k") {
			t.Fatal("refused too early")
		}
	}
	if l.Acquire("k") || l.RetryAfter("k", "", "unknown") != time.Second {
		t.Fatalf("attempts in flight: retry after %v", l.RetryAfter("k"))
	}
	g := newCodeGuard((&clock{t: time.Unix(1_800_000_000, 0)}).now)
	for range codeMaxFailures {
		if !g.acquire("u") {
			t.Fatal("refused too early")
		}
	}
	if g.acquire("u") || g.retryAfter("u") != time.Second {
		t.Fatalf("codes in flight: retry after %v", g.retryAfter("u"))
	}
}

func TestSetupCodeRetryAfter(t *testing.T) {
	s, _, clk := newService(t)
	code, err := s.BeginSetup()
	if err != nil {
		t.Fatal(err)
	}
	for range setupMaxFailures {
		_ = s.CheckSetupCode("wrong", "192.0.2.1")
	}
	clk.add(4 * time.Minute)
	wantRetry(t, s.CheckSetupCode(code, "192.0.2.1"), setupLockout-4*time.Minute)
}

// Only the right password tells that the codes are locked, and for how long.
func TestTwoFactorCodeRetryAfter(t *testing.T) {
	s, clk, u, _ := newTwoFactorUser(t)
	spendCodeBudget(t, s)
	clk.add(5 * time.Minute)
	_, err := s.SignIn(ctx, "alice", "secret1", "000000", Device{IP: "192.0.2.1"})
	wantRetry(t, err, codeLockoutBase-5*time.Minute)
	if !errors.Is(err, ErrTOTPLocked) {
		t.Fatal(err)
	}
	wantRetry(t, s.DisableTwoFactor(ctx, u, "secret1", "000000"), codeLockoutBase-5*time.Minute)
	if _, err := s.SignIn(ctx, "alice", "wrong", "000000", Device{IP: "192.0.2.1"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password while the codes are locked: %v", err)
	}
}
