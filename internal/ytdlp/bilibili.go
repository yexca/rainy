package ytdlp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rainy/internal/outbound"
	"rainy/internal/util"
	"rainy/internal/util/qrsvg"
)

// Bilibili QR sign-in and cookie refresh (docs/architecture/contract.md §5.14).
//
// An administrator can sign the server in to bilibili by scanning a QR code with the
// bilibili app instead of pasting cookies. The server asks passport.bilibili.com for a
// sign-in code, polls it until the app confirms, and stores the cookies the confirmation
// sets exactly like pasted cookies (encrypted in ytdlp/cookies/bilibili.enc). The sign-in
// also carries a refresh token, stored encrypted next to them (bilibili.login.enc), with
// which the server renews the cookies before bilibili ends the session, as a browser
// does. No browser uses that sign-in, so only the server renews it.
//
// Every request here goes only to passport.bilibili.com or www.bilibili.com, follows no
// redirect, and carries the stored cookies only to those hosts. Requests start from an
// administrator's QR sign-in or, while settings.ytdlpEnabled and
// settings.ytdlpBilibiliRefresh are on, from the refresh check (at most every
// biliCheckEvery). Cookie values, the refresh token and the QR key are never logged or
// returned; the QR code itself is returned only while its sign-in is open.

const (
	biliPassportBase = "https://passport.bilibili.com"
	biliWWWBase      = "https://www.bilibili.com"
	// biliUserAgent is a desktop browser's: passport refuses unknown clients more often.
	biliUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"

	biliRequestTimeout = 20 * time.Second
	biliMaxBody        = 1 << 20
	// biliQRLifetime is how long bilibili keeps a QR sign-in open.
	biliQRLifetime = 180 * time.Second
	// biliCheckEvery spaces the refresh checks of one sign-in; biliLoopEvery is how often
	// the background loop looks whether one is due, and biliLoopFirst its first look after
	// the server starts.
	biliCheckEvery = 12 * time.Hour
	biliLoopEvery  = time.Hour
	biliLoopFirst  = 2 * time.Minute
)

// biliQRPollEvery spaces the server's polls of one QR sign-in (Service.qrPoll; tests shorten it).
const biliQRPollEvery = 2 * time.Second

// QR sign-in states.
const (
	QRWaiting  = "waiting"   // the code is shown and not scanned yet
	QRScanned  = "scanned"   // scanned; waiting for the confirmation in the app
	QRSignedIn = "signed_in" // confirmed; the cookies are stored
	QRExpired  = "expired"   // the code expired or the sign-in was canceled
	QRFailed   = "failed"    // bilibili refused or could not be reached; Error says why
)

// Refresh errors reported in CookieInfo.RefreshError.
const (
	RefreshExpired = "expired" // bilibili ended the session or refused the refresh token: sign in again
	RefreshFailed  = "failed"  // the last check could not reach bilibili or got an unexpected answer
)

// QRState is the server's bilibili QR sign-in as the web app sees it.
type QRState struct {
	State     string         `json:"state"`     // "" before the first sign-in, else one of the QR states
	Error     string         `json:"error"`     // why it failed (English), "" otherwise
	ExpiresAt int64          `json:"expiresAt"` // ms; while waiting or scanned, else 0
	QR        *qrsvg.Picture `json:"qr"`        // the code to scan, while waiting or scanned
}

// biliQR is the one QR sign-in the process runs at a time.
type biliQR struct {
	state, err string
	expiresAt  time.Time
	picture    *qrsvg.Picture
	cancel     context.CancelFunc
	generation int // counts sign-ins, so a poller only ever changes its own
}

func (q *biliQR) active() bool { return q.state == QRWaiting || q.state == QRScanned }

// biliLogin is what a QR sign-in keeps besides its cookies. It is stored encrypted and never
// returned.
type biliLogin struct {
	RefreshToken string `json:"refreshToken"`
	// PendingConfirm is the token a refresh replaced, kept until bilibili confirmed the
	// refresh (which ends the old cookies' session).
	PendingConfirm string `json:"pendingConfirm,omitempty"`
	SignedInAt     int64  `json:"signedInAt"`  // ms
	CheckedAt      int64  `json:"checkedAt"`   // ms; last refresh check
	RefreshedAt    int64  `json:"refreshedAt"` // ms; last refresh
	Error          string `json:"error"`       // RefreshExpired | RefreshFailed | ""
}

