package app

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"

	"rainy/internal/model"
)

// While no user exists, the setup code is also in the data folder, readable only by its
// owner; it disappears when setup ends, and a start with users removes a leftover copy.
func TestSetupCodeFile(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig(t, t.TempDir())
	a, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	code := a.Auth.SetupCode()
	b, err := os.ReadFile(cfg.SetupCodePath())
	if err != nil || code == "" || string(b) != code+"\n" {
		t.Fatalf("setup code file %q, %v; code %q", b, err, code)
	}
	if fi, err := os.Stat(cfg.SetupCodePath()); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("setup code file mode %v, %v", fi.Mode(), err)
	}

	if err := a.Auth.CreateUser(ctx, &model.User{Username: "root", IsAdmin: true}, "example-root"); err != nil {
		t.Fatal(err)
	}
	a.EndSetup()
	if _, err := os.Stat(cfg.SetupCodePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("setup code file after setup: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(cfg.SetupCodePath(), []byte(code+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err = New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if a.Auth.SetupCode() != "" {
		t.Fatal("setup code with a user")
	}
	if _, err := os.Stat(cfg.SetupCodePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leftover setup code file: %v", err)
	}
}
