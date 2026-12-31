package lxmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"rainy/internal/metasearch"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/util"
)

const (
	idleUnload   = 15 * time.Minute
	failedRetry  = 2 * time.Minute
	loadTimeout  = 30 * time.Second
	maxSourceURL = 2048
)

const (
	StatusIdle    = "idle"
	StatusLoading = "loading"
	StatusReady   = "ready"
	StatusError   = "error"
)

type Selection struct {
	Mode     string
	SourceID string
}

type PlatformQualities struct {
	Platform  string   `json:"platform"`
	Qualities []string `json:"qualities"`
}

type SourceInfo struct {
	ID               string              `json:"id"`
	Name             string              `json:"name"`
	Description      string              `json:"description"`
	Version          string              `json:"version"`
	Author           string              `json:"author"`
	Homepage         string              `json:"homepage"`
	SourceURL        string              `json:"sourceUrl"`
	Size             int                 `json:"size"`
	Enabled          bool                `json:"enabled"`
	Position         int                 `json:"position"`
	AllowUpdateAlert bool                `json:"allowUpdateAlert"`
	Platforms        []PlatformQualities `json:"platforms"`
	Status           string              `json:"status"`
	Error            string              `json:"error"`
	UpdateAlert      *UpdateAlert        `json:"updateAlert"`
	LoadedAt         int64               `json:"loadedAt"`
	CreatedAt        int64               `json:"createdAt"`
	UpdatedAt        int64               `json:"updatedAt"`
}

type Options struct {
	Store        *store.Store
	Metadata     *metasearch.Service
	AllowPrivate bool
}

type loadedSource struct {
	ready     chan struct{}
	rt        *runtime
	platforms map[string][]string
	err       error
	failedAt  time.Time
	lastUsed  time.Time
	inUse     int
}

type Service struct {
	st     *store.Store
	meta   *metasearch.Service
	script *http.Client
	fetch  *http.Client

	mu     sync.Mutex
	loaded map[string]*loadedSource
	closed bool
	stop   chan struct{}
	wg     sync.WaitGroup
}

func New(o Options) *Service {
	script, fetch := newClients(o.AllowPrivate)
	s := &Service{st: o.Store, meta: o.Metadata, script: script, fetch: fetch, loaded: map[string]*loadedSource{}, stop: make(chan struct{})}
	s.wg.Add(1)
	go s.janitor()
	return s
}

func (s *Service) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.stop)
	loaded := s.loaded
	s.loaded = map[string]*loadedSource{}
	s.mu.Unlock()
	for _, ls := range loaded {
		go func() {
			<-ls.ready
			if ls.rt != nil {
				ls.rt.close(ErrClosed)
			}
		}()
	}
	s.wg.Wait()
}

func (s *Service) janitor() {
	defer s.wg.Done()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
			s.unloadIdle(time.Now().Add(-idleUnload))
		}
	}
}

func (s *Service) unloadIdle(before time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, ls := range s.loaded {
		select {
		case <-ls.ready:
		default:
			continue
		}
		if ls.inUse == 0 && ls.lastUsed.Before(before) && (ls.rt != nil || ls.failedAt.Before(before)) {
			delete(s.loaded, id)
			if ls.rt != nil {
				ls.rt.close(ErrClosed)
			}
		}
	}
}

func (s *Service) unload(id string) {
	s.mu.Lock()
	ls := s.loaded[id]
	delete(s.loaded, id)
	s.mu.Unlock()
	if ls != nil {
		go func() {
			<-ls.ready
			if ls.rt != nil {
				ls.rt.close(ErrClosed)
			}
		}()
	}
}

func (s *Service) acquire(ctx context.Context, id string) (*loadedSource, func(), error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, ErrClosed
	}
	ls := s.loaded[id]
	if ls != nil {
		select {
		case <-ls.ready:
			switch {
			case ls.rt != nil && !ls.rt.alive():
				ls = nil
			case ls.rt == nil && time.Since(ls.failedAt) > failedRetry:
				ls = nil
			}
		default:
		}
	}
	if ls == nil {
		ls = &loadedSource{ready: make(chan struct{})}
		s.loaded[id] = ls
		go s.start(id, ls)
	}
	ls.inUse++
	s.mu.Unlock()
	release := func() {
		s.mu.Lock()
		ls.inUse--
		ls.lastUsed = time.Now()
		s.mu.Unlock()
	}
	select {
	case <-ls.ready:
	case <-ctx.Done():
		release()
		return nil, nil, ctx.Err()
	}
	if ls.rt == nil {
		release()
		return nil, nil, ls.err
	}
	return ls, release, nil
}