// biliLoginCookies are the account cookies a sign-in or refresh sets; other cookies are
// ignored.
var biliLoginCookies = map[string]bool{"SESSDATA": true, "bili_jct": true, "DedeUserID": true, "DedeUserID__ckMd5": true, "sid": true}

var (
	biliQRKeyPattern   = regexp.MustCompile(`^[0-9A-Za-z]{32}$`)
	biliTokenPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	biliCookieValue    = regexp.MustCompile(`^[\x21-\x3a\x3c-\x7e]{1,1000}$`) // printable, no ";"
	biliRefreshCSRF    = regexp.MustCompile(`<div id="1-name">\s*([0-9a-f]{32})\s*</div>`)
	errBiliNotSignedIn = errors.New("bilibili session ended")
)

// biliRefreshKeyPEM is the public key bilibili's web script encrypts the correspond path
// with. When bilibili replaces it, the correspond page answers 404 and refreshes fail
// (RefreshFailed) until this constant is updated.
const biliRefreshKeyPEM = `-----BEGIN PUBLIC KEY-----
MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDLgd2OAkcGVtoE3ThUREbio0Eg
Uc/prcajMKXvkCKFCWhJYJcLkcM2DKKcSeFpD/j6Boy538YXnR6VhcuUJOhH2x71
nzPjfdTcqMz7djHum0qSZA0AyCBDABUqCrfNgCiJ00Ra7GmRj+YCK1NJEuewlb40
JNrRuoEUXpabUzGB8QIDAQAB
-----END PUBLIC KEY-----`

var biliRefreshKey = func() *rsa.PublicKey {
	block, _ := pem.Decode([]byte(biliRefreshKeyPEM))
	if block == nil {
		panic("ytdlp: malformed bilibili refresh key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		panic("ytdlp: malformed bilibili refresh key")
	}
	return key.(*rsa.PublicKey)
}()

// correspondPath is "refresh_<timestamp>" encrypted with RSA-OAEP (SHA-256), in lowercase
// hex: the path of the page that renders a refresh's CSRF token.
func correspondPath(timestamp int64) (string, error) {
	sealed, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, biliRefreshKey, []byte("refresh_"+strconv.FormatInt(timestamp, 10)), nil)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sealed), nil
}

func newBiliClient() *http.Client {
	// Follow no redirect: every answer is read as it is.
	return outbound.NewClient(outbound.Options{Timeout: biliRequestTimeout})
}

// ---- requests

// biliAnswer is one passport answer: its envelope and the cookies it set.
type biliAnswer struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	set     []*http.Cookie
	body    []byte
}

// biliRequest sends one request to bilibili with the given cookies. rawURL is built here
// from a fixed base, never from input.
func (s *Service) biliRequest(ctx context.Context, method, rawURL string, form url.Values, cookies []cookieLine, accept string) (*biliAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, biliRequestTimeout)
	defer cancel()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", biliUserAgent)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("Accept", accept)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if len(cookies) > 0 {
		pairs := make([]string, 0, len(cookies))
		for _, c := range cookies {
			pairs = append(pairs, c.name+"="+c.value)
		}
		req.Header.Set("Cookie", strings.Join(pairs, "; "))
	}
	resp, err := s.biliClient.Do(req)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: cannot reach bilibili: %v", ErrUpstream, unwrapURLError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := outbound.ReadAll(resp.Body, biliMaxBody)
	if err != nil {
		return nil, fmt.Errorf("%w: reading bilibili's answer: %v", ErrUpstream, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: bilibili answered HTTP %d", ErrUpstream, resp.StatusCode)
	}
	out := &biliAnswer{set: resp.Cookies(), body: data}
	if accept == "application/json" {
		if json.Unmarshal(data, out) != nil {
			return nil, fmt.Errorf("%w: bilibili sent an unexpected answer", ErrUpstream)
		}
	}
	return out, nil
}

// biliCodeError is a passport answer with a code other than 0: errBiliNotSignedIn for -101
// (not signed in), else a biliCodedError.
func biliCodeError(a *biliAnswer) error {
	if a.Code == -101 {
		return errBiliNotSignedIn
	}
	return biliCodedError{code: a.Code}
}

// biliCodedError is a passport answer with a code other than 0 and -101. It wraps
// ErrUpstream.
type biliCodedError struct{ code int }

