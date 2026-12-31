// Package auth holds passwords, sessions, API keys and two-factor sign-in: docs/architecture/contract.md §5.5.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"rainy/internal/model"
	"rainy/internal/store"
)

const CookieName = "rainy_session"

const MinPasswordLength = 4

const (
	maxFailures   = 10
	failureWindow = 10 * time.Minute
	lockoutPeriod = 5 * time.Minute
)

const sessionTouchInterval = time.Minute

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrRateLimited        = errors.New("too many failed login attempts, try again later")
	ErrValidation         = errors.New("validation failed")
	ErrInvalidUsername    = fmt.Errorf("%w: username must be 1-64 characters: letters, digits or . _ - @ +", ErrValidation)
	ErrWeakPassword       = fmt.Errorf("%w: password must be at least %d characters", ErrValidation, MinPasswordLength)
)

type Service struct {
	st       *store.Store
	crypto   *Crypto
	ttl      time.Duration
	limiter  *Limiter
	codes    *codeGuard
	now      func() time.Time
	dummyEnc string
	enroll   enrollments
	setup    setupState
}

func NewService(st *store.Store, c *Crypto, sessionTTL time.Duration) *Service {
	if sessionTTL <= 0 {
		sessionTTL = 720 * time.Hour
	}
	s := &Service{st: st, crypto: c, ttl: sessionTTL, now: time.Now, enroll: enrollments{open: map[string]*enrollment{}}}
	s.limiter = NewLimiter(maxFailures, failureWindow, lockoutPeriod, func() time.Time { return s.now() })
	s.codes = newCodeGuard(func() time.Time { return s.now() })
	s.setup.limiter = NewLimiter(setupMaxFailures, setupWindow, setupLockout, func() time.Time { return s.now() })
	s.dummyEnc, _ = c.Encrypt("rainy-dummy-password")
	return s
}

func (s *Service) Crypto() *Crypto { return s.crypto }

func (s *Service) SessionTTL() time.Duration { return s.ttl }

func ValidateUsername(username string) error {
	n := utf8.RuneCountInString(username)
	if n < 1 || n > 64 {
		return ErrInvalidUsername
	}
	for _, r := range username {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-@+", r) {
			continue
		}
		return ErrInvalidUsername
	}
	return nil
}

func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	return nil
}

func (s *Service) CreateUser(ctx context.Context, u *model.User, password string) error {
	u.Username = strings.TrimSpace(u.Username)
	if err := ValidateUsername(u.Username); err != nil {
		return err
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	enc, err := s.crypto.Encrypt(password)
	if err != nil {
		return err
	}
	u.PasswordEnc = enc
	return s.st.CreateUser(ctx, u)
}

func (s *Service) Password(u *model.User) (string, error) {
	return s.crypto.Decrypt(u.PasswordEnc)
}

func (s *Service) CheckPassword(u *model.User, password string) bool {
	if u == nil {
		return false
	}
	plain, err := s.crypto.Decrypt(u.PasswordEnc)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(plain), []byte(password)) == 1
}

func (s *Service) ChangePassword(ctx context.Context, userID, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	enc, err := s.crypto.Encrypt(password)
	if err != nil {
		return err
	}
	if err := s.st.SetUserPassword(ctx, userID, enc); err != nil {
		return err
	}
	s.codes.reset(userID)
	return nil
}

func (s *Service) Login(ctx context.Context, username, password, userAgent, ip string) (string, *model.User, error) {
	return s.LoginWithCode(ctx, username, password, "", userAgent, ip)
}

func (s *Service) LoginWithCode(ctx context.Context, username, password, code, userAgent, ip string) (string, *model.User, error) {
	in, err := s.SignIn(ctx, username, password, code, Device{UserAgent: userAgent, IP: ip})
	return in.Token, in.User, err
}

