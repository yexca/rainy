// Package app is the dependency container: it opens the database and wires every
// service. HTTP layers (api, subsonic, server) receive an *App.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"rainy/internal/artwork"
	"rainy/internal/auth"
	"rainy/internal/backup"
	"rainy/internal/buildinfo"
	"rainy/internal/config"
	"rainy/internal/db"
	"rainy/internal/demo"
	"rainy/internal/events"
	"rainy/internal/listening"
	"rainy/internal/loudness"
	"rainy/internal/lxmusic"
	"rainy/internal/manage"
	"rainy/internal/metasearch"
	"rainy/internal/model"
	"rainy/internal/nowplaying"
	"rainy/internal/recommend"
	"rainy/internal/scanner"
	"rainy/internal/scrobble"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/transcode"
	"rainy/internal/util"
	"rainy/internal/ytdlp"
)

// App holds the configuration and every service.
type App struct {
	Cfg        *config.Config
	DB         *db.DB
	Store      *store.Store
	Auth       *auth.Service
	Bus        *events.Bus
	NowPlaying *nowplaying.Tracker
	Scanner    *scanner.Scanner
	Artwork    *artwork.Service
	Transcoder *transcode.Service
	Loudness   *loudness.Service // measured loudness of files, for players
	Manage     *manage.Service
	Metadata   *metasearch.Service // online metadata lookup; only used when settings.onlineMetadata is on
	Ytdlp      *ytdlp.Service      // downloads from YouTube / bilibili / SoundCloud; only used when settings.ytdlpEnabled is on
	Online     *lxmusic.Service    // online music search and lx-music sources; only used when settings.lxSourcesEnabled is on
	Listening  *listening.Service  // listening reports from the play history
	Recommend  *recommend.Service  // infinite-mode mixes and daily mixes from the user's library and plays
	Scrobble   *scrobble.Service   // plays to Last.fm / ListenBrainz; only when settings.lastfmEnabled / listenBrainzEnabled is on
	StartedAt  time.Time
	// DevUserID is the account RAINY_MODE=development signs native API requests in as; "" in
	// production.
	DevUserID string
	// DemoUserID is the account RAINY_MODE=demo serves every request as; "" otherwise.
	DemoUserID string
	// DemoCredits is <data>/credits.json, which RAINY_MODE=demo requires; nil otherwise.
	DemoCredits *demo.Credits
	// BeforePurge snapshots the database before a removed library is purged and returns the
	// snapshot name; an error means nothing may be purged. Tests may replace it.
	BeforePurge func(ctx context.Context) (string, error)
	// UsersMu serialises admin user mutations (role changes, deletions) across native /api
	// and Subsonic /rest so concurrent requests cannot remove the last administrator. A
	// user's own profile save takes it too, so it cannot land between an admin's read and
	// save of that user.
	UsersMu sync.Mutex
	// SettingsMu serialises settings updates: each reads every setting, merges a partial
	// update and stores every field, so two at once would restore each other's old values.
	SettingsMu sync.Mutex
}

// New creates the data directories, opens and migrates the database, loads (or creates)
// the secret key and wires the services. In demo mode it also creates the library from
// RAINY_MUSIC_DIR when no library exists yet; otherwise an administrator adds libraries.
func New(ctx context.Context, cfg *config.Config) (*App, error) {
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	d, err := db.Open(cfg.DBPath())
	if err != nil {
		return nil, err
	}
	a, err := build(ctx, cfg, d)
	if err != nil {
		_ = d.Close()
		return nil, err
	}
	return a, nil
}

// Migrate applies pending migrations to d, the database in cfg.DataDir, after snapshotting
// it when cfg.BackupOnUpgrade is set. A failed snapshot stops the upgrade.
func Migrate(ctx context.Context, cfg *config.Config, d *db.DB) error {
	if cfg.BackupOnUpgrade {
		name, pruned, err := backup.BeforeMigrate(ctx, cfg.DataDir, buildinfo.Version, time.Now())
		if err != nil {
			return fmt.Errorf("backing up the database before migrating (free space on the data volume and retry, "+
				"or set RAINY_BACKUP_ON_UPGRADE=false to migrate without a backup): %w", err)
		}
		if name != "" {
			slog.Info("database backed up before migrating", "name", name, "pruned", pruned)
		}
	}
	if err := d.Migrate(ctx); err != nil {
		return fmt.Errorf("migrating database: %w", err)
	}
	return nil
}