func (e biliCodedError) Error() string {
	if e.riskControl() {
		return fmt.Sprintf("%v: bilibili refused the request (risk control, code %d); try again later", ErrUpstream, e.code)
	}
	return fmt.Sprintf("%v: bilibili answered code %d", ErrUpstream, e.code)
}

func (biliCodedError) Unwrap() error { return ErrUpstream }

// riskControl reports a refusal that bilibili lifts by itself after a while.
func (e biliCodedError) riskControl() bool { return e.code == -352 || e.code == -412 }

// ---- QR sign-in

// BilibiliQR returns the current QR sign-in.
func (s *Service) BilibiliQR() QRState {
	s.qrMu.Lock()
	defer s.qrMu.Unlock()
	return s.qrStateLocked()
}

func (s *Service) qrStateLocked() QRState {
	q := &s.qr
	out := QRState{State: q.state, Error: q.err}
	if q.active() {
		out.ExpiresAt, out.QR = q.expiresAt.UnixMilli(), q.picture
	}
	return out
}

// StartBilibiliQR opens a QR sign-in, or returns the one still open. The server then polls
// bilibili every few seconds until the code is confirmed, expires or fails; a confirmed
// sign-in replaces the stored bilibili cookies.
func (s *Service) StartBilibiliQR(ctx context.Context) (QRState, error) {
	if s.opt.Cipher == nil {
		return QRState{}, errors.New("ytdlp: no cipher configured")
	}
	s.qrStart.Lock()
	defer s.qrStart.Unlock()
	s.qrMu.Lock()
	if s.qr.active() {
		defer s.qrMu.Unlock()
		return s.qrStateLocked(), nil
	}
	s.qrMu.Unlock()

	a, err := s.biliRequest(ctx, http.MethodGet, s.biliPassport+"/x/passport-login/web/qrcode/generate", nil, nil, "application/json")
	if err != nil {
		return QRState{}, err
	}
	if a.Code != 0 {
		return QRState{}, biliCodeError(a)
	}
	var data struct {
		URL string `json:"url"`
		Key string `json:"qrcode_key"`
	}
	if json.Unmarshal(a.Data, &data) != nil || !biliQRKeyPattern.MatchString(data.Key) || !validQRURL(data.URL) {
		return QRState{}, fmt.Errorf("%w: bilibili sent an unexpected sign-in code", ErrUpstream)
	}
	picture, err := qrsvg.Encode(data.URL)
	if err != nil {
		return QRState{}, err
	}

	s.qrMu.Lock()
	defer s.qrMu.Unlock()
	if s.qr.cancel != nil {
		s.qr.cancel()
	}
	pollCtx, cancel := context.WithTimeout(s.ctx, biliQRLifetime)
	s.qr.generation++
	s.qr.state, s.qr.err, s.qr.picture, s.qr.cancel = QRWaiting, "", picture, cancel
	s.qr.expiresAt = time.Now().Add(biliQRLifetime)
	generation := s.qr.generation
	s.wg.Add(1)
	go s.pollBilibiliQR(pollCtx, generation, data.Key, s.qrPoll)
	return s.qrStateLocked(), nil
}