func (s *Service) SignIn(ctx context.Context, username, password, code string, device Device) (SignedIn, error) {
	username = strings.TrimSpace(username)
	ipKey := "ip:" + device.IP
	userKey := ""
	if len(username) <= 128 {
		userKey = "user:" + strings.ToLower(username)
	}
	if !s.limiter.Acquire(ipKey, userKey) {
		return SignedIn{}, &RetryError{Err: ErrRateLimited, After: s.limiter.RetryAfter(ipKey, userKey)}
	}
	if userKey == "" {
		s.CheckPassword(&model.User{PasswordEnc: s.dummyEnc}, password)
		s.limiter.Finish(true, ipKey)
		return SignedIn{}, ErrInvalidCredentials
	}
	u, err := s.st.GetUserByUsername(ctx, username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.limiter.Finish(false, ipKey, userKey)
		return SignedIn{}, err
	}
	if u == nil {
		// Takes the time of a real check, so the timing does not reveal unknown usernames.
		s.CheckPassword(&model.User{PasswordEnc: s.dummyEnc}, password)
	}
	if u == nil || !s.CheckPassword(u, password) {
		s.limiter.Finish(true, ipKey, userKey)
		return SignedIn{}, ErrInvalidCredentials
	}
	if u.TOTPSecretEnc != "" {
		if strings.TrimSpace(code) == "" {
			s.limiter.Finish(false, ipKey, userKey)
			return SignedIn{}, ErrTOTPRequired
		}
		if err := s.checkCode(ctx, u, code); err != nil {
			failed := errors.Is(err, ErrTOTPInvalid)
			s.limiter.Finish(failed, ipKey, userKey)
			return SignedIn{}, err
		}
	}
	s.limiter.Finish(false, ipKey, userKey)
	// Never ipKey: signing in to an account of one's own would clear the address's failures
	// between guesses at other accounts.
	s.limiter.Reset(userKey)

	in, err := s.createSession(ctx, u.ID, device)
	if err != nil {
		return SignedIn{}, err
	}
	if err := s.st.TouchUserLogin(ctx, u.ID); err != nil {
		return SignedIn{}, err
	}
	_ = s.st.PurgeExpiredSessions(ctx)
	if fresh, err := s.st.GetUser(ctx, u.ID); err == nil {
		u = fresh
	}
	in.User = u
	return in, nil
}

func (s *Service) CreateSession(ctx context.Context, userID, userAgent, ip string) (string, error) {
	in, err := s.createSession(ctx, userID, Device{UserAgent: userAgent, IP: ip})
	return in.Token, err
}

func (s *Service) createSession(ctx context.Context, userID string, device Device) (SignedIn, error) {
	token := NewToken()
	now := s.now()
	expiresAt := now.Add(s.ttl).UnixMilli()
	if len(device.UserAgent) > 512 {
		device.UserAgent = device.UserAgent[:512]
	}
	err := s.st.CreateSession(ctx, &model.Session{
		TokenHash: HashToken(token), UserID: userID, UserAgent: device.UserAgent, DeviceName: device.Name, IP: device.IP,
		CreatedAt: now.UnixMilli(), LastSeenAt: now.UnixMilli(), ExpiresAt: expiresAt,
	})
	if err != nil {
		return SignedIn{}, err
	}
	return SignedIn{Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.st.DeleteSession(ctx, HashToken(token))
}

func (s *Service) SessionUser(ctx context.Context, token string) (*model.User, error) {
	u, _, err := s.sessionUser(ctx, token)
	return u, err
}

func (s *Service) sessionUser(ctx context.Context, token string) (*model.User, bool, error) {
	if token == "" {
		return nil, false, ErrInvalidCredentials
	}
	hash := HashToken(token)
	sess, err := s.st.GetSession(ctx, hash)
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, ErrInvalidCredentials
	}
	if err != nil {
		return nil, false, err
	}
	now := s.now()
	if now.UnixMilli() >= sess.ExpiresAt {
		_ = s.st.DeleteSession(ctx, hash)
		return nil, false, ErrInvalidCredentials
	}
	u, err := s.st.GetUser(ctx, sess.UserID)
	if errors.Is(err, store.ErrNotFound) {
		_ = s.st.DeleteSession(ctx, hash)
		return nil, false, ErrInvalidCredentials
	}
	if err != nil {
		return nil, false, err
	}
	touched := false
	if now.Sub(time.UnixMilli(sess.LastSeenAt)) >= sessionTouchInterval {
		if err := s.st.TouchSessionAt(ctx, hash, now.UnixMilli(), now.Add(s.ttl).UnixMilli()); err == nil {
			touched = true
			_ = s.st.TouchUserSeen(ctx, u.ID)
		}
	}
	return u, touched, nil
}

func (s *Service) GenerateAPIKey(ctx context.Context, userID string) (string, error) {
	key := NewToken()
	hash := HashToken(key)
	if err := s.st.SetUserAPIKeyHash(ctx, userID, &hash); err != nil {
		return "", err
	}
	return key, nil
}

func (s *Service) RevokeAPIKey(ctx context.Context, userID string) error {
	return s.st.SetUserAPIKeyHash(ctx, userID, nil)
}

func (s *Service) UserByAPIKey(ctx context.Context, key string) (*model.User, error) {
	if key == "" {
		return nil, ErrInvalidCredentials
	}
	u, err := s.st.GetUserByAPIKeyHash(ctx, HashToken(key))
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrInvalidCredentials
	}
	return u, err
}
