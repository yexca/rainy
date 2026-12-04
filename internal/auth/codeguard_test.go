package auth

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"rainy/internal/model"
)

// newTwoFactorUser creates alice with two-factor sign-in on and returns her and her secret.
func newTwoFactorUser(t *testing.T) (*Service, *clock, *model.User, []byte) {
	t.Helper()
	s, st, c := newService(t)
	u := &model.User{Username: "alice"}
	if err := s.CreateUser(ctx, u, "secret1"); err != nil {
		t.Fatal(err)
	}
	secret, _ := enable(t, s, c, u)
	fresh, err := st.GetUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, fresh, secret
}

// spendCodeBudget sends codeMaxFailures wrong codes with the right password.
func spendCodeBudget(t *testing.T, s *Service) {
	t.Helper()
	for i := range codeMaxFailures {
		if _, _, err := s.LoginWithCode(ctx, "alice", "secret1", "000000", "", "192.0.2.1"); !errors.Is(err, ErrTOTPInvalid) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
}

// loginWithCurrentCode signs alice in with the code of a step not used before.
func loginWithCurrentCode(s *Service, c *clock, secret []byte) error {
	c.add(totpPeriod * time.Second)
	_, _, err := s.LoginWithCode(ctx, "alice", "secret1", totpCode(secret, totpStep(c.now())), "", "192.0.2.1")
	return err
}

func TestCodeLockoutLengths(t *testing.T) {
	want := []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour,
		8 * time.Hour, 16 * time.Hour, 24 * time.Hour, 24 * time.Hour}
	for locks, w := range want {
		if got := codeLockout(locks); got != w {
			t.Errorf("codeLockout(%d) = %v, want %v", locks, got, w)
		}
	}
}

// Wrong codes spend a per-user budget whose lock grows with each spend and refuses even
// the right code; a correct code brings the next lock back to the shortest.
func TestTwoFactorCodeLockoutEscalates(t *testing.T) {
	s, c, _, secret := newTwoFactorUser(t)

	spendCodeBudget(t, s)
	if err := loginWithCurrentCode(s, c, secret); !errors.Is(err, ErrTOTPLocked) || !errors.Is(err, ErrRateLimited) {
		t.Fatalf("right code while locked: %v", err)
	}
	// The password step still answers as before.
	if _, _, err := s.LoginWithCode(ctx, "alice", "wrong", "000000", "", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password while locked: %v", err)
	}
	if _, _, err := s.Login(ctx, "alice", "secret1", "", "192.0.2.1"); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("no code while locked: %v", err)
	}
	c.add(codeLockoutBase - 3*totpPeriod*time.Second)
	if err := loginWithCurrentCode(s, c, secret); !errors.Is(err, ErrTOTPLocked) {
		t.Fatalf("right code at the end of the first lock: %v", err)
	}
	c.add(totpPeriod * time.Second)

	// The second spend locks for twice as long.
	spendCodeBudget(t, s)
	c.add(codeLockoutBase)
	if err := loginWithCurrentCode(s, c, secret); !errors.Is(err, ErrTOTPLocked) {
		t.Fatalf("right code after %v of the second lock: %v", codeLockoutBase, err)
	}
	c.add(codeLockoutBase)
	if err := loginWithCurrentCode(s, c, secret); err != nil {
		t.Fatalf("right code after the second lock: %v", err)
	}

	// The correct code cleared the budget: the next lock is the shortest again.
	spendCodeBudget(t, s)
	c.add(codeLockoutBase)
	if err := loginWithCurrentCode(s, c, secret); err != nil {
		t.Fatalf("right code after a lock following a correct code: %v", err)
	}
}

// A day without wrong codes after a lock ends brings the next lock back to the shortest.
func TestTwoFactorCodeBudgetIsForgottenAfterADay(t *testing.T) {
	s, c, _, secret := newTwoFactorUser(t)
	spendCodeBudget(t, s)
	c.add(codeLockoutBase + codeForget)
	spendCodeBudget(t, s)
	c.add(codeLockoutBase)
	if err := loginWithCurrentCode(s, c, secret); err != nil {
		t.Fatalf("right code after a lock a day later: %v", err)
	}
}