// validQRURL accepts the https sign-in addresses of bilibili's passport.
func validQRURL(raw string) bool {
	if raw == "" || len(raw) > 512 {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil &&
		(u.Host == "passport.bilibili.com" || u.Host == "account.bilibili.com")
}

// CancelBilibiliQR ends the open sign-in; its code stops working here.
func (s *Service) CancelBilibiliQR() QRState {
	s.qrMu.Lock()
	generation := s.qr.generation
	s.qrMu.Unlock()
	s.finishQR(generation, QRExpired, "")
	return s.BilibiliQR()
}

// finishQR ends sign-in generation at state and drops its code; a later sign-in is left
// alone.
func (s *Service) finishQR(generation int, state, msg string) {
	s.qrMu.Lock()
	defer s.qrMu.Unlock()
	s.finishQRLocked(generation, state, msg)
}

// finishQRLocked is finishQR for callers that hold qrMu.
func (s *Service) finishQRLocked(generation int, state, msg string) {
	if generation != s.qr.generation || !s.qr.active() {
		return
	}
	s.qr.state, s.qr.err, s.qr.picture = state, msg, nil
	if s.qr.cancel != nil {
		s.qr.cancel()
		s.qr.cancel = nil
	}
}

func (s *Service) updateQR(generation int, state string) {
	s.qrMu.Lock()
	defer s.qrMu.Unlock()
	if generation == s.qr.generation && s.qr.active() {
		s.qr.state = state
	}
}

// pollBilibiliQR polls one sign-in until it ends.
func (s *Service) pollBilibiliQR(ctx context.Context, generation int, key string, every time.Duration) {
	defer s.wg.Done()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.finishQR(generation, QRExpired, "")
			return
		case <-ticker.C:
		}
		a, err := s.biliRequest(ctx, http.MethodGet,
			s.biliPassport+"/x/passport-login/web/qrcode/poll?"+url.Values{"qrcode_key": {key}}.Encode(), nil, nil, "application/json")
		if ctx.Err() != nil {
			continue
		}
		if err == nil && a.Code != 0 {
			err = biliCodeError(a)
		}
		if err != nil {
			s.finishQR(generation, QRFailed, upstreamMessage(err))
			return
		}
		var data struct {
			Code         *int   `json:"code"`
			URL          string `json:"url"`
			RefreshToken string `json:"refresh_token"`
		}
		if json.Unmarshal(a.Data, &data) != nil || data.Code == nil {
			s.finishQR(generation, QRFailed, "bilibili sent an unexpected answer")
			return
		}
		switch *data.Code {
		case 86101:
			s.updateQR(generation, QRWaiting)
			continue
		case 86090:
			s.updateQR(generation, QRScanned)
			continue
		case 86038:
			s.finishQR(generation, QRExpired, "")
			return
		case 0:
		default:
			s.finishQR(generation, QRFailed, fmt.Sprintf("bilibili refused the sign-in (code %d)", *data.Code))
			return
		}
		now := time.Now()
		kept := biliCookies(a.set, data.URL, now)
		if !hasCookie(kept, "SESSDATA") || !hasCookie(kept, "bili_jct") {
			s.finishQR(generation, QRFailed, "bilibili's confirmation carried no sign-in cookies")
			return
		}
		login := biliLogin{SignedInAt: now.UnixMilli()}
		if biliTokenPattern.MatchString(data.RefreshToken) {
			login.RefreshToken = data.RefreshToken
		}
		if err := s.storeQRSignIn(ctx, generation, kept, &login); err != nil {
			slog.Error("ytdlp: storing the bilibili sign-in", "err", err)
			s.finishQR(generation, QRFailed, "the sign-in could not be stored on the server")
		}
		return
	}
}

// storeQRSignIn stores the confirmed sign-in generation and marks it signed in, both under
// qrMu so that CancelBilibiliQR cannot come between them: a sign-in canceled, expired or
// replaced since its confirmation arrived ends as expired and stores nothing.
func (s *Service) storeQRSignIn(ctx context.Context, generation int, kept []cookieLine, login *biliLogin) error {
	s.biliMu.Lock()
	defer s.biliMu.Unlock()
	s.qrMu.Lock()
	defer s.qrMu.Unlock()
	if ctx.Err() != nil || generation != s.qr.generation || !s.qr.active() {
		s.finishQRLocked(generation, QRExpired, "")
		return nil
	}
	if err := s.storeBilibili(kept, login); err != nil {
		return err
	}
	s.finishQRLocked(generation, QRSignedIn, "")
	return nil
}

// upstreamMessage is err's message without the error kind prefix.
func upstreamMessage(err error) string {
	msg := err.Error()
	if errors.Is(err, errBiliNotSignedIn) {
		return "bilibili refused the sign-in"
	}
	return strings.TrimPrefix(msg, ErrUpstream.Error()+": ")
}

// biliCookies turns the account cookies an answer set into cookie lines. When the answer
// set none, they are read from the sign-in address, which carries the same values.
func biliCookies(set []*http.Cookie, crossDomain string, now time.Time) []cookieLine {
	var kept []cookieLine
	for _, c := range set {
		if !biliLoginCookies[c.Name] || !biliCookieValue.MatchString(c.Value) {
			continue
		}
		domain := c.Domain
		if domain == "" {
			domain = "bilibili.com"
		}
		if !domainMatches(domain, "bilibili.com") {
			continue
		}
		expires := int64(0)
		switch {
		case c.MaxAge > 0:
			expires = now.Unix() + int64(c.MaxAge)
		case !c.Expires.IsZero():
			expires = c.Expires.Unix()
		}
		kept = setCookie(kept, biliCookieLine(c.Name, c.Value, expires, c.HttpOnly))
	}
	if hasCookie(kept, "SESSDATA") {
		return kept
	}
	u, err := url.Parse(crossDomain)
	if err != nil {
		return kept
	}
	q := u.Query()
	expires, _ := strconv.ParseInt(q.Get("Expires"), 10, 64)
	if expires > 0 && expires < now.Unix() {
		expires = 0
	}
	for _, name := range []string{"SESSDATA", "bili_jct", "DedeUserID", "DedeUserID__ckMd5"} {
		// The address holds SESSDATA decoded; the cookie holds it URL-encoded.
		value := q.Get(name)
		if name == "SESSDATA" {
			value = url.QueryEscape(value)
		}
		if biliCookieValue.MatchString(value) {
			kept = setCookie(kept, biliCookieLine(name, value, expires, name == "SESSDATA"))
		}
	}
	return kept
}

