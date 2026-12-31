package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"rainy/internal/outbound"
)

const (
	requestTimeout = 15 * time.Second
	maxResponse    = 1 << 20
)

type errKind int

const (
	kindRetry errKind = iota
	kindAuth
	kindConfig
	kindRejected
)

type Error struct {
	Service string
	Code    int
	Message string
	kind    errKind
}

func (e *Error) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("%s: %s (%d)", serviceName(e.Service), e.Message, e.Code)
	}
	return fmt.Sprintf("%s: %s", serviceName(e.Service), e.Message)
}

func (e *Error) Retryable() bool { return e.kind == kindRetry }

func kindOf(err error) errKind {
	var e *Error
	if errors.As(err, &e) {
		return e.kind
	}
	return kindRetry
}

func serviceName(service string) string {
	switch service {
	case "lastfm":
		return "Last.fm"
	case "listenbrainz":
		return "ListenBrainz"
	}
	return service
}

func newHTTPClient() *http.Client {
	return outbound.NewClient(outbound.Options{
		Timeout:   requestTimeout,
		Transport: outbound.NewTransport(outbound.TransportOptions{ResponseHeaderTimeout: requestTimeout}),
	})
}

// The transport error is dropped: it may name the request, which carries credentials.
func do(c *http.Client, req *http.Request, service string) (int, []byte, error) {
	resp, err := c.Do(req)
	if err != nil {
		msg := "the service could not be reached"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			msg = "the request timed out"
		}
		return 0, nil, &Error{Service: service, Message: msg, kind: kindRetry}
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := outbound.ReadAll(resp.Body, maxResponse)
	if errors.Is(err, outbound.ErrTooLarge) {
		return 0, nil, &Error{Service: service, Message: "the response is too large", kind: kindRetry}
	}
	if err != nil {
		return 0, nil, &Error{Service: service, Message: "reading the response failed", kind: kindRetry}
	}
	return resp.StatusCode, body, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