func (s *Service) start(id string, ls *loadedSource) {
	defer close(ls.ready)
	ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
	defer cancel()
	src, err := s.st.GetLxSource(ctx, id)
	if err != nil {
		ls.err, ls.failedAt = err, time.Now()
		return
	}
	info := ScriptInfo{Name: src.Name, Description: src.Description, Version: src.Version, Author: src.Author, Homepage: src.Homepage}
	rt, platforms, err := startRuntime(ctx, runtimeConfig{
		id: id, info: info, script: src.Script, client: s.script,
		onAlert: func(a UpdateAlert) {
			if err := s.st.SetLxSourceUpdateAlert(context.Background(), id, a.Log, a.URL, a.At); err != nil && !errors.Is(err, store.ErrNotFound) {
				slog.Warn("lx source: saving the update notice", "sourceId", id, "err", err)
			}
		},
	})
	s.mu.Lock()
	ls.rt, ls.platforms, ls.err, ls.lastUsed = rt, platforms, err, time.Now()
	if err != nil {
		ls.failedAt = time.Now()
	}
	s.mu.Unlock()
	platformsJSON, lastError := "", ""
	if err != nil {
		lastError = strings.TrimPrefix(err.Error(), ErrScript.Error()+": ")
		slog.Info("lx source: failed to start", "source", src.Name, "sourceId", id, "err", lastError)
	} else {
		b, _ := json.Marshal(platforms)
		platformsJSON = string(b)
	}
	if err := s.st.SetLxSourceLoaded(context.Background(), id, platformsJSON, lastError, util.NowMs()); err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Warn("lx source: saving the start result", "sourceId", id, "err", err)
	}
}