func biliCookieLine(name, value string, expires int64, httpOnly bool) cookieLine {
	return cookieLine{httpOnly: httpOnly, domain: ".bilibili.com", subdomains: "TRUE", path: "/", secure: "FALSE", name: name, value: value, expires: expires}
}

// setCookie puts c into lines in place of a cookie of the same name.
func setCookie(lines []cookieLine, c cookieLine) []cookieLine {
	for i := range lines {
		if lines[i].name == c.name {
			lines[i] = c
			return lines
		}
	}
	return append(lines, c)
}

func hasCookie(lines []cookieLine, name string) bool {
	return cookieValue(lines, name) != ""
}

func cookieValue(lines []cookieLine, name string) string {
	for _, c := range lines {
		if c.name == name {
			return c.value
		}
	}
	return ""
}

// ---- stored sign-in

func (s *Service) biliLoginPath() string {
	return filepath.Join(s.opt.Dir, "cookies", SiteBilibili+".login.enc")
}

// storeBilibili stores the bilibili cookies and their sign-in record. Callers hold biliMu.
func (s *Service) storeBilibili(kept []cookieLine, login *biliLogin) error {
	cookies, record, err := s.sealBilibili(kept, login)
	if err != nil {
		return err
	}
	s.cookieMu.Lock()
	defer s.cookieMu.Unlock()
	_, err = s.writeBilibiliLocked(cookies, record)
	return err
}

// sealBilibili encrypts the bilibili cookies and their sign-in record.
func (s *Service) sealBilibili(kept []cookieLine, login *biliLogin) (cookies, record string, err error) {
	if cookies, err = s.opt.Cipher.Encrypt(formatCookies(SiteBilibili, kept)); err != nil {
		return "", "", fmt.Errorf("encrypting cookies: %w", err)
	}
	plain, err := json.Marshal(login)
	if err != nil {
		return "", "", err
	}
	if record, err = s.opt.Cipher.Encrypt(string(plain)); err != nil {
		return "", "", fmt.Errorf("encrypting the sign-in: %w", err)
	}
	return cookies, record, nil
}

// writeBilibiliLocked replaces the cookie file, then the sign-in record. cookiesSaved
// reports whether the cookie file was replaced, also when the record then could not be.
// Callers hold cookieMu.
func (s *Service) writeBilibiliLocked(cookies, record string) (cookiesSaved bool, err error) {
	p := s.cookiePath(SiteBilibili)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return false, err
	}
	if err := writePrivateFile(p, []byte(cookies)); err != nil {
		return false, fmt.Errorf("saving cookies: %w", err)
	}
	if err := writePrivateFile(s.biliLoginPath(), []byte(record)); err != nil {
		return true, fmt.Errorf("saving the sign-in: %w", err)
	}
	return true, nil
}

// saveBiliLogin rewrites the sign-in record alone. Callers hold biliMu.
func (s *Service) saveBiliLogin(login biliLogin) error {
	plain, err := json.Marshal(login)
	if err != nil {
		return err
	}
	record, err := s.opt.Cipher.Encrypt(string(plain))
	if err != nil {
		return err
	}
	s.cookieMu.Lock()
	defer s.cookieMu.Unlock()
	// Pasted cookies or a removal since the read replaced this sign-in: keep that.
	if _, err := os.Stat(s.biliLoginPath()); err != nil {
		return nil
	}
	return writePrivateFile(s.biliLoginPath(), []byte(record))
}

