package metasearch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"rainy/internal/buildinfo"
)

// MusicBrainz group members (docs/architecture/contract.md §5.13): the members of a group as
// MusicBrainz records them ("member of band" relations), to prefill the members a manager
// lists for a group. Nothing is saved here; the manager edits and saves the list.
//
// MusicBrainz asks clients for an identifying User-Agent and at most one request a second
// (https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting), so every request carries
// mbUserAgent, waits its turn in mbLimiter, and is retried briefly when MusicBrainz is busy.

const (
	mbArtistURL   = "https://musicbrainz.org/ws/2/artist"
	mbHost        = "musicbrainz.org"
	mbSearchLimit = 10
	// MaxGroupCandidates bounds the groups GroupMembers looks up after a name search.
	MaxGroupCandidates = 3
)

// mbInterval is the minimum time between two MusicBrainz requests (tests shorten it).
var mbInterval = time.Second

// mbRetries is how many times a request MusicBrainz was too busy for is tried again, and
// mbMaxRetryWait the longest Retry-After worth waiting for while a manager waits.
const (
	mbRetries      = 2
	mbMaxRetryWait = 5 * time.Second
)

var mbidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// GroupMember is one member of a GroupCandidate.
type GroupMember struct {
	MBID   string `json:"mbid"`
	Name   string `json:"name"`
	Former bool   `json:"former"` // every membership MusicBrainz records has ended
}

// GroupCandidate is a MusicBrainz artist that may be the group, with its members: current
// members first, each in MusicBrainz's order. Members is never nil.
type GroupCandidate struct {
	MBID           string        `json:"mbid"`
	Name           string        `json:"name"`
	Type           string        `json:"type"` // "Group", "Orchestra", "Choir", … or ""
	Disambiguation string        `json:"disambiguation"`
	Country        string        `json:"country"`
	Members        []GroupMember `json:"members"`
}

// mbLimiter spaces MusicBrainz requests mbInterval apart across all callers, and holds them
// all back while MusicBrainz has asked clients to wait (delay).
type mbLimiter struct {
	mu       sync.Mutex
	next     time.Time     // when the next turn starts
	interval time.Duration // spacing set by SetMusicBrainzInterval
	custom   bool          // interval replaces mbInterval
}

// wait takes the next turn and waits for it without holding the lock, so a cancelled caller
// returns at once. A turn more than mbMaxRetryWait away fails at once with ErrUpstream.
func (l *mbLimiter) wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	now := time.Now()
	at := l.next
	if at.Before(now) {
		at = now
	}
	d := at.Sub(now)
	if d > mbMaxRetryWait {
		l.mu.Unlock()
		return fmt.Errorf("%w: %s is busy, try again in %s", ErrUpstream, mbHost, d.Round(time.Second))
	}
	gap := mbInterval
	if l.custom {
		gap = l.interval
	}
	l.next = at.Add(gap)
	l.mu.Unlock()
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// SetMusicBrainzInterval sets the minimum time between this service's MusicBrainz requests
// (one second by default). Tests of other packages use it to skip the wait.
func (s *Service) SetMusicBrainzInterval(d time.Duration) {
	s.mb.mu.Lock()
	defer s.mb.mu.Unlock()
	s.mb.interval, s.mb.custom = d, true
}

// delay makes the next request wait at least d from now, whoever sends it.
func (l *mbLimiter) delay(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := time.Now().Add(d); t.After(l.next) {
		l.next = t
	}
}

func mbUserAgent() string {
	return "Rainy/" + buildinfo.Version + " ( https://github.com/yexca/rainy )"
}

