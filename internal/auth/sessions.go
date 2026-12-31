package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"rainy/internal/model"
	"rainy/internal/store"
)

const maxDeviceNameLength = 100

var ErrInvalidDevice = fmt.Errorf("%w: device must be 1-%d characters without control characters", ErrValidation, maxDeviceNameLength)

type Device struct{ Name, UserAgent, IP string }

type SignedIn struct {
	Token     string
	ExpiresAt int64
	User      *model.User
}

func CleanDeviceName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxDeviceNameLength || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidDevice
	}
	return name, nil
}

func SessionID(tokenHash string) string {
	sum := sha256.Sum256([]byte("rainy session id\x00" + tokenHash))
	return hex.EncodeToString(sum[:16])
}

func (s *Service) Sessions(ctx context.Context, userID, currentHash string) ([]model.SessionInfo, error) {
	sessions, err := s.st.ListUserSessions(ctx, userID, s.now().UnixMilli())
	if err != nil {
		return nil, err
	}
	out := make([]model.SessionInfo, len(sessions))
	for i, sess := range sessions {
		name := sess.DeviceName
		if name == "" {
			name = browserName(sess.UserAgent)
		}
		out[i] = model.SessionInfo{
			ID: SessionID(sess.TokenHash), Name: name, IP: sess.IP, CreatedAt: sess.CreatedAt,
			LastSeenAt: sess.LastSeenAt, ExpiresAt: sess.ExpiresAt, Current: sess.TokenHash == currentHash,
		}
	}
	return out, nil
}

func (s *Service) EndSession(ctx context.Context, userID, id string) error {
	sessions, err := s.st.ListUserSessions(ctx, userID, s.now().UnixMilli())
	if err != nil {
		return err
	}
	for _, sess := range sessions {
		if SessionID(sess.TokenHash) == id {
			return s.st.DeleteSession(ctx, sess.TokenHash)
		}
	}
	return store.ErrNotFound
}

type uaName struct{ mark, name string }

// Order matters: most browsers also name the ones they descend from, and phones the desktop system.
var (
	uaBrowsers = []uaName{
		{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"},
		{"OPR/", "Opera"}, {"OPT/", "Opera"}, {"Vivaldi/", "Vivaldi"}, {"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"},
		{"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	}
	uaSystems = []uaName{
		{"iPhone", "iOS"}, {"iPad", "iPadOS"}, {"Android", "Android"}, {"Windows", "Windows"},
		{"CrOS", "ChromeOS"}, {"Macintosh", "macOS"}, {"Linux", "Linux"},
	}
)

func browserName(userAgent string) string {
	var parts []string
	for _, names := range [][]uaName{uaBrowsers, uaSystems} {
		for _, n := range names {
			if strings.Contains(userAgent, n.mark) {
				parts = append(parts, n.name)
				break
			}
		}
	}
	return strings.Join(parts, " · ")
}