func (s *Service) List(ctx context.Context) ([]SourceInfo, error) {
	rows, err := s.st.ListLxSources(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SourceInfo, 0, len(rows))
	for i := range rows {
		out = append(out, s.info(&rows[i]))
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id string) (*SourceInfo, error) {
	src, err := s.st.GetLxSource(ctx, id)
	if err != nil {
		return nil, err
	}
	info := s.info(src)
	return &info, nil
}

func (s *Service) info(src *model.LxSource) SourceInfo {
	info := SourceInfo{
		ID: src.ID, Name: src.Name, Description: src.Description, Version: src.Version, Author: src.Author,
		Homepage: src.Homepage, SourceURL: src.SourceURL, Size: src.ScriptSize, Enabled: src.Enabled,
		Position: src.Position, AllowUpdateAlert: src.AllowUpdateAlert, Platforms: platformList(src.Platforms),
		Status: StatusIdle, Error: src.LastError, LoadedAt: src.LoadedAt, CreatedAt: src.CreatedAt, UpdatedAt: src.UpdatedAt,
	}
	if src.UpdateLog != "" {
		info.UpdateAlert = &UpdateAlert{Log: src.UpdateLog, URL: src.UpdateURL, At: src.UpdateAt}
	}
	if src.LastError != "" {
		info.Status = StatusError
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ls := s.loaded[src.ID]; ls != nil {
		select {
		case <-ls.ready:
			if ls.rt != nil && ls.rt.alive() {
				info.Status, info.Error = StatusReady, ""
			}
		default:
			info.Status = StatusLoading
		}
	}
	return info
}

func platformList(raw string) []PlatformQualities {
	var m map[string][]string
	_ = json.Unmarshal([]byte(raw), &m)
	out := []PlatformQualities{}
	for _, p := range Platforms {
		if qs := m[p]; len(qs) > 0 {
			out = append(out, PlatformQualities{Platform: p, Qualities: qs})
		}
	}
	return out
}

func (s *Service) Import(ctx context.Context, script, sourceURL string, start bool) (*SourceInfo, error) {
	script, err := NormalizeScript(script)
	if err != nil {
		return nil, err
	}
	head, err := ParseScript(script)
	if err != nil {
		return nil, err
	}
	src := &model.LxSource{
		Name: head.Name, Description: head.Description, Version: head.Version, Author: head.Author, Homepage: head.Homepage,
		SourceURL: sourceURL, Script: script, ScriptHash: ScriptHash(script), Enabled: true, AllowUpdateAlert: true,
	}
	if err := s.st.CreateLxSource(ctx, src); err != nil {
		return nil, err
	}
	if start {
		return s.Reload(ctx, src.ID)
	}
	return s.Get(ctx, src.ID)
}

func (s *Service) FetchScript(ctx context.Context, rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || len(rawURL) > maxSourceURL || checkURL(u, true) != nil {
		return "", fmt.Errorf("%w: enter an http or https link to the script", ErrInvalid)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	req.Header.Set("User-Agent", searchUA)
	resp, err := s.fetch.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlocked) || errors.Is(requestError(u.Hostname(), err), ErrBlocked) {
			return "", fmt.Errorf("%w: %v", ErrInvalid, requestError(u.Hostname(), err))
		}
		return "", requestError(u.Hostname(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: %s answered %d", ErrUpstream, u.Hostname(), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxScriptSize+1))
	if err != nil {
		return "", fmt.Errorf("%w: reading %s: %v", ErrUpstream, u.Hostname(), err)
	}
	if len(data) > MaxScriptSize {
		return "", fmt.Errorf("%w: the script is larger than %d bytes", ErrInvalid, MaxScriptSize)
	}
	return string(data), nil
}

func (s *Service) Refresh(ctx context.Context, id string, start bool) (*SourceInfo, error) {
	src, err := s.st.GetLxSource(ctx, id)
	if err != nil {
		return nil, err
	}
	if src.SourceURL == "" {
		return nil, fmt.Errorf("%w: this source was imported from a file; import the new version instead", ErrInvalid)
	}
	text, err := s.FetchScript(ctx, src.SourceURL)
	if err != nil {
		return nil, err
	}
	text, err = NormalizeScript(text)
	if err != nil {
		return nil, err
	}
	head, err := ParseScript(text)
	if err != nil {
		return nil, err
	}
	if hash := ScriptHash(text); hash != src.ScriptHash {
		next := &model.LxSource{
			ID: id, Name: head.Name, Description: head.Description, Version: head.Version, Author: head.Author,
			Homepage: head.Homepage, Script: text, ScriptHash: hash,
		}
		if err := s.st.ReplaceLxSourceScript(ctx, next); err != nil {
			return nil, err
		}
		s.unload(id)
	}
	if start {
		return s.Reload(ctx, id)
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, enabled, allowUpdateAlert *bool) (*SourceInfo, error) {
	if err := s.st.SetLxSourceFlags(ctx, id, enabled, allowUpdateAlert); err != nil {
		return nil, err
	}
	if enabled != nil && !*enabled {
		s.unload(id)
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.st.DeleteLxSource(ctx, id); err != nil {
		return err
	}
	s.unload(id)
	return nil
}

func (s *Service) Reorder(ctx context.Context, ids []string) error {
	return s.st.ReorderLxSources(ctx, ids)
}

func (s *Service) Reload(ctx context.Context, id string) (*SourceInfo, error) {
	if _, err := s.st.GetLxSource(ctx, id); err != nil {
		return nil, err
	}
	s.unload(id)
	if _, release, err := s.acquire(ctx, id); err == nil {
		release()
	} else if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return s.Get(ctx, id)
}

type Candidate struct {
	ID   string
	Name string
}

func (s *Service) Candidates(ctx context.Context, platform string, sel Selection) ([]Candidate, error) {
	if !ValidPlatform(platform) {
		return nil, fmt.Errorf("%w: unknown platform %q", ErrInvalid, platform)
	}
	rows, err := s.st.ListLxSources(ctx)
	if err != nil {
		return nil, err
	}
	var out []Candidate
	for _, src := range rows {
		if !src.Enabled || (sel.Mode == model.LxSourceModeFixed && src.ID != sel.SourceID) {
			continue
		}
		if known := platformList(src.Platforms); len(known) > 0 && src.LastError == "" &&
			!slices.ContainsFunc(known, func(p PlatformQualities) bool { return p.Platform == platform }) {
			continue
		}
		out = append(out, Candidate{ID: src.ID, Name: src.Name})
	}
	return out, nil
}

func (s *Service) Usable(ctx context.Context, sel Selection) (int, error) {
	rows, err := s.st.ListLxSources(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, src := range rows {
		if src.Enabled && (sel.Mode != model.LxSourceModeFixed || src.ID == sel.SourceID) {
			n++
		}
	}
	return n, nil
}

func (s *Service) Available(ctx context.Context, sel Selection) (map[string][]string, error) {
	rows, err := s.st.ListLxSources(ctx)
	if err != nil {
		return nil, err
	}
	sets := map[string]map[string]bool{}
	for _, src := range rows {
		if !src.Enabled || (sel.Mode == model.LxSourceModeFixed && src.ID != sel.SourceID) {
			continue
		}
		for _, p := range platformList(src.Platforms) {
			if sets[p.Platform] == nil {
				sets[p.Platform] = map[string]bool{}
			}
			for _, q := range p.Qualities {
				sets[p.Platform][q] = true
			}
		}
	}
	out := map[string][]string{}
	for p, set := range sets {
		for _, q := range Qualities {
			if set[q] {
				out[p] = append(out[p], q)
			}
		}
	}
	return out, nil
}

func (s *Service) MusicURL(ctx context.Context, sourceID string, song Song, want string) (string, string, error) {
	if err := song.Validate(); err != nil {
		return "", "", err
	}
	ls, release, err := s.acquire(ctx, sourceID)
	if err != nil {
		return "", "", err
	}
	defer release()
	if len(ls.platforms[song.Platform]) == 0 {
		return "", "", fmt.Errorf("%w: the source does not provide %s", ErrUnavailable, song.Platform)
	}
	quality := pickQuality(song.Qualities, ls.platforms[song.Platform], want)
	if quality == "" {
		return "", "", fmt.Errorf("%w: the source offers no quality of this song", ErrUnavailable)
	}
	link, err := ls.rt.call(ctx, song.Platform, quality, song.MusicInfo())
	if err != nil {
		return "", quality, err
	}
	return link, quality, nil
}

func pickQuality(song []Quality, source []string, want string) string {
	offered := map[string]bool{}
	for _, q := range song {
		offered[q.Type] = true
	}
	limit := qualityRank(want)
	if limit < 0 {
		limit = len(Qualities) - 1
	}
	var best, above string
	for _, q := range Qualities {
		if !slices.Contains(source, q) || (len(song) > 0 && !offered[q]) {
			continue
		}
		if qualityRank(q) <= limit {
			best = q
		} else if above == "" {
			above = q
		}
	}
	if best != "" {
		return best
	}
	return above
}

func (s *Service) Lyrics(ctx context.Context, song Song) (text, translation string, err error) {
	provider, id := "", song.ID
	switch song.Platform {
	case Kuwo:
		provider = "kuwo"
	case Kugou:
		provider, id = "kugou", song.Extra["hash"]
	case QQ:
		provider = "qq"
	case NetEase:
		provider = "netease"
	case Migu:
		return s.miguLyrics(ctx, song)
	default:
		return "", "", fmt.Errorf("%w: unknown platform", ErrInvalid)
	}
	if s.meta == nil {
		return "", "", ErrNotFound
	}
	l, err := s.meta.Lyrics(ctx, provider, id, metasearch.Options{})
	if err != nil {
		if errors.Is(err, metasearch.ErrNotFound) {
			return "", "", fmt.Errorf("%w: no lyrics", ErrNotFound)
		}
		return "", "", err
	}
	return l.Text, l.Translation, nil
}

func (s *Service) miguLyrics(ctx context.Context, song Song) (string, string, error) {
	get := func(key string) string {
		raw := song.Extra[key]
		if raw == "" || !miguLink(raw) {
			return ""
		}
		data, err := (&apiClient{http: s.fetch}).get(ctx, raw, nil)
		if err != nil {
			return ""
		}
		text, _ := decodeBytes(data, "utf8")
		return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	}
	text := get("lrcUrl")
	if text == "" {
		return "", "", fmt.Errorf("%w: no lyrics", ErrNotFound)
	}
	return text, get("trcUrl"), nil
}

func (s *Service) Cover(ctx context.Context, song Song) ([]byte, error) {
	if song.CoverURL == "" || s.meta == nil {
		return nil, fmt.Errorf("%w: no cover", ErrNotFound)
	}
	data, _, err := s.meta.Cover(ctx, song.CoverURL)
	return data, err
}

func (s *Service) Download(ctx context.Context, link string, w io.Writer, limit int64, progress func(done, total int64)) (int64, error) {
	u, err := url.Parse(link)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid link", ErrUpstream)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid link", ErrUpstream)
	}
	req.Header.Set("User-Agent", searchUA)
	resp, err := s.fetch.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, requestError(u.Hostname(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, &LinkError{Host: resp.Request.URL.Hostname(), Status: resp.StatusCode}
	}
	total := resp.ContentLength
	if total > limit {
		return 0, fmt.Errorf("%w: the file is larger than %d MiB", ErrUpstream, limit>>20)
	}
	var done int64
	buf := make([]byte, 64<<10)
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if done+int64(n) > limit {
				return done, fmt.Errorf("%w: the file is larger than %d MiB", ErrUpstream, limit>>20)
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return done, err
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return done, ctx.Err()
			}
			return done, fmt.Errorf("%w: reading from %s: %v", ErrUpstream, resp.Request.URL.Hostname(), rerr)
		}
	}
	if total > 0 && done != total {
		return done, fmt.Errorf("%w: the download stopped early", ErrUpstream)
	}
	if progress != nil {
		progress(done, total)
	}
	return done, nil
}

type LinkError struct {
	Host   string
	Status int
}

func (e *LinkError) Error() string { return fmt.Sprintf("%s answered %d", e.Host, e.Status) }

func (e *LinkError) Unwrap() error { return ErrUpstream }

func LinkExpired(err error) bool {
	var le *LinkError
	if errors.As(err, &le) {
		return le.Status == http.StatusUnauthorized || le.Status == http.StatusForbidden || le.Status == http.StatusGone
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

func CoverAllowed(rawURL string) bool { return metasearch.CoverAllowed(rawURL) }
