package subsonic

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/url"
	"testing"
)

// turnOnTwoFactor stores a two-factor secret and app password for name directly, as the web
// app's setup would.
func (f *fixture) turnOnTwoFactor(name, appPassword string) {
	f.t.Helper()
	ctx := context.Background()
	u, err := f.app.Store.GetUserByUsername(ctx, name)
	if err != nil {
		f.t.Fatal(err)
	}
	c := f.app.Auth.Crypto()
	secret, _ := c.Encrypt("JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP")
	app, _ := c.Encrypt(appPassword)
	if on, err := f.app.Store.EnableUserTwoFactor(ctx, u.ID, secret, 1, app); err != nil || !on {
		f.t.Fatalf("turning two-factor sign-in on: %v, %v", on, err)
	}
}

// hasAppPassword reports whether name has an app password stored.
func (f *fixture) hasAppPassword(name string) bool {
	f.t.Helper()
	u, err := f.app.Store.GetUserByUsername(context.Background(), name)
	if err != nil {
		f.t.Fatal(err)
	}
	return u.HasAppPassword
}

// An administrator's password reset through Subsonic revokes the user's app password.
func TestPasswordResetRevokesTheAppPassword(t *testing.T) {
	f := newFixture(t)
	const app = "abcd-efgh-ijkl-mnop"

	f.turnOnTwoFactor("alice", app)
	f.ok("updateUser", f.adminParams(), "username", "alice", "password", "newpass1")
	if f.hasAppPassword("alice") {
		t.Error("updateUser kept alice's app password")
	}
	if code := f.failCode("ping", creds("alice", app)); code != codeWrongCredentials {
		t.Errorf("revoked app password after updateUser: code %d", code)
	}

	alice, err := f.app.Store.GetUserByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	next, err := f.app.Auth.NewAppPassword(context.Background(), alice)
	if err != nil {
		t.Fatal(err)
	}
	f.ok("ping", creds("alice", next))
	f.ok("changePassword", f.adminParams(), "username", "alice", "password", "newpass2")
	if f.hasAppPassword("alice") {
		t.Error("an administrator's changePassword kept alice's app password")
	}
	if code := f.failCode("ping", creds("alice", next)); code != codeWrongCredentials {
		t.Errorf("revoked app password after changePassword: code %d", code)
	}
}

func tokenCreds(user, pass, salt string) url.Values {
	return url.Values{"u": {user}, "t": {fmt.Sprintf("%x", md5.Sum([]byte(pass+salt)))}, "s": {salt}, "v": {"1.16.1"}, "c": {"test"}}
}

func TestTwoFactorUsesTheAppPassword(t *testing.T) {
	f := newFixture(t)
	const app = "abcd-efgh-ijkl-mnop"
	f.turnOnTwoFactor("admin", app)

	if code := f.failCode("ping", f.adminParams()); code != codeWrongCredentials {
		t.Fatalf("account password with two-factor on: code %d", code)
	}
	if code := f.failCode("ping", tokenCreds("admin", "adminpass", "s1")); code != codeWrongCredentials {
		t.Fatalf("account password token with two-factor on: code %d", code)
	}
	f.ok("ping", creds("admin", app))
	f.ok("ping", tokenCreds("admin", app, "s2"))
	f.ok("getUsers", creds("admin", app))

	// Account changes need the web app.
	for _, c := range []struct {
		method string
		kv     []string
	}{
		{"createUser", []string{"username", "mallory", "password", "secret", "email", "m@example.com"}},
		{"updateUser", []string{"username", "alice", "adminRole", "true"}},
		{"deleteUser", []string{"username", "alice"}},
		{"changePassword", []string{"username", "admin", "password", "changed"}},
	} {
		if code := f.failCode(c.method, creds("admin", app), c.kv...); code != codeNotAuthorized {
			t.Errorf("%s with the app password: code %d", c.method, code)
		}
	}
	if u, _ := f.app.Store.GetUserByUsername(context.Background(), "alice"); u == nil || u.IsAdmin {
		t.Error("an app password changed alice")
	}

	// Without an app password, Subsonic refuses every password.
	ctx := context.Background()
	u, _ := f.app.Store.GetUserByUsername(ctx, "admin")
	if err := f.app.Store.SetUserAppPassword(ctx, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	if code := f.failCode("ping", tokenCreds("admin", "", "s3")); code != codeWrongCredentials {
		t.Errorf("empty app password token: code %d", code)
	}
	// Other users are unaffected.
	f.ok("ping", f.aliceParams())
}
