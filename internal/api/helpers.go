package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"rainy/internal/artwork"
	"rainy/internal/auth"
	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
	"rainy/internal/util"
)

const maxJSONBody = 1 << 20

const (
	CodeBadRequest     = "bad_request"
	CodeUnauthorized   = "unauthorized"
	CodeForbidden      = "forbidden"
	CodeNotFound       = "not_found"
	CodeConflict       = "conflict"
	CodeOutdated       = "outdated"
	CodeReadonly       = "readonly"
	CodeRateLimited    = "rate_limited"
	CodeInternal       = "internal"
	CodeNotImplemented = "not_implemented"
	CodeUnavailable    = "unavailable"
)

type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Message }

func newError(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

func badRequest(format string, args ...any) *Error {
	return newError(http.StatusBadRequest, CodeBadRequest, format, args...)
}

func forbidden(format string, args ...any) *Error {
	return newError(http.StatusForbidden, CodeForbidden, format, args...)
}

func notFound(format string, args ...any) *Error {
	return newError(http.StatusNotFound, CodeNotFound, format, args...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		slog.Error("api: encoding response", "err", err)
		writeError(w, http.StatusInternalServerError, CodeInternal, "internal server error")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func writeNoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

func writeError(w http.ResponseWriter, status int, code, msg string) {
	auth.WriteError(w, status, code, msg)
}

func errorFrom(err error) (status int, code, msg string) {
	var ae *Error
	switch {
	case err == nil:
		return http.StatusOK, "", ""
	case errors.As(err, &ae):
		return ae.Status, ae.Code, ae.Message
	case errors.Is(err, store.ErrNotFound), errors.Is(err, artwork.ErrNotFound):
		return http.StatusNotFound, CodeNotFound, "not found"
	case errors.Is(err, store.ErrConflict), errors.Is(err, scanner.ErrScanInProgress):
		// Shown as it is: the sources of conflict messages keep host paths and raw system errors out.
		return http.StatusConflict, CodeConflict, err.Error()
	case errors.Is(err, store.ErrOutdated):
		return http.StatusConflict, CodeOutdated, "something newer is stored; read it again"
	case errors.Is(err, syscall.EROFS), errors.Is(err, fs.ErrPermission):
		return http.StatusConflict, CodeReadonly,
			"the music folder is read-only or not writable by the server; mount it read-write to edit files"
	case errors.Is(err, util.ErrUnsafePath):
		return http.StatusBadRequest, CodeBadRequest, "invalid or unsafe path"
	case errors.Is(err, store.ErrInvalid), errors.Is(err, auth.ErrValidation):
		return http.StatusBadRequest, CodeBadRequest, err.Error()
	case errors.Is(err, auth.ErrInvalidCredentials):
		return http.StatusUnauthorized, CodeUnauthorized, err.Error()
	case errors.Is(err, auth.ErrRateLimited):
		return http.StatusTooManyRequests, CodeRateLimited, err.Error()
	case errors.Is(err, errors.ErrUnsupported):
		return http.StatusNotImplemented, CodeNotImplemented, err.Error()
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, CodeUnavailable, "request cancelled"
	}
	return http.StatusInternalServerError, CodeInternal, "internal server error"
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := errorFrom(err)
	if status >= 500 && !errors.Is(err, context.Canceled) {
		slog.Error("api error", "method", r.Method, "path", r.URL.Path, "status", status, "err", err)
	}
	if status == http.StatusTooManyRequests {
		setRetryAfter(w, retryAfter(err))
	}
	writeError(w, status, code, msg)
}

// checkV1Body holds a decoded body to what /api/v1 requires.
func checkV1Body(r *http.Request, dst any) error {
	if e, ok := v1Endpoint(r); ok {
		return e.checkBody(dst)
	}
	return nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONLimit(w, r, dst, maxJSONBody)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var mbe *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return checkV1Body(r, dst)
		case errors.As(err, &mbe):
			return newError(http.StatusRequestEntityTooLarge, CodeBadRequest, "request body too large (max %d bytes)", limit)
		default:
			return badRequest("invalid JSON body: %v", err)
		}
	}
	if dec.More() {
		return badRequest("invalid JSON body: unexpected data after the JSON value")
	}
	return checkV1Body(r, dst)
}

func pageParams(r *http.Request, defaultLimit, maxLimit int) (offset, limit int, sort, order string) {
	offset = max(queryInt(r, "offset", 0), 0)
	limit = queryInt(r, "limit", defaultLimit)
	if limit <= 0 {
		limit = defaultLimit
	}
	if maxLimit > 0 && limit > maxLimit {
		limit = maxLimit
	}
	q := r.URL.Query()
	sort = strings.TrimSpace(q.Get("sort"))
	switch o := strings.ToLower(strings.TrimSpace(q.Get("order"))); o {
	case "asc", "desc":
		order = o
	}
	return offset, limit, sort, order
}

func queryBool(r *http.Request, name string) bool {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get(name))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func queryInt(r *http.Request, name string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(name)))
	if err != nil {
		return def
	}
	return v
}

func queryInt64(r *http.Request, name string, def int64) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(name)), 10, 64)
	if err != nil {
		return def
	}
	return v
}

func queryList(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func userFrom(r *http.Request) *model.User { return auth.UserFrom(r.Context()) }

type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

func writePage[T any](w http.ResponseWriter, items []T, total int) {
	if items == nil {
		items = []T{}
	}
	writeJSON(w, http.StatusOK, Page[T]{Items: items, Total: total})
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
