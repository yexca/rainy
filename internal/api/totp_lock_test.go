package api

import (
	"net/http"
	"testing"
)

// Once a user's wrong two-factor codes spend their budget, sign-in answers 429 even for the
// right code; the password step answers as before.
func TestNativeTwoFactorCodeLockout(t *testing.T) {
	a, _ := newNativeApp(t)
	h := New(a).Routes()
	login := func(body map[string]string) *http.Request { return nativeRequest(t, "POST", "/auth/login", "", body) }

	setup := nativeServe(t, h, nativeRequest(t, "POST", "/auth/setup", "", map[string]string{"username": "root", "password": "example-root", "setupCode": a.Auth.SetupCode()}))
	nativeExpect(t, setup, 201)
	own := nativeSessionCookie(setup)
	enr := nativeJSON[totpSetupResponse](t, nativeServe(t, h, nativeWithCookie(nativeRequest(t, "POST", "/me/totp/setup", "", nil), own)), 200)
	nativeJSON[appPasswordResponse](t, nativeServe(t, h, nativeWithCookie(nativeRequest(t, "PUT", "/me/totp", "",
		map[string]string{"password": "example-root", "code": testTOTP(t, enr.Secret, 0)}), own)), 200)

	for range 5 {
		if code := nativeErrorCode(t, nativeServe(t, h, login(map[string]string{"username": "root", "password": "example-root", "code": "000000"})), 401); code != CodeTOTPInvalid {
			t.Fatalf("wrong code: %s", code)
		}
	}
	right := map[string]string{"username": "root", "password": "example-root", "code": testTOTP(t, enr.Secret, 1)}
	if code := nativeErrorCode(t, nativeServe(t, h, login(right)), http.StatusTooManyRequests); code != CodeRateLimited {
		t.Fatalf("right code after five wrong ones: %s", code)
	}
	if code := nativeErrorCode(t, nativeServe(t, h, login(map[string]string{"username": "root", "password": "example-wrong", "code": "000000"})), 401); code != CodeUnauthorized {
		t.Fatalf("wrong password while locked: %s", code)
	}
}
