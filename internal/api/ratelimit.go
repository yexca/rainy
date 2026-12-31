package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"rainy/internal/auth"
)

func rateLimited(after time.Duration, msg string) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: CodeRateLimited, Message: msg, RetryAfter: after}
}

func retryAfter(err error) time.Duration {
	var ae *Error
	var re *auth.RetryError
	switch {
	case errors.As(err, &ae):
		return ae.RetryAfter
	case errors.As(err, &re):
		return re.After
	}
	return 0
}

func setRetryAfter(w http.ResponseWriter, after time.Duration) {
	seconds := max(1, (after+time.Second-1)/time.Second)
	w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
}
