package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"rainy/internal/model"
)

const (
	totpPeriod            = 30
	totpDigits            = 6
	totpSkew              = 1
	totpSecretBytes       = 20
	TOTPIssuer            = "Rainy"
	enrollmentTTL         = 10 * time.Minute
	maxEnrollmentAttempts = 5
	appPasswordGroups     = 4
)

var (
	ErrTOTPRequired = errors.New("a two-factor code is required")
	ErrTOTPInvalid  = errors.New("the two-factor code is not valid")
	ErrNoEnrollment = errors.New("no two-factor setup is open; start again")
	ErrTwoFactorOn  = errors.New("two-factor sign-in is already on")
	ErrTwoFactorOff = errors.New("two-factor sign-in is off")
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

type Enrollment struct {
	Secret    string
	URI       string
	ExpiresAt time.Time
}

type enrollment struct {
	secret    []byte
	expiresAt time.Time
	attempts  int
}

type enrollments struct {
	mu   sync.Mutex
	open map[string]*enrollment
}

func totpURI(secret, username string) string {
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", TOTPIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	// Spaces as %20: some importers read a query's "+" literally.
	return "otpauth://totp/" + url.PathEscape(TOTPIssuer+":"+username) + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}

// RFC 4226, dynamic truncation.
func totpCode(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	code := make([]byte, totpDigits)
	for i := totpDigits - 1; i >= 0; i-- {
		code[i] = byte('0' + value%10)
		value /= 10
	}
	return string(code)
}

func totpStep(now time.Time) int64 { return now.Unix() / totpPeriod }

func normalizeCode(code string) string {
	cleaned := strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code))
	if len(cleaned) != totpDigits {
		return ""
	}
	for _, r := range cleaned {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return cleaned
}

// Checks every step, so the time taken does not tell which one matched.
func matchTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	code = normalizeCode(code)
	current := totpStep(now)
	matched, ok := int64(0), false
	for step := current - totpSkew; step <= current+totpSkew; step++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, step)), []byte(code)) == 1 && code != "" {
			matched, ok = step, true
		}
	}
	return matched, ok
}

func newAppPassword() (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz234567"
	raw := make([]byte, appPasswordGroups*4)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, c := range raw {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(alphabet[int(c)%len(alphabet)])
	}
	return b.String(), nil
}

func (s *Service) BeginTwoFactor(u *model.User) (Enrollment, error) {
	if u.TOTPSecretEnc != "" {
		return Enrollment{}, ErrTwoFactorOn
	}
	secret := make([]byte, totpSecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return Enrollment{}, err
	}
	now := s.now()
	e := &enrollment{secret: secret, expiresAt: now.Add(enrollmentTTL)}
	s.enroll.mu.Lock()
	defer s.enroll.mu.Unlock()
	for id, open := range s.enroll.open {
		if !now.Before(open.expiresAt) {
			delete(s.enroll.open, id)
		}
	}
	s.enroll.open[u.ID] = e
	encoded := totpEncoding.EncodeToString(secret)
	return Enrollment{Secret: encoded, URI: totpURI(encoded, u.Username), ExpiresAt: e.expiresAt}, nil
}

func (s *Service) CancelTwoFactor(userID string) {
	s.enroll.mu.Lock()
	defer s.enroll.mu.Unlock()
	delete(s.enroll.open, userID)
}