// removeBiliLoginLocked deletes the sign-in record. Callers hold cookieMu.
func (s *Service) removeBiliLoginLocked() error {
	if err := os.Remove(s.biliLoginPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// loadBiliLogin reads the sign-in record; ok is false when none is stored or it cannot be
// read.
func (s *Service) loadBiliLogin() (biliLogin, bool) {
	if s.opt.Cipher == nil {
		return biliLogin{}, false
	}
	s.cookieMu.Lock()
	enc, err := os.ReadFile(s.biliLoginPath())
	s.cookieMu.Unlock()
	if err != nil {
		return biliLogin{}, false
	}
	plain, err := s.opt.Cipher.Decrypt(strings.TrimSpace(string(enc)))
	if err != nil {
		return biliLogin{}, false
	}
	var login biliLogin
	if json.Unmarshal([]byte(plain), &login) != nil {
		return biliLogin{}, false
	}
	return login, true
}

// describeBiliLogin adds the QR sign-in to the bilibili cookie summary.
func (s *Service) describeBiliLogin(info *CookieInfo) {
	login, ok := s.loadBiliLogin()
	if !info.Configured {
		return
	}
	info.Via = ViaFile
	if !ok {
		return
	}
	info.Via = ViaQR
	info.Refreshable = login.RefreshToken != ""
	info.CheckedAt, info.RefreshedAt, info.RefreshError = login.CheckedAt, login.RefreshedAt, login.Error
}

// ---- refresh

// RefreshBilibili checks once whether bilibili wants the QR sign-in's cookies renewed, and
// renews them when it does. It does nothing without a stored refresh token. The outcome is
// recorded for CookieInfo; the returned error is for the log (it never quotes a secret).
func (s *Service) RefreshBilibili(ctx context.Context) error {
	s.biliMu.Lock()
	defer s.biliMu.Unlock()
	login, ok := s.loadBiliLogin()
	if !ok || login.RefreshToken == "" {
		return nil
	}
	kept, _, ok := s.loadCookies(SiteBilibili)
	if !ok {
		return nil
	}
	err := s.refreshBilibili(ctx, &login, kept)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	login.CheckedAt = util.NowMs()
	switch {
	case err == nil:
		login.Error = ""
	case errors.Is(err, errBiliNotSignedIn):
		login.Error = RefreshExpired
	default:
		login.Error = RefreshFailed
	}
	if saveErr := s.saveBiliLogin(login); saveErr != nil && err == nil {
		err = saveErr
	}
	return err
}

// refreshBilibili does the requests of one check and stores renewed cookies. Callers hold
// biliMu.
func (s *Service) refreshBilibili(ctx context.Context, login *biliLogin, kept []cookieLine) error {
	if login.PendingConfirm != "" {
		err := s.confirmBiliRefresh(ctx, kept, login.PendingConfirm)
		var refused biliCodedError
		switch {
		case err == nil, errors.Is(err, errBiliNotSignedIn):
		case errors.As(err, &refused) && !refused.riskControl():
			// bilibili answered and refuses the old token, and retrying it at every check
			// would block every later renewal. Its session then ends when bilibili ends it.
			slog.Warn("ytdlp: bilibili refused confirming the last refresh; dropping it", "err", err)
		default:
			return err
		}
		login.PendingConfirm = ""
	}
	a, err := s.biliRequest(ctx, http.MethodGet, s.biliPassport+"/x/passport-login/web/cookie/info", nil, kept, "application/json")
	if err != nil {
		return err
	}
	if a.Code != 0 {
		return biliCodeError(a)
	}
	var info struct {
		Refresh   bool  `json:"refresh"`
		Timestamp int64 `json:"timestamp"`
	}
	if json.Unmarshal(a.Data, &info) != nil {
		return fmt.Errorf("%w: bilibili sent an unexpected answer", ErrUpstream)
	}
	if !info.Refresh {
		return nil
	}
	if info.Timestamp <= 0 {
		return fmt.Errorf("%w: bilibili sent an unexpected answer", ErrUpstream)
	}
	path, err := correspondPath(info.Timestamp)
	if err != nil {
		return err
	}
	page, err := s.biliRequest(ctx, http.MethodGet, s.biliWWW+"/correspond/1/"+path, nil, kept, "text/html")
	if err != nil {
		return err
	}
	match := biliRefreshCSRF.FindSubmatch(page.body)
	if match == nil {
		return fmt.Errorf("%w: bilibili's refresh page has no token", ErrUpstream)
	}
	form := url.Values{
		"csrf": {cookieValue(kept, "bili_jct")}, "refresh_csrf": {string(match[1])},
		"source": {"main_web"}, "refresh_token": {login.RefreshToken},
	}
	a, err = s.biliRequest(ctx, http.MethodPost, s.biliPassport+"/x/passport-login/web/cookie/refresh", form, kept, "application/json")
	if err != nil {
		return err
	}
	if a.Code == 86095 { // the refresh token does not belong to these cookies
		return errBiliNotSignedIn
	}
	if a.Code != 0 {
		return biliCodeError(a)
	}
	var refreshed struct {
		RefreshToken string `json:"refresh_token"`
	}
	fresh := biliCookies(a.set, "", time.Now())
	if json.Unmarshal(a.Data, &refreshed) != nil || !biliTokenPattern.MatchString(refreshed.RefreshToken) ||
		!hasCookie(fresh, "SESSDATA") || !hasCookie(fresh, "bili_jct") {
		return fmt.Errorf("%w: bilibili's refresh carried no cookies", ErrUpstream)
	}
	next := append([]cookieLine(nil), kept...)
	for _, c := range fresh {
		next = setCookie(next, c)
	}
	renewed := *login
	renewed.RefreshToken, renewed.PendingConfirm, renewed.RefreshedAt = refreshed.RefreshToken, login.RefreshToken, util.NowMs()
	cookiesSaved, err := s.storeRefreshed(next, renewed)
	if cookiesSaved {
		// The renewed cookies are stored: the renewed record belongs to them, also when
		// writing it failed (RefreshBilibili writes it again).
		*login = renewed
	}
	if err != nil {
		// Otherwise the record keeps the token of the cookies still stored; recording the
		// renewal would confirm it at the next check and end their session.
		return err
	}
	// Ends the old cookies' session. A failure is retried at the next check.
	if err := s.confirmBiliRefresh(ctx, next, renewed.PendingConfirm); err != nil {
		slog.Warn("ytdlp: confirming the bilibili refresh; retrying at the next check", "err", err)
		return nil
	}
	login.PendingConfirm = ""
	return nil
}

// storeRefreshed stores renewed cookies and their sign-in record unless the sign-in was
// replaced or removed since the check began. The check and the writes share one cookieMu
// section, so a SetCookies or DeleteCookies that comes first wins. cookiesSaved is as in
// writeBilibiliLocked.
func (s *Service) storeRefreshed(kept []cookieLine, login biliLogin) (cookiesSaved bool, err error) {
	cookies, record, err := s.sealBilibili(kept, &login)
	if err != nil {
		return false, err
	}
	s.cookieMu.Lock()
	defer s.cookieMu.Unlock()
	if _, err := os.Stat(s.biliLoginPath()); err != nil {
		return false, errors.New("ytdlp: the bilibili sign-in was replaced during its refresh")
	}
	return s.writeBilibiliLocked(cookies, record)
}

func (s *Service) confirmBiliRefresh(ctx context.Context, kept []cookieLine, oldToken string) error {
	form := url.Values{"csrf": {cookieValue(kept, "bili_jct")}, "refresh_token": {oldToken}}
	a, err := s.biliRequest(ctx, http.MethodPost, s.biliPassport+"/x/passport-login/web/confirm/refresh", form, kept, "application/json")
	if err != nil {
		return err
	}
	if a.Code != 0 {
		return biliCodeError(a)
	}
	return nil
}

// biliRefreshDue reports whether the stored sign-in has a refresh token and was not checked
// within biliCheckEvery.
func (s *Service) biliRefreshDue(now time.Time) bool {
	login, ok := s.loadBiliLogin()
	return ok && login.RefreshToken != "" && login.Error != RefreshExpired &&
		now.Sub(time.UnixMilli(login.CheckedAt)) >= biliCheckEvery
}

// refreshLoop checks the bilibili sign-in while Options.BilibiliRefresh allows it.
func (s *Service) refreshLoop() {
	defer s.wg.Done()
	t := time.NewTimer(biliLoopFirst)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
		}
		if s.biliRefreshDue(time.Now()) && s.opt.BilibiliRefresh(s.ctx) {
			if err := s.RefreshBilibili(s.ctx); err != nil && s.ctx.Err() == nil {
				slog.Warn("ytdlp: refreshing the bilibili sign-in", "err", err)
			}
		}
		t.Reset(biliLoopEvery)
	}
}
