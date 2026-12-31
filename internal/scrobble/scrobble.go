// Package scrobble sends plays to linked Last.fm and ListenBrainz accounts: docs/architecture/contract.md §5.16.
package scrobble

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
	"rainy/internal/util"
)

var Services = []string{model.ScrobbleLastfm, model.ScrobbleListenBrainz}

func ValidService(id string) bool {
	return id == model.ScrobbleLastfm || id == model.ScrobbleListenBrainz
}

const (
	MaxAge        = 14 * 24 * time.Hour
	MinDuration   = 30
	flushInterval = time.Minute
	maxBackoff    = 6 * time.Hour
	liveTimeout   = 10 * time.Second
	maxLive       = 4
	maxLoveTracks = 50
)

type Cipher interface {
	Encrypt(plain string) (string, error)
	Decrypt(enc string) (string, error)
}

type Options struct {
	Store           *store.Store
	Cipher          Cipher
	Settings        func(context.Context) model.Settings
	Client          *http.Client
	UserAgent       string
	LastfmAPI       string
	LastfmAuthURL   string
	ListenBrainzAPI string
	NoWorker        bool
}

type Track struct {
	Title, Artist, Album, AlbumArtist string
	TrackNumber                       int
	Duration                          float64
	MbzTrackID                        string
	PlayedAt                          int64
}

type Service struct {
	st       *store.Store
	cipher   Cipher
	settings func(context.Context) model.Settings
	lastfm   *lastfm
	lb       *listenBrainz
	authURL  string
	now      func() time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	done   chan struct{}
	live   chan struct{}
	liveWG sync.WaitGroup
	flush  sync.Mutex

	mu      sync.Mutex
	pending map[string]pendingAuth
}

func New(o Options) *Service {
	client := o.Client
	if client == nil {
		client = newHTTPClient()
	}
	ua := o.UserAgent
	if ua == "" {
		ua = "Rainy"
	}
	s := &Service{
		st:       o.Store,
		cipher:   o.Cipher,
		settings: o.Settings,
		lastfm:   &lastfm{http: client, base: util.FirstNonEmpty(o.LastfmAPI, lastfmAPI), ua: ua},
		lb:       &listenBrainz{http: client, base: util.FirstNonEmpty(o.ListenBrainzAPI, listenBrainzAPI), ua: ua},
		authURL:  util.FirstNonEmpty(o.LastfmAuthURL, lastfmAuthURL),
		now:      time.Now,
		wake:     make(chan struct{}, 1),
		done:     make(chan struct{}),
		live:     make(chan struct{}, maxLive),
		pending:  map[string]pendingAuth{},
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if o.NoWorker {
		close(s.done)
	} else {
		go s.loop()
	}
	return s
}

func (s *Service) Close() {
	s.cancel()
	<-s.done
	s.liveWG.Wait()
}

func (s *Service) nowMs() int64 { return s.now().UnixMilli() }

func (s *Service) active(ctx context.Context) (services []string, creds lastfmCreds) {
	set := s.settings(ctx)
	if set.LastfmEnabled {
		if c, err := s.lastfmCreds(ctx); err == nil && c.key != "" && c.secret != "" {
			services, creds = append(services, model.ScrobbleLastfm), c
		}
	}
	if set.ListenBrainzEnabled {
		services = append(services, model.ScrobbleListenBrainz)
	}
	return services, creds
}

func (s *Service) lastfmCreds(ctx context.Context) (lastfmCreds, error) {
	key, err := s.st.GetValue(ctx, store.ValueLastfmAppKey)
	if err != nil {
		return lastfmCreds{}, err
	}
	enc, err := s.st.GetValue(ctx, store.ValueLastfmSigningEnc)
	if err != nil || enc == "" {
		return lastfmCreds{key: key}, err
	}
	secret, err := s.cipher.Decrypt(enc)
	if err != nil {
		slog.Warn("the stored Last.fm shared secret cannot be decrypted; set it again in Admin → Settings")
		return lastfmCreds{key: key}, nil
	}
	return lastfmCreds{key: key, secret: secret}, nil
}

func trackOf(t *model.Track, playedAt int64) Track {
	out := Track{Title: t.Title, Artist: t.Artist, Album: t.Album, AlbumArtist: t.AlbumArtist,
		TrackNumber: t.TrackNumber, Duration: t.Duration, MbzTrackID: t.MbzTrackID, PlayedAt: playedAt}
	if out.Album == scanner.UnknownAlbum {
		out.Album = ""
	}
	if out.AlbumArtist == scanner.UnknownArtist {
		out.AlbumArtist = ""
	}
	return out
}

func scrobbable(t Track, service string) bool {
	if t.Title == "" || t.Artist == "" || t.Artist == scanner.UnknownArtist {
		return false
	}
	return service != model.ScrobbleLastfm || t.Duration == 0 || t.Duration > MinDuration
}

func (s *Service) track(ctx context.Context, trackID string) (*model.Track, error) {
	ts, err := s.st.GetTracks(ctx, []string{trackID}, "")
	if err != nil {
		return nil, err
	}
	if len(ts) == 0 {
		return nil, store.ErrNotFound
	}
	return &ts[0], nil
}

func (s *Service) startedAt(reported int64) int64 {
	now := s.nowMs()
	if reported <= 0 {
		return now
	}
	return min(reported, now)
}

func (s *Service) Played(ctx context.Context, userID, trackID string, startedAt int64, client, origin string) error {
	at := s.startedAt(startedAt)
	if startedAt <= 0 {
		if err := s.st.RecordPlay(ctx, userID, trackID, at, client, origin); err != nil {
			return err
		}
	} else if recorded, err := s.st.RecordPlayOnce(ctx, userID, trackID, at, startedAt, client, origin); err != nil || !recorded {
		return err
	}
	s.enqueue(ctx, userID, trackID, at)
	return nil
}

func (s *Service) Report(ctx context.Context, userID, client string, p model.PlayReport) (result string, err error) {
	p.StartedAt = s.startedAt(p.StartedAt)
	r, err := s.st.ReportPlay(ctx, userID, client, p)
	if errors.Is(err, store.ErrNotFound) {
		return model.PlayResultNotFound, nil
	}
	if err != nil {
		return "", err
	}
	if r.New {
		s.enqueue(ctx, userID, r.TrackID, r.PlayedAt)
	}
	return r.Result, nil
}

func (s *Service) enqueue(ctx context.Context, userID, trackID string, at int64) {
	// The play is recorded, so a repeated report would not queue it again.
	ctx = context.WithoutCancel(ctx)
	services, _ := s.active(ctx)
	if len(services) == 0 {
		return
	}
	t, err := s.track(ctx, trackID)
	if err != nil {
		slog.Warn("queueing scrobble", "err", err)
		return
	}
	if t.Program {
		return
	}
	tr := trackOf(t, at)
	var want []string
	for _, svc := range services {
		if scrobbable(tr, svc) {
			want = append(want, svc)
		}
	}
	e := model.QueuedScrobble{UserID: userID, TrackID: trackID, Title: tr.Title, Artist: tr.Artist, Album: tr.Album,
		AlbumArtist: tr.AlbumArtist, TrackNumber: tr.TrackNumber, Duration: tr.Duration, MbzTrackID: tr.MbzTrackID, PlayedAt: at}
	queued, err := s.st.EnqueueScrobble(ctx, e, want)
	if err != nil {
		slog.Warn("queueing scrobble", "err", err)
		return
	}
	if len(queued) > 0 {
		s.Wake()
	}
}

func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) goLive(fn func(ctx context.Context)) {
	select {
	case s.live <- struct{}{}:
	default:
		return
	}
	s.liveWG.Add(1)
	go func() {
		defer func() { <-s.live; s.liveWG.Done() }()
		ctx, cancel := context.WithTimeout(s.ctx, liveTimeout)
		defer cancel()
		fn(ctx)
	}()
}