// GroupMembers finds the group called name on MusicBrainz and returns it with its members.
// A valid mbid (the artist's MUSICBRAINZ_ARTISTID) is looked up first and kept when its name
// or an alias equals name (case-insensitive; a multi-artist track may have tagged another
// artist's id); otherwise, or when MusicBrainz does not know the id (a stale or mistagged
// one), a name search keeps up to MaxGroupCandidates non-person artists named so or aliased
// so, leaving out any that MusicBrainz cannot look up. An empty slice means no match.
func (s *Service) GroupMembers(ctx context.Context, name, mbid string) ([]GroupCandidate, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return nil, fmt.Errorf("%w: empty artist name", ErrInvalid)
	}
	if utf8.RuneCountInString(name) > MaxQueryLength {
		return nil, fmt.Errorf("%w: the artist name is longer than %d characters", ErrInvalid, MaxQueryLength)
	}
	if mbid = strings.ToLower(strings.TrimSpace(mbid)); mbidPattern.MatchString(mbid) {
		c, names, err := s.mbGroup(ctx, mbid)
		switch {
		case errors.Is(err, ErrNotFound):
			// Searched by name below.
		case err != nil:
			return nil, err
		case namedSo(names, name):
			return []GroupCandidate{*c}, nil
		}
	}
	ids, err := s.mbSearch(ctx, name)
	if err != nil {
		return nil, err
	}
	out := []GroupCandidate{}
	for _, id := range ids {
		c, _, err := s.mbGroup(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, nil
}

// namedSo reports whether one of names equals name, case-insensitively.
func namedSo(names []string, name string) bool {
	for _, n := range names {
		if strings.EqualFold(CleanText(n), name) {
			return true
		}
	}
	return false
}

// mbSearch returns the ids of the artists that may be the group called name.
func (s *Service) mbSearch(ctx context.Context, name string) ([]string, error) {
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
	q := url.Values{"query": {"artist:" + quoted + " OR alias:" + quoted}, "limit": {fmt.Sprint(mbSearchLimit)}, "fmt": {"json"}}
	data, err := s.mbGet(ctx, mbArtistURL+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var body struct {
		Artists []struct {
			ID      string `json:"id"`
			Type    string `json:"type"`
			Name    string `json:"name"`
			Aliases []struct {
				Name string `json:"name"`
			} `json:"aliases"`
		} `json:"artists"`
	}
	if err := decode(data, mbHost, &body); err != nil {
		return nil, err
	}
	ids := []string{}
	for _, a := range body.Artists {
		if !mbidPattern.MatchString(a.ID) || a.Type == "Person" || a.Type == "Character" {
			continue
		}
		names := []string{a.Name}
		for _, al := range a.Aliases {
			names = append(names, al.Name)
		}
		if namedSo(names, name) && !contains(ids, a.ID) {
			ids = append(ids, a.ID)
			if len(ids) == MaxGroupCandidates {
				break
			}
		}
	}
	return ids, nil
}

// mbGroup looks up one artist with its relations and aliases and keeps its members; names
// are the artist's name and aliases.
func (s *Service) mbGroup(ctx context.Context, id string) (c *GroupCandidate, names []string, err error) {
	// "aliases artist-rels" encodes as MusicBrainz's documented "aliases+artist-rels".
	data, err := s.mbGet(ctx, mbArtistURL+"/"+id+"?"+url.Values{"inc": {"aliases artist-rels"}, "fmt": {"json"}}.Encode())
	if err != nil {
		return nil, nil, err
	}
	var body struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Type           string `json:"type"`
		Disambiguation string `json:"disambiguation"`
		Country        string `json:"country"`
		Aliases        []struct {
			Name string `json:"name"`
		} `json:"aliases"`
		Relations []struct {
			Type       string `json:"type"`
			Direction  string `json:"direction"`
			TargetType string `json:"target-type"`
			Ended      bool   `json:"ended"`
			Artist     struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"artist"`
		} `json:"relations"`
	}
	if err := decode(data, mbHost, &body); err != nil {
		return nil, nil, err
	}
	names = []string{body.Name}
	for _, al := range body.Aliases {
		names = append(names, al.Name)
	}
	c = &GroupCandidate{MBID: id, Name: CleanText(body.Name), Type: CleanText(body.Type),
		Disambiguation: CleanText(body.Disambiguation), Country: CleanText(body.Country)}
	// A member may hold several memberships (rejoining, several roles): it is former only
	// when all of them ended.
	var order []string
	members := map[string]*GroupMember{}
	for _, r := range body.Relations {
		// "backward": the related artist is the member of this one.
		if r.Type != "member of band" || r.Direction != "backward" || r.TargetType != "artist" || !mbidPattern.MatchString(r.Artist.ID) {
			continue
		}
		name := CleanText(r.Artist.Name)
		if name == "" {
			continue
		}
		if m, ok := members[r.Artist.ID]; ok {
			m.Former = m.Former && r.Ended
			continue
		}
		members[r.Artist.ID] = &GroupMember{MBID: r.Artist.ID, Name: name, Former: r.Ended}
		order = append(order, r.Artist.ID)
	}
	c.Members = make([]GroupMember, 0, len(order))
	for _, former := range []bool{false, true} {
		for _, id := range order {
			if m := members[id]; m.Former == former {
				c.Members = append(c.Members, *m)
			}
		}
	}
	return c, names, nil
}

// mbGet sends one MusicBrainz request in its turn. When MusicBrainz is busy (503, or 429) it
// asks clients to come back after Retry-After; the request is then tried again up to
// mbRetries times, waiting that long (mbInterval without the header), unless the wait is
// longer than mbMaxRetryWait. Every caller's next request waits that long too, also after
// this one gives up.
func (s *Service) mbGet(ctx context.Context, rawURL string) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		if err := s.mb.wait(ctx); err != nil {
			return nil, err
		}
		data, err := s.c.get(ctx, rawURL, http.Header{"User-Agent": {mbUserAgent()}, "Accept": {"application/json"}}, maxJSONSize)
		var se *statusError
		if !errors.As(err, &se) || (se.code != http.StatusServiceUnavailable && se.code != http.StatusTooManyRequests) {
			return data, err
		}
		d := se.retryAfter
		if d < 0 {
			d = mbInterval
		}
		s.mb.delay(d)
		if attempt == mbRetries || d > mbMaxRetryWait {
			return nil, err
		}
	}
}
