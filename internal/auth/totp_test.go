package auth

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"rainy/internal/model"
)

// RFC 6238 appendix B: the SHA-1 secret "12345678901234567890" gives 94287082 at T=59s and
// 07081804 at T=1111111109s (eight digits; six are the last six).
func TestTOTPCodeMatchesRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, c := range []struct {
		at   int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {2000000000, "279037"}} {
		if got := totpCode(secret, totpStep(time.Unix(c.at, 0))); got != c.want {
			t.Errorf("code at %d = %s, want %s", c.at, got, c.want)
		}
	}
}

func TestMatchTOTPWindowAndFormat(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111109, 0)
	step := totpStep(now)
	for _, c := range []struct {
		code string
		ok   bool
		step int64
	}{
		{totpCode(secret, step), true, step},
		{"081 804", true, step},
		{"081-804", true, step},
		{totpCode(secret, step-1), true, step - 1},
		{totpCode(secret, step+1), true, step + 1},
		{totpCode(secret, step-2), false, 0},
		{"", false, 0},
		{"08180", false, 0},
		{"0818045", false, 0},
		{"08180a", false, 0},
	} {
		got, ok := matchTOTP(secret, c.code, now)
		if ok != c.ok || got != c.step {
			t.Errorf("matchTOTP(%q) = %d, %v; want %d, %v", c.code, got, ok, c.step, c.ok)
		}
	}
}

func TestTOTPURIAndAppPassword(t *testing.T) {
	uri, err := url.Parse(totpURI("JBSWY3DPEHPK3PXP", "a b"))
	if err != nil || uri.Scheme != "otpauth" || uri.Host != "totp" || uri.Path != "/Rainy:a b" {
		t.Fatalf("uri = %v, %v", uri, err)
	}
	if q := uri.Query(); q.Get("secret") != "JBSWY3DPEHPK3PXP" || q.Get("issuer") != "Rainy" || q.Get("digits") != "6" || q.Get("period") != "30" {
		t.Errorf("query = %v", q)
	}
	pattern := regexp.MustCompile(`^[a-z2-7]{4}(-[a-z2-7]{4}){3}$`)
	a, _ := newAppPassword()
	b, _ := newAppPassword()
	if !pattern.MatchString(a) || a == b {
		t.Errorf("app passwords %q, %q", a, b)
	}
}

// enable turns alice's two-factor sign-in on and returns her secret and app password.
func enable(t *testing.T, s *Service, c *clock, u *model.User) ([]byte, string) {
	t.Helper()
	e, err := s.BeginTwoFactor(u)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := totpEncoding.DecodeString(e.Secret)
	if err != nil || len(secret) != totpSecretBytes || !strings.HasPrefix(e.URI, "otpauth://totp/Rainy:"+u.Username+"?") {
		t.Fatalf("enrollment = %+v, %v", e, err)
	}
	app, err := s.EnableTwoFactor(ctx, u, "secret1", totpCode(secret, totpStep(c.now())))
	if err != nil {
		t.Fatal(err)
	}
	return secret, app
}

func TestTwoFactorLogin(t *testing.T) {
	s, st, c := newService(t)
	u := &model.User{Username: "alice"}
	if err := s.CreateUser(ctx, u, "secret1"); err != nil {
		t.Fatal(err)
	}
	secret, app := enable(t, s, c, u)
	fresh, _ := st.GetUser(ctx, u.ID)
	if !fresh.TwoFactor || !fresh.HasAppPassword || strings.Contains(fresh.TOTPSecretEnc, strings.ToUpper(totpEncoding.EncodeToString(secret))) {
		t.Fatalf("stored user = %+v", fresh)
	}

	if _, _, err := s.Login(ctx, "alice", "secret1", "", "192.0.2.1"); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("login without a code: %v", err)
	}
	if _, _, err := s.LoginWithCode(ctx, "alice", "wrong", "123456", "", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password with a code: %v", err)
	}
	// The code that confirmed the setup was spent.
	if _, _, err := s.LoginWithCode(ctx, "alice", "secret1", totpCode(secret, totpStep(c.now())), "", "192.0.2.1"); !errors.Is(err, ErrTOTPInvalid) {
		t.Fatalf("reused enrollment code: %v", err)
	}
	c.add(totpPeriod * time.Second)
	code := totpCode(secret, totpStep(c.now()))
	if _, _, err := s.LoginWithCode(ctx, "alice", "secret1", code, "", "192.0.2.1"); err != nil {
		t.Fatalf("login with a fresh code: %v", err)
	}
	if _, _, err := s.LoginWithCode(ctx, "alice", "secret1", code, "", "192.0.2.1"); !errors.Is(err, ErrTOTPInvalid) {
		t.Fatalf("replayed code: %v", err)
	}

	// Subsonic: only the app password.
	fresh, _ = st.GetUser(ctx, u.ID)
	if s.CheckSubsonicPassword(fresh, "secret1") || !s.CheckSubsonicPassword(fresh, app) {
		t.Error("Subsonic password check does not use the app password")
	}
	if plain, err := s.SubsonicPassword(fresh); err != nil || plain != app {
		t.Errorf("SubsonicPassword = %q, %v", plain, err)
	}
	next, err := s.NewAppPassword(ctx, fresh)
	if err != nil || next == app {
		t.Fatalf("new app password: %q, %v", next, err)
	}
	fresh, _ = st.GetUser(ctx, u.ID)
	if s.CheckSubsonicPassword(fresh, app) || !s.CheckSubsonicPassword(fresh, next) {
		t.Error("the replaced app password still works")
	}

	// Turning it off needs the password and a fresh code.
	c.add(totpPeriod * time.Second)
	code = totpCode(secret, totpStep(c.now()))
	if err := s.DisableTwoFactor(ctx, fresh, "wrong", code); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disable with a wrong password: %v", err)
	}
	if err := s.DisableTwoFactor(ctx, fresh, "secret1", "000000"); !errors.Is(err, ErrTOTPInvalid) {
		t.Fatalf("disable with a wrong code: %v", err)
	}
	if err := s.DisableTwoFactor(ctx, fresh, "secret1", code); err != nil {
		t.Fatal(err)
	}
	fresh, _ = st.GetUser(ctx, u.ID)
	if fresh.TwoFactor || fresh.HasAppPassword || !s.CheckSubsonicPassword(fresh, "secret1") {
		t.Fatalf("after disabling: %+v", fresh)
	}
	if _, _, err := s.Login(ctx, "alice", "secret1", "", "192.0.2.1"); err != nil {
		t.Fatalf("login after disabling: %v", err)
	}
}