func (s *Service) credential(ctx context.Context, userID, service string) (string, bool) {
	a, err := s.st.GetScrobbleAccount(ctx, userID, service)
	if err != nil || !a.Enabled || a.CredentialEnc == "" {
		return "", false
	}
	cred, err := s.cipher.Decrypt(a.CredentialEnc)
	if err != nil {
		slog.Warn("a stored scrobbling credential cannot be decrypted; the user must link the account again", "service", service)
		return "", false
	}
	return cred, true
}

func (s *Service) NowPlaying(userID, trackID string) {
	s.goLive(func(ctx context.Context) {
		services, creds := s.active(ctx)
		if len(services) == 0 {
			return
		}
		t, err := s.track(ctx, trackID)
		if err != nil || t.Program {
			return
		}
		tr := trackOf(t, 0)
		for _, svc := range services {
			if !scrobbable(tr, svc) {
				continue
			}
			cred, ok := s.credential(ctx, userID, svc)
			if !ok {
				continue
			}
			if svc == model.ScrobbleLastfm {
				err = s.lastfm.nowPlaying(ctx, creds, cred, tr)
			} else {
				err = s.lb.nowPlaying(ctx, cred, tr)
			}
			s.noteLiveError(ctx, userID, svc, err)
		}
	})
}

func (s *Service) Loved(userID string, trackIDs []string, loved bool) {
	if len(trackIDs) == 0 {
		return
	}
	ids := append([]string(nil), trackIDs[:min(len(trackIDs), maxLoveTracks)]...)
	s.goLive(func(ctx context.Context) {
		services, creds := s.active(ctx)
		if !slices.Contains(services, model.ScrobbleLastfm) {
			return
		}
		cred, ok := s.credential(ctx, userID, model.ScrobbleLastfm)
		if !ok {
			return
		}
		ts, err := s.st.GetTracks(ctx, ids, "")
		if err != nil {
			return
		}
		for i := range ts {
			tr := trackOf(&ts[i], 0)
			if ts[i].Program || !scrobbable(tr, "") {
				continue
			}
			err := s.lastfm.love(ctx, creds, cred, tr, loved)
			s.noteLiveError(ctx, userID, model.ScrobbleLastfm, err)
			if err != nil {
				return
			}
		}
	})
}