func (s *Service) EnableTwoFactor(ctx context.Context, u *model.User, password, code string) (string, error) {
	if u.TOTPSecretEnc != "" {
		return "", ErrTwoFactorOn
	}
	now := s.now()
	s.enroll.mu.Lock()
	e := s.enroll.open[u.ID]
	if e == nil || !now.Before(e.expiresAt) {
		delete(s.enroll.open, u.ID)
		s.enroll.mu.Unlock()
		return "", ErrNoEnrollment
	}
	step, ok := matchTOTP(e.secret, code, now)
	if !ok {
		e.attempts++
		if e.attempts >= maxEnrollmentAttempts {
			delete(s.enroll.open, u.ID)
		}
		s.enroll.mu.Unlock()
		return "", ErrTOTPInvalid
	}
	secret := e.secret
	s.enroll.mu.Unlock()
	if !s.CheckPassword(u, password) {
		return "", ErrInvalidCredentials
	}
	secretEnc, err := s.crypto.Encrypt(totpEncoding.EncodeToString(secret))
	if err != nil {
		return "", err
	}
	appPassword, err := newAppPassword()
	if err != nil {
		return "", err
	}
	appEnc, err := s.crypto.Encrypt(appPassword)
	if err != nil {
		return "", err
	}
	// u may be stale when two confirmations race: the update applies only while two-factor sign-in
	// is off, so the loser cannot replace the winner's secret and app password.
	on, err := s.st.EnableUserTwoFactor(ctx, u.ID, secretEnc, step, appEnc)
	if err != nil {
		return "", err
	}
	s.CancelTwoFactor(u.ID)
	if !on {
		return "", ErrTwoFactorOn
	}
	return appPassword, nil
}

func (s *Service) DisableTwoFactor(ctx context.Context, u *model.User, password, code string) error {
	if u.TOTPSecretEnc == "" {
		return ErrTwoFactorOff
	}
	if !s.CheckPassword(u, password) {
		return ErrInvalidCredentials
	}
	if err := s.checkCode(ctx, u, code); err != nil {
		return err
	}
	return s.st.ClearUserTwoFactor(ctx, u.ID)
}

func (s *Service) ResetTwoFactor(ctx context.Context, userID string) error {
	s.CancelTwoFactor(userID)
	if err := s.st.ClearUserTwoFactor(ctx, userID); err != nil {
		return err
	}
	s.codes.reset(userID)
	return nil
}

func (s *Service) NewAppPassword(ctx context.Context, u *model.User) (string, error) {
	if u.TOTPSecretEnc == "" {
		return "", ErrTwoFactorOff
	}
	appPassword, err := newAppPassword()
	if err != nil {
		return "", err
	}
	enc, err := s.crypto.Encrypt(appPassword)
	if err != nil {
		return "", err
	}
	return appPassword, s.st.SetUserAppPassword(ctx, u.ID, enc)
}

// Callers check the account password first: nobody without it may spend or lock the budget.
func (s *Service) checkCode(ctx context.Context, u *model.User, code string) error {
	if !s.codes.acquire(u.ID) {
		return &RetryError{Err: ErrTOTPLocked, After: s.CodeRetryAfter(u.ID)}
	}
	err := s.checkTOTP(ctx, u, code)
	s.codes.finish(u.ID, errors.Is(err, ErrTOTPInvalid), err == nil)
	return err
}

func (s *Service) CodeRetryAfter(userID string) time.Duration { return s.codes.retryAfter(userID) }

func (s *Service) checkTOTP(ctx context.Context, u *model.User, code string) error {
	plain, err := s.crypto.Decrypt(u.TOTPSecretEnc)
	if err != nil {
		return err
	}
	secret, err := totpEncoding.DecodeString(plain)
	if err != nil {
		return err
	}
	step, ok := matchTOTP(secret, code, s.now())
	if !ok || step <= u.TOTPLastStep {
		return ErrTOTPInvalid
	}
	spent, err := s.st.SpendTOTPStep(ctx, u.ID, step)
	if err != nil {
		return err
	}
	if !spent {
		return ErrTOTPInvalid
	}
	return nil
}

func (s *Service) SubsonicPassword(u *model.User) (string, error) {
	if u.TOTPSecretEnc == "" {
		return s.Password(u)
	}
	if u.AppPasswordEnc == "" {
		return "", nil
	}
	return s.crypto.Decrypt(u.AppPasswordEnc)
}

func (s *Service) CheckSubsonicPassword(u *model.User, password string) bool {
	if u == nil {
		return false
	}
	if u.TOTPSecretEnc == "" {
		return s.CheckPassword(u, password)
	}
	plain, err := s.SubsonicPassword(u)
	if err != nil || plain == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(plain), []byte(password)) == 1
}
