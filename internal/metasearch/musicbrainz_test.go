package metasearch

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	mbGroupID  = "00000000-0000-4000-8000-000000000001"
	mbAliasID  = "00000000-0000-4000-8000-000000000002"
	mbPersonID = "00000000-0000-4000-8000-000000000003"
	mbOtherID  = "00000000-0000-4000-8000-000000000004"
	mbMemberA  = "00000000-0000-4000-8000-00000000000a"
	mbMemberB  = "00000000-0000-4000-8000-00000000000b"
	mbMemberC  = "00000000-0000-4000-8000-00000000000c"
)

func fastMusicBrainz(t *testing.T) {
	t.Helper()
	old := mbInterval
	mbInterval = 0
	t.Cleanup(func() { mbInterval = old })
}

// mbHandler answers the search with a person, a group, a group known by an alias, another
// name and a bad id, and the lookups with the group's relations.
func mbHandler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "Rainy/") || !strings.Contains(ua, "github.com/yexca/rainy") {
			t.Errorf("User-Agent %q", ua)
		}
		switch r.URL.Path {
		case "/ws/2/artist":
			if q := r.URL.Query().Get("query"); strings.Contains(q, "Example \\\"Band") && q != `artist:"Example \"Band\"" OR alias:"Example \"Band\""` {
				t.Errorf("query %q", q)
			}
			_, _ = w.Write([]byte(`{"artists":[
				{"id":"` + mbPersonID + `","type":"Person","name":"Example \"Band\""},
				{"id":"` + mbGroupID + `","type":"Group","name":"example &quot;band&quot;"},
				{"id":"` + mbOtherID + `","type":"Group","name":"Example Band Tribute"},
				{"id":"not-an-id","type":"Group","name":"Example \"Band\""},
				{"id":"` + mbAliasID + `","type":"Group","name":"Other Spelling","aliases":[{"name":"Example \"Band\""}]}]}`))
		case "/ws/2/artist/" + mbGroupID, "/ws/2/artist/" + mbAliasID:
			if r.URL.Query().Get("inc") != "aliases artist-rels" {
				t.Errorf("lookup query %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"id":"` + mbGroupID + `","name":"Example \"Band\"","type":"Group","country":"XW","relations":[
				{"type":"member of band","direction":"backward","target-type":"artist","ended":true,"artist":{"id":"` + mbMemberA + `","name":"Former Member"}},
				{"type":"member of band","direction":"backward","target-type":"artist","ended":false,"artist":{"id":"` + mbMemberB + `","name":"Member  B"}},
				{"type":"member of band","direction":"backward","target-type":"artist","ended":true,"artist":{"id":"` + mbMemberC + `","name":"Rejoined"}},
				{"type":"member of band","direction":"backward","target-type":"artist","ended":false,"artist":{"id":"` + mbMemberC + `","name":"Rejoined"}},
				{"type":"member of band","direction":"forward","target-type":"artist","artist":{"id":"` + mbOtherID + `","name":"Supergroup"}},
				{"type":"collaboration","direction":"backward","target-type":"artist","artist":{"id":"` + mbOtherID + `","name":"Guest"}},
				{"type":"member of band","direction":"backward","target-type":"artist","artist":{"id":"bad","name":"Bad Id"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}
}

// A name search keeps the groups named so (or aliased so) and lists their members, current
// first; a valid MusicBrainz id skips the search.
func TestGroupMembers(t *testing.T) {
	fastMusicBrainz(t)
	s, web := newFake(map[string]http.HandlerFunc{mbHost: mbHandler(t)})

	got, err := s.GroupMembers(context.Background(), ` Example  "Band" `, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].MBID != mbGroupID || got[1].MBID != mbAliasID || got[0].Country != "XW" || got[0].Type != "Group" {
		t.Fatalf("candidates %+v", got)
	}
	var names []string
	for _, m := range got[0].Members {
		name := m.Name
		if m.Former {
			name += " (former)"
		}
		names = append(names, name)
	}
	if strings.Join(names, ", ") != "Member B, Rejoined, Former Member (former)" {
		t.Fatalf("members %q", names)
	}
	if len(web.requests) != 3 {
		t.Fatalf("%d requests", len(web.requests))
	}

	web.requests = nil
	if got, err = s.GroupMembers(context.Background(), `example "band"`, strings.ToUpper(mbGroupID)); err != nil || len(got) != 1 || len(web.requests) != 1 {
		t.Fatalf("by id: %+v, %v, %d requests", got, err, len(web.requests))
	}
	// An id whose artist is named otherwise (another artist of a multi-artist track) is not
	// trusted: the name is searched instead.
	web.requests = nil
	if got, err = s.GroupMembers(context.Background(), "Other Artist", mbGroupID); err != nil || len(got) != 0 || len(web.requests) != 2 ||
		web.requests[1].URL.Path != "/ws/2/artist" {
		t.Fatalf("mismatched id: %+v, %v, %d requests", got, err, len(web.requests))
	}
	// An id MusicBrainz does not know (a stale or mistagged one) falls back to the search too.
	web.requests = nil
	if got, err = s.GroupMembers(context.Background(), `Example "Band"`, "00000000-0000-4000-8000-0000000000ff"); err != nil || len(got) != 2 ||
		got[0].MBID != mbGroupID || len(web.requests) != 4 || web.requests[1].URL.Path != "/ws/2/artist" {
		t.Fatalf("unknown id: %+v, %v, %d requests", got, err, len(web.requests))
	}
	web.requests = nil
	if got, err = s.GroupMembers(context.Background(), "Nobody", "a; b"); err == nil && len(got) != 0 {
		t.Fatalf("no match: %+v", got)
	}
	if len(web.requests) != 1 || web.requests[0].URL.Path != "/ws/2/artist" {
		t.Fatalf("an invalid id should search: %d requests", len(web.requests))
	}

	for _, name := range []string{"  ", strings.Repeat("x", MaxQueryLength+1)} {
		if _, err := s.GroupMembers(context.Background(), name, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("name %q: %v", name, err)
		}
	}
}

// A search result MusicBrainz cannot look up is left out; the other candidates stay.
func TestGroupMembersSkipsMissingCandidate(t *testing.T) {
	fastMusicBrainz(t)
	next := mbHandler(t)
	s, web := newFake(map[string]http.HandlerFunc{mbHost: func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/artist/"+mbAliasID {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	}})
	got, err := s.GroupMembers(context.Background(), `Example "Band"`, "")
	if err != nil || len(got) != 1 || got[0].MBID != mbGroupID || len(web.requests) != 3 {
		t.Fatalf("got %+v, %v, %d requests", got, err, len(web.requests))
	}
}

// busyThen answers the first n requests with status and Retry-After (none when ""), then
// hands over to next.
func busyThen(n, status int, retry string, next http.HandlerFunc) http.HandlerFunc {
	seen := 0
	return func(w http.ResponseWriter, r *http.Request) {
		if seen++; seen <= n {
			if retry != "" {
				w.Header().Set("Retry-After", retry)
			}
			w.WriteHeader(status)
			return
		}
		next(w, r)
	}
}

// When MusicBrainz is busy (503 or 429) a request is tried again after Retry-After, at most
// mbRetries times and never for a wait longer than mbMaxRetryWait; other failures are not.
func TestGroupMembersRetriesWhenBusy(t *testing.T) {
	fastMusicBrainz(t)
	for _, tc := range []struct {
		name          string
		handler       http.HandlerFunc
		ok            bool
		requests      int
		errorContains string
	}{
		{"busy twice", busyThen(2, http.StatusServiceUnavailable, "0", mbHandler(t)), true, 2 + 3, ""},
		{"rate limited", busyThen(1, http.StatusTooManyRequests, "0", mbHandler(t)), true, 1 + 3, ""},
		{"busy without Retry-After", busyThen(1, http.StatusServiceUnavailable, "", mbHandler(t)), true, 1 + 3, ""},
		{"always busy", busyThen(99, http.StatusServiceUnavailable, "0", nil), false, 1 + mbRetries, "musicbrainz.org answered 503"},
		{"long Retry-After", busyThen(99, http.StatusServiceUnavailable, "60", nil), false, 1, "musicbrainz.org answered 503"},
		{"server error", busyThen(99, http.StatusInternalServerError, "0", nil), false, 1, "musicbrainz.org answered 500"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, web := newFake(map[string]http.HandlerFunc{mbHost: tc.handler})
			got, err := s.GroupMembers(context.Background(), `Example "Band"`, "")
			if tc.ok {
				if err != nil || len(got) != 2 {
					t.Fatalf("got %+v, %v", got, err)
				}
			} else if !errors.Is(err, ErrUpstream) || !strings.Contains(err.Error(), tc.errorContains) {
				t.Fatalf("err = %v", err)
			}
			if len(web.requests) != tc.requests {
				t.Fatalf("%d requests, want %d", len(web.requests), tc.requests)
			}
		})
	}
}

func TestRetryAfter(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"1": time.Second, " 3 ": 3 * time.Second, "0": 0, "": -1, "-1": -1, "soon": -1,
		"Wed, 21 Oct 2026 07:28:00 GMT": -1, "999999999999": 86400 * time.Second,
	} {
		if got := retryAfter(in); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}

// Requests are spaced mbInterval apart, and a cancelled wait returns.
func TestMusicBrainzLimiter(t *testing.T) {
	old := mbInterval
	mbInterval = 60 * time.Millisecond
	t.Cleanup(func() { mbInterval = old })
	var l mbLimiter
	start := time.Now()
	for range 2 {
		if err := l.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Fatalf("two requests within %v", d)
	}
	// A Retry-After longer than the interval holds back the next request, whoever sends it.
	l.delay(150 * time.Millisecond)
	start = time.Now()
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 120*time.Millisecond {
		t.Fatalf("delayed request after %v", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait: %v", err)
	}

	// A caller is not held up by another caller's wait: it returns as soon as its context ends.
	l.delay(200 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = l.wait(context.Background())
	}()
	time.Sleep(10 * time.Millisecond)
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start = time.Now()
	if err := l.wait(ctx); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 150*time.Millisecond {
		t.Fatalf("wait behind another caller: %v after %v", err, time.Since(start))
	}
	<-done
}

// A Retry-After too long to wait for holds back every later lookup, which fails without a
// request until the wait is over.
func TestGroupMembersHonoursLongRetryAfter(t *testing.T) {
	fastMusicBrainz(t)
	s, web := newFake(map[string]http.HandlerFunc{mbHost: busyThen(1, http.StatusServiceUnavailable, "60", mbHandler(t))})
	if _, err := s.GroupMembers(context.Background(), `Example "Band"`, ""); !errors.Is(err, ErrUpstream) {
		t.Fatalf("first lookup: %v", err)
	}
	if _, err := s.GroupMembers(context.Background(), `Example "Band"`, ""); !errors.Is(err, ErrUpstream) ||
		!strings.Contains(err.Error(), "musicbrainz.org is busy") || len(web.requests) != 1 {
		t.Fatalf("second lookup: %v, %d requests", err, len(web.requests))
	}
}

// The lookup shares the catalogue client's limits: a redirect to another host is refused, an
// oversized answer fails, a cancelled request stops, and errors do not repeat the name.
func TestGroupMembersRequestLimits(t *testing.T) {
	fastMusicBrainz(t)
	s, web := newFake(map[string]http.HandlerFunc{
		mbHost: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://example.com/ws/2/artist", http.StatusFound)
		},
		"example.com": text(`{"artists":[]}`),
	})
	if _, err := s.GroupMembers(context.Background(), "Example Band", ""); !errors.Is(err, ErrUpstream) {
		t.Fatalf("redirect: %v", err)
	}
	for _, r := range web.requests {
		if r.URL.Host == "example.com" {
			t.Fatal("redirect was followed to example.com")
		}
	}

	s, _ = newFake(map[string]http.HandlerFunc{mbHost: text(strings.Repeat(" ", maxJSONSize+1))})
	if _, err := s.GroupMembers(context.Background(), "Example Band", ""); !errors.Is(err, ErrUpstream) {
		t.Fatalf("oversized: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.GroupMembers(ctx, "Example Band", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}

	s = New(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})})
	if _, err := s.GroupMembers(context.Background(), "Secret Name", ""); !errors.Is(err, ErrUpstream) || strings.Contains(err.Error(), "Secret") {
		t.Fatalf("err = %v", err)
	}
}