func build(ctx context.Context, cfg *config.Config, d *db.DB) (*App, error) {
	if err := Migrate(ctx, cfg, d); err != nil {
		return nil, err
	}
	// Query plans rely on table statistics; stale ones only cost speed.
	if err := d.Optimize(ctx); err != nil {
		slog.Warn("optimizing database at startup", "err", err)
	}
	key, err := auth.LoadOrCreateKey(cfg.SecretKeyPath())
	if err != nil {
		return nil, err
	}
	// Files TagLib cannot parse are read with ffprobe/ffmpeg instead (when installed).
	tags.SetFFmpeg(cfg.FFmpegPath)
	st := store.New(d)
	// Only search misses names while this fails; the next start tries again.
	if err := st.RefreshSearch(ctx); err != nil {
		slog.Warn("refreshing the search index at startup", "err", err)
	}
	bus := events.NewBus()
	sc := scanner.New(st, bus, cfg)
	art := artwork.New(st, cfg.ArtworkCacheDir())
	crypto := auth.NewCrypto(key)
	a := &App{
		Cfg:        cfg,
		DB:         d,
		Store:      st,
		Auth:       auth.NewService(st, crypto, cfg.SessionTTL),
		Bus:        bus,
		NowPlaying: nowplaying.New(),
		Scanner:    sc,
		Artwork:    art,
		Transcoder: transcode.New(cfg.FFmpegPath),
		Manage:     manage.New(st, sc, art, bus, cfg),
		Metadata:   metasearch.New(nil),
		StartedAt:  time.Now(),
	}
	a.Ytdlp = ytdlp.New(ytdlp.Options{
		Dir: cfg.YtdlpDir(), TmpDir: cfg.TmpDir(), BinaryPath: cfg.YtdlpPath, FFmpegPath: cfg.FFmpegPath,
		Cipher: crypto, UserAgent: "Rainy/" + buildinfo.Version,
		BilibiliRefresh: a.bilibiliRefreshAllowed,
	})
	a.Online = lxmusic.New(lxmusic.Options{Store: st, Metadata: a.Metadata})
	a.Loudness = loudness.New(loudness.Options{Store: st, Transcoder: a.Transcoder, ReadOnly: cfg.Demo()})
	a.Listening = listening.New(st)
	a.Recommend = recommend.New(st)
	a.Scrobble = scrobble.New(scrobble.Options{
		Store: st, Cipher: crypto, Settings: a.Settings, UserAgent: "Rainy/" + buildinfo.Version,
	})
	a.BeforePurge = func(ctx context.Context) (string, error) {
		return backup.BeforePurge(ctx, cfg.DataDir, buildinfo.Version, time.Now())
	}
	a.Manage.SetDownloader(a.Ytdlp)
	a.Manage.SetOnlineSource(a.Online)
	cleanup := func() {
		a.Manage.CloseDownloads()
		a.Manage.CloseRescans()
		a.Scrobble.Close()
		a.Online.Close()
		a.Ytdlp.Close()
	}
	if cfg.Demo() {
		if err := a.ensureDefaultLibrary(ctx); err != nil {
			cleanup()
			return nil, err
		}
	}
	if err := st.PurgeExpiredSessions(ctx); err != nil {
		slog.Warn("purging expired sessions", "err", err)
	}
	if err := st.PruneSkips(ctx); err != nil {
		slog.Warn("pruning skips", "err", err)
	}
	if cfg.Development() {
		u, err := a.Auth.EnsureDevelopmentUser(ctx, cfg.DevUser)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("RAINY_DEV_USER: %w", err)
		}
		a.DevUserID = u.ID
		slog.Warn("development mode: requests without a session are signed in as this user; never expose this server",
			"user", u.Username, "admin", u.IsAdmin)
		if !cfg.LoopbackAddress() {
			slog.Warn("development mode is listening beyond loopback (RAINY_ADDRESS); publish the port on the host's loopback only",
				"address", cfg.Address)
		}
	}
	if cfg.Demo() {
		credits, err := demo.LoadCredits(cfg.DataDir)
		if err != nil {
			cleanup()
			return nil, err
		}
		a.DemoCredits = credits
		if cfg.DemoContact == "" {
			slog.Warn("demo mode: RAINY_DEMO_CONTACT is not set, so visitors see no contact for copyright requests")
		}
		u, err := a.Auth.EnsureDemoUser(ctx)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("demo account: %w", err)
		}
		a.DemoUserID = u.ID
		// Daily and weekly mixes are made on a GET: keep them out of the database.
		a.Recommend.KeepMixesInMemory()
		slog.Info("demo mode: every request is the read-only demo account; signing in, writes and outbound requests are refused",
			"user", u.Username)
	}
	// Until the first administrator exists, setup needs a code that only the server log and
	// the data folder show (the caller prints Auth.SetupCode). Development and demo mode have
	// their user by now.
	if err := a.startSetup(ctx); err != nil {
		cleanup()
		return nil, err
	}
	return a, nil
}

