package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/nowplaying"
	"rainy/internal/scanner"
	"rainy/internal/store"
)

var sseKeepAlive = 25 * time.Second

const sseWriteTimeout = 30 * time.Second

const sseRetryMs = 5000

const (
	maxSSEGlobal = 128
	maxSSEPerKey = 16
)

type sseLimiter struct {
	mu     sync.Mutex
	total  int
	perKey map[string]int
}

func newSSELimiter() *sseLimiter {
	return &sseLimiter{perKey: map[string]int{}}
}

func (l *sseLimiter) acquire(key string) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total >= maxSSEGlobal || l.perKey[key] >= maxSSEPerKey {
		return nil, false
	}
	l.total++
	l.perKey[key]++
	released := false
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if released {
			return
		}
		released = true
		l.total--
		if l.perKey[key] <= 1 {
			delete(l.perKey, key)
		} else {
			l.perKey[key]--
		}
	}, true
}

func (a *API) routesEvents(r chi.Router) {
	lim := newSSELimiter()
	r.Get("/events", func(w http.ResponseWriter, r *http.Request) {
		a.eventsStream(w, r, lim)
	})
}

func writeSSE(w io.Writer, e events.Event) error {
	data, err := json.Marshal(e.Data)
	if err != nil {
		return fmt.Errorf("encoding %s event: %w", e.Type, err)
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data)
	return err
}

func (a *API) eventsStream(w http.ResponseWriter, r *http.Request, lim *sseLimiter) {
	u := userFrom(r)
	limitKey := "user:" + u.ID
	if a.demo() {
		limitKey = "ip:" + auth.ClientIP(r)
	}
	release, ok := lim.acquire(limitKey)
	if !ok {
		writeErr(w, r, newError(http.StatusTooManyRequests, CodeRateLimited, "too many open event streams"))
		return
	}
	defer release()

	token, fromCookie := auth.RequestToken(r)
	rc := http.NewResponseController(w)
	ch, unsubscribe := a.app.Bus.Subscribe()
	defer unsubscribe()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	// Each write has a deadline, so a client that stops reading cannot pin this goroutine; cleared on return,
	// or it would reach the next request on the connection.
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	flush := func() bool {
		if err := rc.Flush(); err != nil {
			slog.Debug("events: flush failed", "err", err)
			return false
		}
		return true
	}
	deadline := func() { _ = rc.SetWriteDeadline(time.Now().Add(sseWriteTimeout)) }

	baseCtx := r.Context()
	curUser := u
	curCtx := baseCtx
	revalidate := func() bool {
		if a.demo() {
			return true
		}
		var fresh *model.User
		var err error
		if token != "" {
			fresh, err = a.app.Auth.SessionUser(baseCtx, token)
			if err != nil && !fromCookie {
				fresh, err = a.app.Auth.UserByAPIKey(baseCtx, token)
			}
		} else {
			fresh, err = a.app.Store.GetUser(baseCtx, curUser.ID)
		}
		if err != nil {
			return false
		}
		curUser = fresh
		curCtx = auth.WithUser(baseCtx, fresh)
		return true
	}

	deadline()
	if _, err := fmt.Fprintf(w, "retry: %d\n: connected\n\n", sseRetryMs); err != nil {
		return
	}
	if ev, send := a.visibleEvent(curCtx, curUser, events.Event{Type: events.TypeNowPlaying, Data: a.app.NowPlaying.List()}); send {
		if err := writeSSE(w, ev); err != nil || !flush() {
			return
		}
	}

	ping := time.NewTicker(sseKeepAlive)
	defer ping.Stop()
	lastCheck := time.Now()
	for {
		select {
		case <-baseCtx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			if time.Since(lastCheck) >= 5*time.Second {
				if !revalidate() {
					return
				}
				lastCheck = time.Now()
			}
			ev, send := a.visibleEvent(curCtx, curUser, e)
			if !send {
				continue
			}
			deadline()
			if err := writeSSE(w, ev); err != nil {
				slog.Debug("events: write failed", "err", err)
				return
			}
			if !flush() {
				return
			}
		case <-ping.C:
			if !revalidate() {
				return
			}
			lastCheck = time.Now()
			deadline()
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil || !flush() {
				return
			}
		}
	}
}

func (a *API) visibleEvent(ctx context.Context, u *model.User, e events.Event) (events.Event, bool) {
	if e.Type == events.TypeScan {
		// The status holds global counts and a raw error that can name host paths.
		if u == nil || !u.IsAdmin {
			return events.Event{}, false
		}
		if a.demo() {
			if st, ok := e.Data.(scanner.Status); ok {
				st.LastError = ""
				return events.Event{Type: e.Type, Data: st}, true
			}
		}
		return e, true
	}
	entries, ok := e.Data.([]nowplaying.Entry)
	if _, restricted := store.LibraryScope(ctx); !restricted || !ok {
		return e, true
	}
	ids := make([]string, len(entries))
	for i, en := range entries {
		ids[i] = en.TrackID
	}
	visible := map[string]bool{}
	if tracks, err := a.app.Store.GetTracks(ctx, ids, ""); err == nil {
		for _, t := range tracks {
			visible[t.ID] = true
		}
	} else {
		slog.Debug("events: filtering now playing", "err", err)
	}
	out := make([]nowplaying.Entry, 0, len(entries))
	for _, en := range entries {
		if visible[en.TrackID] {
			out = append(out, en)
		}
	}
	return events.Event{Type: e.Type, Data: out}, true
}
