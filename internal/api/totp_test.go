package api

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rainy/internal/model"
)

// testTOTP is RFC 6238 (SHA-1, six digits, 30 s) for the base32 secret at t + offset steps.
func testTOTP(t *testing.T, secret string, offset int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix()/30+offset))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	o := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[o:o+4])&0x7fffffff)%1_000_000)
}

func TestNativeTwoFactorSignIn(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	serve := func(req *http.Request) *httptest.ResponseRecorder { return nativeServe(t, h, req) }
	login := func(body map[string]string) *httptest.ResponseRecorder {
		return serve(nativeRequest(t, "POST", "/auth/login", "", body))
	}

	setup := serve(nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "root", "password": "example-root", "setupCode": a.Auth.SetupCode()}))
	nativeExpect(t, setup, 201)
	own := nativeSessionCookie(setup)
	other := nativeSessionCookie(login(map[string]string{"username": "root", "password": "example-root"}))
	as := func(req *http.Request) *http.Request { return nativeWithCookie(req, own) }

	// Setup: the secret and its QR code.
	enr := nativeJSON[totpSetupResponse](t, serve(as(nativeRequest(t, "POST", "/me/totp/setup", "", nil))), 200)
	if len(enr.Secret) != 32 || enr.QR == nil || enr.QR.Size == 0 || enr.URI == "" || enr.ExpiresAt == 0 {
		t.Fatalf("setup = %+v", enr)
	}
	if code := nativeErrorCode(t, serve(as(nativeRequest(t, "PUT", "/me/totp", "", map[string]string{"password": "example-root", "code": "000000"}))), 400); code != CodeTOTPInvalid {
		t.Fatalf("wrong code: %s", code)
	}
	nativeErrorCode(t, serve(as(nativeRequest(t, "PUT", "/me/totp", "", map[string]string{"password": "wrong", "code": testTOTP(t, enr.Secret, 0)}))), 403)
	app := nativeJSON[appPasswordResponse](t, serve(as(nativeRequest(t, "PUT", "/me/totp", "", map[string]string{"password": "example-root", "code": testTOTP(t, enr.Secret, 0)}))), 200)
	if app.AppPassword == "" {
		t.Fatal("no app password")
	}
	me := nativeJSON[model.User](t, serve(as(nativeRequest(t, "GET", "/me", "", nil))), 200)
	if !me.TwoFactor || !me.HasAppPassword {
		t.Fatalf("me = %+v", me)
	}
	// Turning it on ended the other session and kept this one.
	nativeErrorCode(t, serve(nativeWithCookie(nativeRequest(t, "GET", "/me", "", nil), other)), 401)
	nativeErrorCode(t, serve(as(nativeRequest(t, "POST", "/me/totp/setup", "", nil))), 409)

	// Login asks for the code.
	if code := nativeErrorCode(t, login(map[string]string{"username": "root", "password": "example-root"}), 401); code != CodeTOTPRequired {
		t.Fatalf("login without a code: %s", code)
	}
	if code := nativeErrorCode(t, login(map[string]string{"username": "root", "password": "wrong", "code": testTOTP(t, enr.Secret, 1)}), 401); code != CodeUnauthorized {
		t.Fatalf("wrong password: %s", code)
	}
	if code := nativeErrorCode(t, login(map[string]string{"username": "root", "password": "example-root", "code": "123 45"}), 401); code != CodeTOTPInvalid {
		t.Fatalf("malformed code: %s", code)
	}
	code := testTOTP(t, enr.Secret, 1)
	u := nativeJSON[model.User](t, login(map[string]string{"username": "root", "password": "example-root", "code": code}), 200)
	if !u.TwoFactor {
		t.Fatalf("login user = %+v", u)
	}

	// A new app password.
	next := nativeJSON[appPasswordResponse](t, serve(as(nativeRequest(t, "POST", "/me/app-password", "", nil))), 200)
	if next.AppPassword == app.AppPassword {
		t.Fatal("the app password did not change")
	}
	// A code works once.
	nativeErrorCode(t, serve(as(nativeRequest(t, "DELETE", "/me/totp", "", map[string]string{"password": "example-root", "code": code}))), 400)

	// An administrator cannot reset their own without the password and a code.
	nativeErrorCode(t, serve(as(nativeRequest(t, "DELETE", "/admin/users/"+me.ID+"/totp", "", nil))), 403)
	if me = nativeJSON[model.User](t, serve(as(nativeRequest(t, "GET", "/me", "", nil))), 200); !me.TwoFactor || !me.HasAppPassword {
		t.Fatalf("after a refused self reset: %+v", me)
	}

	// Changing the own password revokes the app password and keeps two-factor sign-in on.
	nativeExpect(t, serve(as(nativeRequest(t, "PUT", "/me/password", "", map[string]string{"currentPassword": "example-root", "newPassword": "example-new"}))), 204)
	if me = nativeJSON[model.User](t, serve(as(nativeRequest(t, "GET", "/me", "", nil))), 200); !me.TwoFactor || me.HasAppPassword {
		t.Fatalf("after the password change: %+v", me)
	}

	// Another user's two-factor sign-in.
	bob := nativeJSON[model.User](t, serve(as(nativeRequest(t, "POST", "/admin/users", "", map[string]string{"username": "bob", "password": "example-bob"}))), 201)
	bobCookie := nativeSessionCookie(login(map[string]string{"username": "bob", "password": "example-bob"}))
	asBob := func(req *http.Request) *http.Request { return nativeWithCookie(req, bobCookie) }
	bobEnr := nativeJSON[totpSetupResponse](t, serve(asBob(nativeRequest(t, "POST", "/me/totp/setup", "", nil))), 200)
	nativeJSON[appPasswordResponse](t, serve(asBob(nativeRequest(t, "PUT", "/me/totp", "", map[string]string{"password": "example-bob", "code": testTOTP(t, bobEnr.Secret, 0)}))), 200)

	// An administrator's password reset revokes their app password too.
	bob = nativeJSON[model.User](t, serve(as(nativeRequest(t, "PUT", "/admin/users/"+bob.ID, "", map[string]string{"password": "example-bob-reset"}))), 200)
	if !bob.TwoFactor || bob.HasAppPassword {
		t.Fatalf("after the admin password reset: %+v", bob)
	}

	// An administrator's reset turns it off without a code.
	bob = nativeJSON[model.User](t, serve(as(nativeRequest(t, "DELETE", "/admin/users/"+bob.ID+"/totp", "", nil))), 200)
	if bob.TwoFactor || bob.HasAppPassword {
		t.Fatalf("after the reset: %+v", bob)
	}
	nativeExpect(t, login(map[string]string{"username": "bob", "password": "example-bob-reset"}), 200)
}