func (s *Service) noteLiveError(ctx context.Context, userID, service string, err error) {
	if err == nil {
		return
	}
	switch kindOf(err) {
	case kindAuth:
		_ = s.st.SetScrobbleAccountError(ctx, userID, service, err.Error(), true)
	case kindConfig:
		_ = s.st.SetScrobbleAccountError(ctx, userID, service, err.Error(), false)
	}
	slog.Debug("scrobbling request failed", "service", service, "err", err)
}

func (s *Service) loop() {
	defer close(s.done)
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
		s.Flush(s.ctx)
	}
}

func (s *Service) Flush(ctx context.Context) {
	s.flush.Lock()
	defer s.flush.Unlock()
	for _, svc := range Services {
		if n, err := s.st.PurgeScrobblesBefore(ctx, svc, s.nowMs()-MaxAge.Milliseconds()); err != nil {
			slog.Warn("dropping old scrobbles", "service", svc, "err", err)
		} else if n > 0 {
			slog.Info("dropped scrobbles that waited too long", "service", svc, "count", n)
		}
	}
	services, creds := s.active(ctx)
	for _, svc := range services {
		users, err := s.st.ScrobbleDueUsers(ctx, svc, s.nowMs())
		if err != nil {
			slog.Warn("reading the scrobble queue", "service", svc, "err", err)
			continue
		}
		for _, userID := range users {
			if ctx.Err() != nil {
				return
			}
			s.flushUser(ctx, svc, userID, creds)
		}
	}
}

func (s *Service) flushUser(ctx context.Context, service, userID string, creds lastfmCreds) {
	cred, ok := s.credential(ctx, userID, service)
	if !ok {
		return
	}
	batch := lastfmBatch
	if service == model.ScrobbleListenBrainz {
		batch = listenBrainzBatch
	}
	for round := 0; round < 20; round++ {
		due, err := s.st.DueScrobbles(ctx, userID, service, s.nowMs(), batch)
		if err != nil || len(due) == 0 {
			return
		}
		ids := make([]int64, 0, len(due))
		plays := make([]Track, 0, len(due))
		attempts := 0
		for _, q := range due {
			ids = append(ids, q.ID)
			attempts = max(attempts, q.Attempts)
			plays = append(plays, Track{Title: q.Title, Artist: q.Artist, Album: q.Album, AlbumArtist: q.AlbumArtist,
				TrackNumber: q.TrackNumber, Duration: q.Duration, MbzTrackID: q.MbzTrackID, PlayedAt: q.PlayedAt})
		}
		ignored := 0
		if service == model.ScrobbleLastfm {
			ignored, err = s.lastfm.scrobble(ctx, creds, cred, plays)
		} else {
			err = s.lb.submit(ctx, cred, plays)
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			switch kindOf(err) {
			case kindRejected:
				slog.Info("a scrobbling service refused plays", "service", service, "count", len(ids), "err", err)
				_ = s.st.DeleteScrobbles(ctx, ids)
				_ = s.st.SetScrobbleAccountError(ctx, userID, service, err.Error(), false)
				continue
			case kindAuth:
				_ = s.st.SetScrobbleAccountError(ctx, userID, service, err.Error(), true)
			default:
				_ = s.st.DeferScrobbles(ctx, ids, s.nowMs()+backoff(attempts+1).Milliseconds(), err.Error())
				_ = s.st.SetScrobbleAccountError(ctx, userID, service, err.Error(), false)
			}
			slog.Debug("scrobbling failed", "service", service, "count", len(ids), "err", err)
			return
		}
		if err := s.st.DeleteScrobbles(ctx, ids); err != nil {
			slog.Warn("removing sent scrobbles", "service", service, "err", err)
			return
		}
		_ = s.st.MarkScrobbleAccountSent(ctx, userID, service, s.nowMs())
		if ignored > 0 {
			slog.Debug("Last.fm ignored scrobbles", "count", ignored)
		}
		if len(due) < batch {
			return
		}
	}
}

func backoff(n int) time.Duration {
	d := time.Minute
	for i := 1; i < n && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

var (
	ErrInvalid       = errors.New("invalid scrobbling request")
	ErrDisabled      = errors.New("scrobbling to this service is turned off")
	ErrNotConfigured = errors.New("an API key and shared secret are needed for Last.fm")
	ErrNotLinked     = errors.New("no linked account")
	ErrExpired       = errors.New("the Last.fm sign-in expired; start again")
)
