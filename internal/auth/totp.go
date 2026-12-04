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

// Two-factor sign-in (docs/architecture/contract.md §5.5). A user can add an RFC 6238 TOTP
// code to their web sign-in, with the parameters every authenticator app supports by
// default: HMAC-SHA1, six digits, a 30-second step, and one step of clock skew either way.
// A code works once: the step of every accepted code is recorded, and a code of that step
// or an earlier one is refused.
//
// Subsonic clients cannot send a code, so while two-factor sign-in is on Subsonic refuses
// the account password and takes an app password instead: a random password the server
// generates, stores encrypted like the account password (token authentication needs the
// plain text) and shows once. A leaked account password therefore never bypasses the code.

const (
	totpPeriod      = 30
	totpDigits      = 6
	totpSkew        = 1
	totpSecretBytes = 20 // 160 bits, as RFC 4226 recommends
	// TOTPIssuer names the server in authenticator apps.
	TOTPIssuer = "Rainy"
	// enrollmentTTL is how long a started setup waits for its confirming code.
	enrollmentTTL = 10 * time.Minute
	// maxEnrollmentAttempts wrong codes end a setup.
	maxEnrollmentAttempts = 5
	// appPasswordGroups of four characters make an app password (80 bits).
	appPasswordGroups = 4
)

var (
	// ErrTOTPRequired is returned by Login for a correct password of a user with two-factor
	// sign-in on when no code was sent.
	ErrTOTPRequired = errors.New("a two-factor code is required")
	// ErrTOTPInvalid is a wrong, expired or already used code.
	ErrTOTPInvalid = errors.New("the two-factor code is not valid")
	// ErrNoEnrollment is returned when no two-factor setup is open (or it expired).
	ErrNoEnrollment = errors.New("no two-factor setup is open; start again")
	// ErrTwoFactorOn is returned when a setup starts while two-factor sign-in is on.
	ErrTwoFactorOn = errors.New("two-factor sign-in is already on")
	// ErrTwoFactorOff is returned for an operation that needs two-factor sign-in on.
	ErrTwoFactorOff = errors.New("two-factor sign-in is off")
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Enrollment is an open two-factor setup: the new secret in base32 and its otpauth://
// address for authenticator apps.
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

// enrollments are the open setups, by user ID, held in memory only.
type enrollments struct {
	mu   sync.Mutex
	open map[string]*enrollment
}

// totpURI is the otpauth:// address of secret for username.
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

// totpCode is the code of one time step (RFC 4226 dynamic truncation).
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

// normalizeCode keeps a code of exactly six digits, allowing the space or hyphen some apps
// show in its middle; anything else is "".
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

// matchTOTP returns the step whose code equals code within the skew window, checking every
// step so the time taken does not depend on which one matched.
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

// newAppPassword returns a random app password: four groups of four lowercase letters and
// digits, such as "abcd-efgh-2345-mnop".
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

// BeginTwoFactor opens a setup for u with a new secret, replacing any open one. It expires
// after ten minutes.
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

// CancelTwoFactor ends the open setup of a user.
func (s *Service) CancelTwoFactor(userID string) {
	s.enroll.mu.Lock()
	defer s.enroll.mu.Unlock()
	delete(s.enroll.open, userID)
}

// EnableTwoFactor turns two-factor sign-in on with the open setup's secret. code must be a
// code of that secret (ErrTOTPInvalid; five wrong codes end the setup) and password the
// account password (ErrInvalidCredentials). It returns the app password for Subsonic
// clients, which is shown once.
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
	// The confirming code's step is spent, so the same code cannot sign in. The update only
	// applies while two-factor sign-in is still off: u may be stale when two confirmations
	// race, and the loser must not replace the winner's secret and app password.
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

// DisableTwoFactor turns two-factor sign-in off after checking the account password
// (ErrInvalidCredentials) and a current code (ErrTOTPInvalid, counted against the
// wrong-code budget like sign-in; ErrTOTPLocked once spent). The app password goes too.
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

// ResetTwoFactor turns a user's two-factor sign-in off without a code and removes the app
// password. It is the recovery for a lost authenticator, by an administrator for another
// user or by `rainy user reset-totp` on the host.
func (s *Service) ResetTwoFactor(ctx context.Context, userID string) error {
	s.CancelTwoFactor(userID)
	if err := s.st.ClearUserTwoFactor(ctx, userID); err != nil {
		return err
	}
	s.codes.reset(userID)
	return nil
}

// NewAppPassword replaces the app password of a user with two-factor sign-in on and
// returns it; the old one stops working at once.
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

// checkCode is checkTOTP within u's wrong-code budget: ErrTOTPLocked while it is spent, a
// wrong code counts against it and a correct one clears it. Callers check the account
// password first.
func (s *Service) checkCode(ctx context.Context, u *model.User, code string) error {
	if !s.codes.acquire(u.ID) {
		return ErrTOTPLocked
	}
	err := s.checkTOTP(ctx, u, code)
	s.codes.finish(u.ID, errors.Is(err, ErrTOTPInvalid), err == nil)
	return err
}

// checkTOTP checks code against u's secret and spends its step. A code of a step already
// spent is ErrTOTPInvalid.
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

// SubsonicPassword returns the password Subsonic token authentication checks for u: the
// app password while two-factor sign-in is on ("" when there is none, which matches no
// token), else the account password.
func (s *Service) SubsonicPassword(u *model.User) (string, error) {
	if u.TOTPSecretEnc == "" {
		return s.Password(u)
	}
	if u.AppPasswordEnc == "" {
		return "", nil
	}
	return s.crypto.Decrypt(u.AppPasswordEnc)
}

// CheckSubsonicPassword reports whether password is u's Subsonic password (see
// SubsonicPassword), in constant time.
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