// Wrong codes also count as failed logins of their address (the per-user code budget is
// in codeguard_test.go).
func TestTwoFactorWrongCodesCountAsFailedLogins(t *testing.T) {
	s, _, c := newService(t)
	u := &model.User{Username: "alice"}
	if err := s.CreateUser(ctx, u, "secret1"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateUser(ctx, &model.User{Username: "bob"}, "secret2"); err != nil {
		t.Fatal(err)
	}
	enable(t, s, c, u)
	for range codeMaxFailures {
		if _, _, err := s.LoginWithCode(ctx, "alice", "secret1", "000000", "", "198.51.100.9"); !errors.Is(err, ErrTOTPInvalid) {
			t.Fatalf("wrong code: %v", err)
		}
	}
	for range maxFailures - codeMaxFailures {
		if _, _, err := s.Login(ctx, "bob", "wrong", "", "198.51.100.9"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("wrong password: %v", err)
		}
	}
	if _, _, err := s.Login(ctx, "bob", "secret2", "", "198.51.100.9"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("after %d failures from one address: %v", maxFailures, err)
	}
}

func TestTwoFactorEnrollment(t *testing.T) {
	s, st, c := newService(t)
	u := &model.User{Username: "alice"}
	if err := s.CreateUser(ctx, u, "secret1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnableTwoFactor(ctx, u, "secret1", "123456"); !errors.Is(err, ErrNoEnrollment) {
		t.Fatalf("enable without a setup: %v", err)
	}
	e, _ := s.BeginTwoFactor(u)
	secret, _ := totpEncoding.DecodeString(e.Secret)
	code := totpCode(secret, totpStep(c.now()))
	if _, err := s.EnableTwoFactor(ctx, u, "wrong", code); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("enable with a wrong password: %v", err)
	}
	for i := range maxEnrollmentAttempts {
		if _, err := s.EnableTwoFactor(ctx, u, "secret1", "000000"); !errors.Is(err, ErrTOTPInvalid) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	if _, err := s.EnableTwoFactor(ctx, u, "secret1", code); !errors.Is(err, ErrNoEnrollment) {
		t.Fatalf("five wrong codes kept the setup: %v", err)
	}

	e, _ = s.BeginTwoFactor(u)
	c.add(enrollmentTTL)
	secret, _ = totpEncoding.DecodeString(e.Secret)
	if _, err := s.EnableTwoFactor(ctx, u, "secret1", totpCode(secret, totpStep(c.now()))); !errors.Is(err, ErrNoEnrollment) {
		t.Fatalf("expired setup: %v", err)
	}

	_, app := enable(t, s, c, u)
	// A second setup confirmed with a stale user (two confirmations racing) is refused and
	// leaves the first one's secret and app password in place.
	stale, err := s.BeginTwoFactor(u)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := st.GetUser(ctx, u.ID)
	staleSecret, _ := totpEncoding.DecodeString(stale.Secret)
	if _, err := s.EnableTwoFactor(ctx, u, "secret1", totpCode(staleSecret, totpStep(c.now())+1)); !errors.Is(err, ErrTwoFactorOn) {
		t.Fatalf("a racing enable: %v", err)
	}
	fresh, _ := st.GetUser(ctx, u.ID)
	if fresh.TOTPSecretEnc != before.TOTPSecretEnc || !s.CheckSubsonicPassword(fresh, app) {
		t.Fatal("a racing enable replaced the secret or the app password")
	}
	if _, err := s.BeginTwoFactor(fresh); !errors.Is(err, ErrTwoFactorOn) {
		t.Fatalf("setup while on: %v", err)
	}
	if err := s.ResetTwoFactor(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if fresh, _ = st.GetUser(ctx, u.ID); fresh.TwoFactor || fresh.HasAppPassword {
		t.Fatalf("after the reset: %+v", fresh)
	}
	if _, err := s.NewAppPassword(ctx, fresh); !errors.Is(err, ErrTwoFactorOff) {
		t.Fatalf("app password while off: %v", err)
	}
}

// ChangePassword, which every password reset goes through, revokes the app password.
func TestChangePasswordRevokesTheAppPassword(t *testing.T) {
	s, st, c := newService(t)
	u := &model.User{Username: "alice"}
	if err := s.CreateUser(ctx, u, "secret1"); err != nil {
		t.Fatal(err)
	}
	_, app := enable(t, s, c, u)
	if err := s.ChangePassword(ctx, u.ID, "secret2"); err != nil {
		t.Fatal(err)
	}
	fresh, _ := st.GetUser(ctx, u.ID)
	if !fresh.TwoFactor || fresh.HasAppPassword || s.CheckSubsonicPassword(fresh, app) || s.CheckSubsonicPassword(fresh, "secret2") {
		t.Fatalf("after the password change: %+v", fresh)
	}
}
