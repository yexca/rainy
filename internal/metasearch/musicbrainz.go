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

const (
	mbArtistURL        = "https://musicbrainz.org/ws/2/artist"
	mbHost             = "musicbrainz.org"
	mbSearchLimit      = 10
	MaxGroupCandidates = 3
)

// https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting
var mbInterval = time.Second

const (
	mbRetries      = 2
	mbMaxRetryWait = 5 * time.Second
)

var mbidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type GroupMember struct {
	MBID   string `json:"mbid"`
	Name   string `json:"name"`
	Former bool   `json:"former"`
}

type GroupCandidate struct {
	MBID           string        `json:"mbid"`
	Name           string        `json:"name"`
	Type           string        `json:"type"`
	Disambiguation string        `json:"disambiguation"`
	Country        string        `json:"country"`
	Members        []GroupMember `json:"members"`
}

type mbLimiter struct {
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
	custom   bool
}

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

func (s *Service) SetMusicBrainzInterval(d time.Duration) {
	s.mb.mu.Lock()
	defer s.mb.mu.Unlock()
	s.mb.interval, s.mb.custom = d, true
}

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
			// searched by name below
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

func namedSo(names []string, name string) bool {
	for _, n := range names {
		if strings.EqualFold(CleanText(n), name) {
			return true
		}
	}
	return false
}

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

func (s *Service) mbGroup(ctx context.Context, id string) (c *GroupCandidate, names []string, err error) {
	// The space encodes as "+", which MusicBrainz documents as the separator.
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