// ensureDefaultLibrary creates the demo library from cfg.MusicDir when no library exists (not
// even a removed one) and the directory exists without overlapping the data directory.
func (a *App) ensureDefaultLibrary(ctx context.Context) error {
	libs, err := a.Store.ListLibrariesWithRemoved(ctx) // a removed library was removed on purpose
	if err != nil {
		return fmt.Errorf("listing libraries: %w", err)
	}
	if len(libs) > 0 {
		return nil
	}
	fi, err := os.Stat(a.Cfg.MusicDir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		slog.Warn("music directory does not exist; no library created (add one in Admin → Libraries)", "path", a.Cfg.MusicDir)
		return nil
	case err != nil:
		slog.Warn("music directory is not accessible; no library created", "path", a.Cfg.MusicDir, "err", err)
		return nil
	case !fi.IsDir():
		slog.Warn("music path is not a directory; no library created", "path", a.Cfg.MusicDir)
		return nil
	}
	if pathsOverlap(a.Cfg.MusicDir, a.Cfg.DataDir) {
		slog.Warn("music directory overlaps the data directory; no library created", "path", a.Cfg.MusicDir)
		return nil
	}
	name := filepath.Base(a.Cfg.MusicDir)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "Music"
	}
	lib := &model.Library{Name: name, Path: a.Cfg.MusicDir}
	if err := a.Store.CreateLibrary(ctx, lib); err != nil {
		return fmt.Errorf("creating default library: %w", err)
	}
	slog.Info("created default library", "id", lib.ID, "name", lib.Name, "path", lib.Path)
	return nil
}

func pathsOverlap(a, b string) bool {
	canonical := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		p = filepath.Clean(p)
		if runtime.GOOS == "windows" {
			p = strings.ToLower(p)
		}
		return p
	}
	a, b = canonical(a), canonical(b)
	return util.IsWithin(a, b) || util.IsWithin(b, a)
}

// DefaultSettings returns the settings defaults for this configuration.
func (a *App) DefaultSettings() model.Settings {
	s := model.DefaultSettings(a.Cfg.ScanInterval)
	s.ScanOnStart = a.Cfg.ScanOnStart
	return s
}

// Settings returns the current runtime settings (stored values merged over defaults). On
// a read error the defaults are returned and the error is logged.
func (a *App) Settings(ctx context.Context) model.Settings {
	s, err := a.Store.GetSettings(ctx, a.DefaultSettings())
	if err != nil {
		slog.Error("reading settings, using defaults", "err", err)
		s = a.DefaultSettings()
	}
	if a.Cfg.Demo() {
		s = DemoSettings(s)
	}
	return s
}

// bilibiliRefreshAllowed reports whether the bilibili sign-in may be renewed in the
// background: only while both settings.ytdlpEnabled and settings.ytdlpBilibiliRefresh are
// on, which they are not by default and never in demo mode (DemoSettings).
func (a *App) bilibiliRefreshAllowed(ctx context.Context) bool {
	s := a.Settings(ctx)
	return s.YtdlpEnabled && s.YtdlpBilibiliRefresh
}

// DemoSettings returns s as demo mode applies it: every feature that makes outbound
// requests and downloads are off, whatever the stored settings say.
func DemoSettings(s model.Settings) model.Settings {
	s.EnableDownloads = false
	s.OnlineMetadata, s.OnlineMetadataChinaIP = false, false
	s.YtdlpEnabled, s.YtdlpBilibiliRefresh, s.LxSourcesEnabled = false, false, false
	s.LastfmEnabled, s.ListenBrainzEnabled = false, false
	return s
}

// Close stops running scans, downloads, background rescans, source scripts, the scrobble
// sender and a running yt-dlp install, then closes the database.
func (a *App) Close() error {
	a.Scanner.Shutdown()
	a.Manage.CloseDownloads()
	a.Manage.CloseRescans()
	a.Scrobble.Close()
	a.Online.Close()
	a.Ytdlp.Close()
	return a.DB.Close()
}
