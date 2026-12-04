package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"rainy/internal/db/dbtest"
	"rainy/internal/model"
)

// The host's recovery path when a user, possibly the only administrator, lost their
// authenticator; and reset-password revokes the app password like every password reset.
func TestUserResetCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("RAINY_DATA_DIR", dir)
	t.Setenv("RAINY_MUSIC_DIR", filepath.Join(dir, "music"))
	dbtest.SeedFile(t, filepath.Join(dir, "rainy.db"))
	ctx := context.Background()

	st, as, closeDB, err := openStore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u := &model.User{Username: "root", IsAdmin: true}
	if err := as.CreateUser(ctx, u, "s3cret!"); err != nil {
		closeDB()
		t.Fatal(err)
	}
	secret, _ := as.Crypto().Encrypt("JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP")
	app, _ := as.Crypto().Encrypt("abcd-efgh-ijkl-mnop")
	if on, err := st.EnableUserTwoFactor(ctx, u.ID, secret, 1, app); err != nil || !on {
		closeDB()
		t.Fatalf("enable = %v, %v", on, err)
	}
	closeDB()

	user := func() *model.User {
		t.Helper()
		st, _, closeDB, err := openStore(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer closeDB()
		got, err := st.GetUser(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	var out bytes.Buffer
	if err := run([]string{"user", "reset-password", "root", "n3w-secret"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	if got := user(); !got.TwoFactor || got.HasAppPassword {
		t.Fatalf("after reset-password: %+v", got)
	}
	if !strings.Contains(out.String(), "app password") {
		t.Errorf("reset-password output = %q", out.String())
	}

	if err := run([]string{"user", "reset-totp", "nobody"}, &out, &out); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown user: %v", err)
	}
	if err := run([]string{"user", "reset-totp"}, &out, &out); err == nil {
		t.Fatal("missing username accepted")
	}
	out.Reset()
	if err := run([]string{"user", "reset-totp", "root"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	if got := user(); got.TwoFactor || got.HasAppPassword {
		t.Fatalf("after reset-totp: %+v", got)
	}
	out.Reset()
	if err := run([]string{"user", "reset-totp", "root"}, &out, &out); err != nil || !strings.Contains(out.String(), "already off") {
		t.Fatalf("second reset-totp: %v, %q", err, out.String())
	}

	out.Reset()
	if err := run([]string{"help"}, &out, &out); err != nil || !strings.Contains(out.String(), "user reset-totp") {
		t.Fatalf("help: %v, %q", err, out.String())
	}
}
