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

const (
	setupCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	setupCodeLength   = 12
	setupCodeGroup    = 4
	maxSetupCodeInput = 64

	setupMaxFailures = 5
	setupWindow      = 15 * time.Minute
	setupLockout     = 15 * time.Minute
)

var ErrSetupCodeInvalid = errors.New("the setup code is not valid")

type setupState struct {
	mu      sync.Mutex
	code    string
	hash    [32]byte
	limiter *Limiter
}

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

func (s *Service) SetupCode() string {
	s.setup.mu.Lock()
	defer s.setup.mu.Unlock()
	return s.setup.code
}

func (s *Service) CheckSetupCode(code, ip string) error {
	key := "ip:" + ip
	if !s.setup.limiter.Acquire(key) {
		return &RetryError{Err: ErrRateLimited, After: s.setup.limiter.RetryAfter(key)}
	}
	if len(code) > maxSetupCodeInput {
		code = ""
	}
	given := sha256.Sum256([]byte(normalizeSetupCode(code)))
	s.setup.mu.Lock()
	open := s.setup.code != ""
	ok := subtle.ConstantTimeCompare(given[:], s.setup.hash[:]) == 1 && open
	s.setup.mu.Unlock()
	s.setup.limiter.Finish(!ok, key)
	if !ok {
		return ErrSetupCodeInvalid
	}
	return nil
}

func (s *Service) EndSetup() {
	s.setup.mu.Lock()
	s.setup.code, s.setup.hash = "", [32]byte{}
	s.setup.mu.Unlock()
}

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
