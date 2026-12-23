package auth

import (
	"errors"
	"testing"
)

// Wrong setup codes lock one address for setupLockout; right codes never count, since setup
// can fail for another reason and is then tried again.
func TestSetupCodeLimit(t *testing.T) {
	s, _, clk := newService(t)
	code, err := s.BeginSetup()
	if err != nil {
		t.Fatal(err)
	}
	const ip = "192.0.2.1"
	for i := range 2 * setupMaxFailures {
		if err := s.CheckSetupCode(code, ip); err != nil {
			t.Fatalf("right code, attempt %d: %v", i+1, err)
		}
	}
	for i := range setupMaxFailures {
		if err := s.CheckSetupCode("wrong", ip); !errors.Is(err, ErrSetupCodeInvalid) {
			t.Fatalf("wrong code, attempt %d: %v", i+1, err)
		}
	}
	if err := s.CheckSetupCode(code, ip); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("right code while locked: %v", err)
	}
	if err := s.CheckSetupCode(code, "192.0.2.2"); err != nil {
		t.Fatalf("another address was locked: %v", err)
	}
	clk.add(setupLockout)
	if err := s.CheckSetupCode(code, ip); err != nil {
		t.Fatalf("right code after the lock: %v", err)
	}
}