// Nobody without the password reaches the code step, so wrong passwords with codes neither
// spend the budget nor lock the user's code step; users without two-factor sign-in never
// touch it.
func TestTwoFactorCodeBudgetNeedsThePassword(t *testing.T) {
	s, c, _, secret := newTwoFactorUser(t)
	if err := s.CreateUser(ctx, &model.User{Username: "bob"}, "secret2"); err != nil {
		t.Fatal(err)
	}
	for i := range maxFailures - 1 {
		if _, _, err := s.LoginWithCode(ctx, "alice", "wrong", "000000", "", "198.51.100."+strconv.Itoa(i)); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("wrong password %d: %v", i, err)
		}
	}
	for i := range 2 * codeMaxFailures {
		if _, _, err := s.LoginWithCode(ctx, "bob", "secret2", "000000", "", "203.0.113."+strconv.Itoa(i)); err != nil {
			t.Fatalf("login without two-factor sign-in, with a code: %v", err)
		}
	}
	s.codes.mu.Lock()
	entries := len(s.codes.entries)
	s.codes.mu.Unlock()
	if entries != 0 {
		t.Fatalf("code budget entries = %d, want 0", entries)
	}
	if err := loginWithCurrentCode(s, c, secret); err != nil {
		t.Fatalf("right password and code after wrong passwords: %v", err)
	}
}

// Turning two-factor sign-in off checks the code within the same budget.
func TestTwoFactorDisableSharesTheCodeBudget(t *testing.T) {
	s, c, u, secret := newTwoFactorUser(t)
	for i := range codeMaxFailures {
		if err := s.DisableTwoFactor(ctx, u, "secret1", "000000"); !errors.Is(err, ErrTOTPInvalid) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	c.add(totpPeriod * time.Second)
	if err := s.DisableTwoFactor(ctx, u, "secret1", totpCode(secret, totpStep(c.now()))); !errors.Is(err, ErrTOTPLocked) {
		t.Fatalf("disable with the right code while locked: %v", err)
	}
	if err := loginWithCurrentCode(s, c, secret); !errors.Is(err, ErrTOTPLocked) {
		t.Fatalf("sign in after wrong codes to disable: %v", err)
	}
}

// A password change (every password reset goes through it) and an administrator's
// two-factor reset clear the budget.
func TestTwoFactorCodeBudgetResets(t *testing.T) {
	s, c, u, secret := newTwoFactorUser(t)
	spendCodeBudget(t, s)
	if err := s.ChangePassword(ctx, u.ID, "secret1"); err != nil {
		t.Fatal(err)
	}
	if err := loginWithCurrentCode(s, c, secret); err != nil {
		t.Fatalf("right code after a password change: %v", err)
	}

	spendCodeBudget(t, s)
	if err := s.ResetTwoFactor(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	s.codes.mu.Lock()
	_, kept := s.codes.entries[u.ID]
	s.codes.mu.Unlock()
	if kept {
		t.Fatal("the two-factor reset kept the code budget")
	}
}

// In-flight checks count against the budget, so a parallel burst cannot exceed it.
func TestCodeGuardCountsInFlightChecks(t *testing.T) {
	g := newCodeGuard(time.Now)
	for i := range codeMaxFailures {
		if !g.acquire("example-user") {
			t.Fatalf("check %d refused", i)
		}
	}
	if g.acquire("example-user") {
		t.Fatal("a check beyond the budget was let through while the others were in flight")
	}
	for range codeMaxFailures {
		g.finish("example-user", false, false)
	}
	if !g.acquire("example-user") {
		t.Fatal("checks that ended without a verdict kept the budget spent")
	}
}

// The map stays bounded: unlocked entries make room, locked ones are kept.
func TestCodeGuardIsBounded(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	g := newCodeGuard(func() time.Time { return now })
	for i := range maxLimiterEntries {
		g.entries["example-"+strconv.Itoa(i)] = &codeEntry{failures: 1, lastFailure: now}
	}
	g.entries["example-0"] = &codeEntry{locks: 1, lastFailure: now, lockedUntil: now.Add(time.Hour)}
	if !g.acquire("example-new") {
		t.Fatal("a new user was refused")
	}
	if len(g.entries) > maxLimiterEntries {
		t.Fatalf("entries = %d, want at most %d", len(g.entries), maxLimiterEntries)
	}
	if g.entries["example-0"] == nil {
		t.Fatal("a locked entry was dropped")
	}
}
