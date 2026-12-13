package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"
	"sync"
	"time"
)

// First-run setup code. While no user exists, POST /api/auth/setup needs a one-time code
// that the server prints in its log and writes to its data folder at startup and never
// sends in a response, so only someone with access to the server (the operator) can create
// the first administrator. A web page that reaches the port, also through DNS rebinding
// from the operator's own browser, cannot read it.
//
// The code has 12 characters from a 32-symbol alphabet without 0, 1, I and O (60 bits),
// shown in groups of four. Wrong codes are rate limited per client IP. There is no global
// limit: guessing 60 bits is out of reach anyway, and a global lock would let anyone who
// reaches the port keep the operator from finishing setup. The code lives in memory: a
// restart prints a new one and clears the limit.
const (
	setupCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	setupCodeLength   = 12
	setupCodeGroup    = 4
	// maxSetupCodeInput bounds what is normalized and hashed.
	maxSetupCodeInput = 64

	setupMaxFailures = 5
	setupWindow      = 15 * time.Minute
	setupLockout     = 15 * time.Minute
)

// ErrSetupCodeInvalid is returned for a missing or wrong setup code, and for any code once
// setup has ended.
var ErrSetupCodeInvalid = errors.New("the setup code is not valid")

// setupState is the open first-run setup: the printed code and the hash it is checked
// against.
type setupState struct {
	mu      sync.Mutex
	code    string   // as printed; "" when there is no open setup
	hash    [32]byte // sha256 of the normalized code
	limiter *limiter
}

// BeginSetup creates a new setup code, replacing any earlier one, and returns it for the
// server log and the code file. app.New calls it at startup while no user exists.
func (s *Service) BeginSetup() (string, error) {
	raw := make([]byte, setupCodeLength)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, v := range raw {
		if i > 0 && i%setupCodeGroup == 0 {
			b.WriteByte('-')
		}
		// 256 is a multiple of 32, so every symbol is equally likely.
		b.WriteByte(setupCodeAlphabet[int(v)%len(setupCodeAlphabet)])
	}
	code := b.String()
	s.setup.mu.Lock()
	s.setup.code, s.setup.hash = code, sha256.Sum256([]byte(normalizeSetupCode(code)))
	s.setup.mu.Unlock()
	return code, nil
}

// SetupCode returns the open setup code, or "" when there is none.
func (s *Service) SetupCode() string {
	s.setup.mu.Lock()
	defer s.setup.mu.Unlock()
	return s.setup.code
}

// CheckSetupCode reports whether code is the open setup code. Case, spaces and dashes do
// not matter, and the comparison takes the same time whatever the input. It returns
// ErrRateLimited while ip is locked after too many wrong codes, and ErrSetupCodeInvalid for
// a missing or wrong code or when no setup is open. A correct code stays valid until
// EndSetup, so a setup that fails for another reason can be retried.
func (s *Service) CheckSetupCode(code, ip string) error {
	key := "ip:" + ip
	if !s.setup.limiter.acquire(key) {
		return ErrRateLimited
	}
	if len(code) > maxSetupCodeInput {
		code = ""
	}
	given := sha256.Sum256([]byte(normalizeSetupCode(code)))
	s.setup.mu.Lock()
	open := s.setup.code != ""
	ok := subtle.ConstantTimeCompare(given[:], s.setup.hash[:]) == 1 && open
	s.setup.mu.Unlock()
	s.setup.limiter.finish(!ok, key)
	if !ok {
		return ErrSetupCodeInvalid
	}
	return nil
}

// EndSetup forgets the setup code once the first administrator exists: no code is accepted
// afterwards.
func (s *Service) EndSetup() {
	s.setup.mu.Lock()
	s.setup.code, s.setup.hash = "", [32]byte{}
	s.setup.mu.Unlock()
}

// normalizeSetupCode upper-cases code and drops spaces and dashes.
func normalizeSetupCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, code)
}
