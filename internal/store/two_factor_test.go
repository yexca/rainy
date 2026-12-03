package store_test

import (
	"errors"
	"testing"

	"rainy/internal/model"
	"rainy/internal/store"
)

func TestUserTwoFactor(t *testing.T) {
	s := newStore(t)
	u := &model.User{Username: "alice", PasswordEnc: "x"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if spent, err := s.SpendTOTPStep(ctx, u.ID, 5); err != nil || spent {
		t.Fatalf("spending a step with two-factor off: %v, %v", spent, err)
	}
	if err := s.SetUserAppPassword(ctx, u.ID, "enc-app"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("app password with two-factor off: %v", err)
	}
	if err := s.SetUserTwoFactor(ctx, u.ID, "enc-secret", 10, "enc-app"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetUser(ctx, u.ID)
	if !got.TwoFactor || !got.HasAppPassword || got.TOTPSecretEnc != "enc-secret" || got.TOTPLastStep != 10 || got.AppPasswordEnc != "enc-app" {
		t.Fatalf("user = %+v", got)
	}
	for _, c := range []struct {
		step int64
		want bool
	}{{10, false}, {9, false}, {11, true}, {11, false}, {13, true}} {
		if spent, err := s.SpendTOTPStep(ctx, u.ID, c.step); err != nil || spent != c.want {
			t.Errorf("spend %d = %v, %v; want %v", c.step, spent, err, c.want)
		}
	}
	if err := s.SetUserAppPassword(ctx, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetUser(ctx, u.ID); !got.TwoFactor || got.HasAppPassword || got.TOTPLastStep != 13 {
		t.Fatalf("after removing the app password: %+v", got)
	}
	if err := s.SetUserTwoFactor(ctx, u.ID, "", 0, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetUser(ctx, u.ID); got.TwoFactor || got.TOTPLastStep != 0 {
		t.Fatalf("after turning it off: %+v", got)
	}
}
