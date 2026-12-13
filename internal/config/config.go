// Package config loads Rainy's process configuration from RAINY_* environment variables.
//
// Runtime-editable settings (scan interval, transcoding defaults, …) live in the database
// (see model.Settings); this package only covers what must be known before the database is
// opened, plus defaults for those settings.
package config

import (
	"errors"
	"fmt"
	"math"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config is the process configuration. All paths are absolute after Load.
type Config struct {
	Address      string        // listen address (RAINY_ADDRESS)
	Port         int           // listen port (RAINY_PORT)
	DataDir      string        // DB, secret key, caches, trash (RAINY_DATA_DIR)
	MusicDir     string        // demo-mode library root (RAINY_MUSIC_DIR)
	ScanInterval time.Duration // default for settings.scanInterval; 0 disables (RAINY_SCAN_INTERVAL)
	ScanOnStart  bool          // default for settings.scanOnStart (RAINY_SCAN_ON_START)
	FFmpegPath   string        // ffmpeg binary (RAINY_FFMPEG_PATH)
	YtdlpPath    string        // operator-managed yt-dlp binary; "" = Rainy installs it in YtdlpDir (RAINY_YTDLP_PATH)
	LogLevel     string        // debug|info|warn|error (RAINY_LOG_LEVEL)
	LogFormat    string        // text|json (RAINY_LOG_FORMAT)
	SessionTTL   time.Duration // sliding web session lifetime (RAINY_SESSION_TTL)
	TrustProxy   bool          // honour X-Forwarded-For / X-Real-IP (RAINY_TRUST_PROXY)
	DevCORS      string        // extra allowed origin for /api in development (RAINY_DEV_CORS)
	Mode         string        // ModeProduction, ModeDevelopment or ModeDemo (RAINY_MODE)
	DevUser      string        // account development mode signs requests in as (RAINY_DEV_USER)
	DevHosts     []string      // host names development mode serves besides localhost and IP addresses; lower case, no port (RAINY_DEV_HOSTS)
	DemoContact  string        // email address or http(s) link demo mode shows for copyright requests (RAINY_DEMO_CONTACT)

	// BackupInterval is the age after which the server snapshots the database again; 0
	// disables scheduled snapshots (RAINY_BACKUP_INTERVAL).
	BackupInterval  time.Duration
	BackupKeep      int  // scheduled snapshots kept (RAINY_BACKUP_KEEP)
	BackupOnUpgrade bool // snapshot before pending migrations run (RAINY_BACKUP_ON_UPGRADE)
}

// Runtime modes (RAINY_MODE).
const (
	// ModeProduction requires a session or API key for the native API.
	ModeProduction = "production"
	// ModeDevelopment signs native API requests without a valid session in as DevUser. It is
	// meant for a local preview only and must never run on a reachable server. It serves only
	// requests for localhost, an IP address or one of DevHosts (DNS rebinding).
	ModeDevelopment = "development"
	// ModeDemo is a public read-only showcase: every request is the built-in demo account,
	// no one can sign in, and writes and outbound requests are refused.
	ModeDemo = "demo"
)

// Development reports whether the server runs in development mode.
func (c *Config) Development() bool { return c.Mode == ModeDevelopment }

// Demo reports whether the server runs in demo mode.
func (c *Config) Demo() bool { return c.Mode == ModeDemo }

// Default returns the configuration used when no environment variable is set
// (paths are still relative; Load makes them absolute).
func Default() *Config {
	return &Config{
		Address:      "0.0.0.0",
		Port:         7650,
		DataDir:      "./config",
		MusicDir:     "./data",
		ScanInterval: 0,
		ScanOnStart:  false,
		FFmpegPath:   "ffmpeg",
		LogLevel:     "info",
		LogFormat:    "text",
		SessionTTL:   720 * time.Hour,
		Mode:         ModeProduction,
		DevUser:      "dev",

		BackupInterval:  24 * time.Hour,
		BackupKeep:      7,
		BackupOnUpgrade: true,
	}
}

// Load reads the configuration from the process environment.
func Load() (*Config, error) { return LoadFrom(os.LookupEnv) }

// LoadFrom reads the configuration using lookup (os.LookupEnv-compatible); useful for tests.
func LoadFrom(lookup func(string) (string, bool)) (*Config, error) {
	c := Default()
	var errs []error
	get := func(key string) (string, bool) {
		v, ok := lookup(key)
		if !ok {
			return "", false
		}
		v = strings.TrimSpace(v)
		return v, v != ""
	}

	addressSet := false
	if v, ok := get("RAINY_ADDRESS"); ok {
		c.Address = v
		addressSet = true
	}
	if v, ok := get("RAINY_PORT"); ok {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("RAINY_PORT: invalid port %q", v))
		} else {
			c.Port = p
		}
	}
	if v, ok := get("RAINY_DATA_DIR"); ok {
		c.DataDir = v
	}
	if v, ok := get("RAINY_MUSIC_DIR"); ok {
		c.MusicDir = v
	}
	if v, ok := get("RAINY_SCAN_INTERVAL"); ok {
		d, err := ParseDuration(v)
		if err != nil || d < 0 {
			errs = append(errs, fmt.Errorf("RAINY_SCAN_INTERVAL: invalid duration %q", v))
		} else {
			c.ScanInterval = d
		}
	}
	if v, ok := get("RAINY_SCAN_ON_START"); ok {
		b, err := ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("RAINY_SCAN_ON_START: %w", err))
		} else {
			c.ScanOnStart = b
		}
	}
	if v, ok := get("RAINY_BACKUP_INTERVAL"); ok {
		d, err := ParseDuration(v)
		if err != nil || d < 0 || (d > 0 && d < time.Hour) {
			errs = append(errs, fmt.Errorf("RAINY_BACKUP_INTERVAL: invalid duration %q (0 or at least 1h)", v))
		} else {
			c.BackupInterval = d
		}
	}
	if v, ok := get("RAINY_BACKUP_KEEP"); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			errs = append(errs, fmt.Errorf("RAINY_BACKUP_KEEP: invalid count %q (1 to 100)", v))
		} else {
			c.BackupKeep = n
		}
	}
	if v, ok := get("RAINY_BACKUP_ON_UPGRADE"); ok {
		b, err := ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("RAINY_BACKUP_ON_UPGRADE: %w", err))
		} else {
			c.BackupOnUpgrade = b
		}
	}
	if v, ok := get("RAINY_FFMPEG_PATH"); ok {
		c.FFmpegPath = v
	}
	if v, ok := get("RAINY_YTDLP_PATH"); ok {
		c.YtdlpPath = v
	}
	if v, ok := get("RAINY_LOG_LEVEL"); ok {
		v = strings.ToLower(v)
		switch v {
		case "debug", "info", "warn", "error":
			c.LogLevel = v
		case "warning":
			c.LogLevel = "warn"
		default:
			errs = append(errs, fmt.Errorf("RAINY_LOG_LEVEL: invalid level %q (debug|info|warn|error)", v))
		}
	}
	if v, ok := get("RAINY_LOG_FORMAT"); ok {
		v = strings.ToLower(v)
		switch v {
		case "text", "json":
			c.LogFormat = v
		default:
			errs = append(errs, fmt.Errorf("RAINY_LOG_FORMAT: invalid format %q (text|json)", v))
		}
	}
	if v, ok := get("RAINY_SESSION_TTL"); ok {
		d, err := ParseDuration(v)
		if err != nil || d < time.Minute {
			errs = append(errs, fmt.Errorf("RAINY_SESSION_TTL: invalid duration %q (minimum 1m)", v))
		} else {
			c.SessionTTL = d
		}
	}
	if v, ok := get("RAINY_TRUST_PROXY"); ok {
		b, err := ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("RAINY_TRUST_PROXY: %w", err))
		} else {
			c.TrustProxy = b
		}
	}
	if v, ok := get("RAINY_DEV_CORS"); ok {
		c.DevCORS = strings.TrimRight(v, "/")
	}
	if v, ok := get("RAINY_MODE"); ok {
		v = strings.ToLower(v)
		switch v {
		case ModeProduction, ModeDevelopment, ModeDemo:
			c.Mode = v
		default:
			errs = append(errs, fmt.Errorf("RAINY_MODE: invalid mode %q (production|development|demo)", v))
		}
	}
	if v, ok := get("RAINY_DEV_USER"); ok {
		c.DevUser = v
	}
	if v, ok := get("RAINY_DEV_HOSTS"); ok {
		for _, h := range strings.Split(v, ",") {
			h = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
			if h == "" {
				continue
			}
			if !validHostName(h) {
				errs = append(errs, fmt.Errorf("RAINY_DEV_HOSTS: invalid host name %q (a name such as rainy.example.com, without a scheme, port or wildcard)", h))
				continue
			}
			c.DevHosts = append(c.DevHosts, h)
		}
	}
	if v, ok := get("RAINY_DEMO_CONTACT"); ok {
		if validContact(v) {
			c.DemoContact = v
		} else {
			// The rejected value is not repeated: it may be a link with credentials.
			errs = append(errs, errors.New("RAINY_DEMO_CONTACT: want an email address or an http(s) link without a user name or password"))
		}
	}

	// Development mode removes authentication on /api, so it listens on loopback unless
	// RAINY_ADDRESS says otherwise (the development container binds every interface and
	// publishes the port on the host's loopback only).
	if c.Development() && !addressSet {
		c.Address = "127.0.0.1"
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	var err error
	if c.DataDir, err = filepath.Abs(c.DataDir); err != nil {
		return nil, fmt.Errorf("RAINY_DATA_DIR: %w", err)
	}
	if c.MusicDir, err = filepath.Abs(c.MusicDir); err != nil {
		return nil, fmt.Errorf("RAINY_MUSIC_DIR: %w", err)
	}
	return c, nil
}

// validContact reports whether v is a bare email address or an http(s) link without
// credentials: the web app renders it as a mailto: or web link.
func validContact(v string) bool {
	if len(v) > 2048 {
		return false
	}
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		u, err := url.Parse(v)
		return err == nil && u.Host != "" && u.User == nil
	}
	a, err := mail.ParseAddress(v)
	return err == nil && a.Name == "" && a.Address == v && len(v) <= 254
}

// validHostName reports whether h (lower case, no trailing dot) is a DNS host name: dot-separated
// labels of letters, digits, '-' and '_', each 1 to 63 bytes, at most 253 bytes in all.
func validHostName(h string) bool {
	if len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
				return false
			}
		}
	}
	return true
}

// LoopbackAddress reports whether the listen address is the local loopback interface.
func (c *Config) LoopbackAddress() bool { return isLoopbackAddress(c.Address) }

// isLoopbackAddress reports whether host names the local loopback interface.
func isLoopbackAddress(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && a.Unmap().IsLoopback()
}

// ParseDuration parses a Go duration, additionally accepting "0" and a "d" (day) unit
// such as "7d" or "1d12h".
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "0" {
		return 0, nil
	}
	if i := strings.IndexByte(s, 'd'); i > 0 {
		days, err := strconv.ParseInt(s[:i], 10, 64)
		const maxDays = math.MaxInt64 / int64(24*time.Hour)
		if err != nil || days < -maxDays || days > maxDays {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		d := time.Duration(days) * 24 * time.Hour
		if rest := s[i+1:]; rest != "" {
			r, err := time.ParseDuration(rest)
			if err != nil {
				return 0, fmt.Errorf("invalid duration %q", s)
			}
			if (r > 0 && d > time.Duration(math.MaxInt64)-r) || (r < 0 && d < time.Duration(math.MinInt64)-r) {
				return 0, fmt.Errorf("invalid duration %q", s)
			}
			d += r
		}
		return d, nil
	}
	return time.ParseDuration(s)
}

// ParseBool accepts 1/0, true/false, yes/no, on/off (case-insensitive).
func ParseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "y", "t":
		return true, nil
	case "0", "false", "no", "off", "n", "f", "":
		return false, nil
	}
	return false, fmt.Errorf("invalid boolean %q", s)
}

// ListenAddr returns "address:port" suitable for http.Server.Addr.
func (c *Config) ListenAddr() string {
	addr := c.Address
	if strings.Contains(addr, ":") && !strings.HasPrefix(addr, "[") {
		addr = "[" + addr + "]" // IPv6 literal
	}
	return addr + ":" + strconv.Itoa(c.Port)
}

// DBPath is the SQLite database file.
func (c *Config) DBPath() string { return filepath.Join(c.DataDir, "rainy.db") }

// CacheDir is the root of all caches.
func (c *Config) CacheDir() string { return filepath.Join(c.DataDir, "cache") }

// ArtworkCacheDir holds resized cover images.
func (c *Config) ArtworkCacheDir() string { return filepath.Join(c.CacheDir(), "artwork") }

// TrashDir holds deleted files as <TrashDir>/<libraryId>/<original relative path>.
func (c *Config) TrashDir() string { return filepath.Join(c.DataDir, "trash") }

// TmpDir is the upload staging directory.
func (c *Config) TmpDir() string { return filepath.Join(c.DataDir, "tmp") }

// StagingDir holds downloads waiting for review before they are imported, one directory
// per item (<StagingDir>/<id>/).
func (c *Config) StagingDir() string { return filepath.Join(c.DataDir, "staging") }

// YtdlpDir holds the yt-dlp binary Rainy installs, its cache and the encrypted cookies.
func (c *Config) YtdlpDir() string { return filepath.Join(c.DataDir, "ytdlp") }

// SecretKeyPath is the 32-byte secret key file (AES key for stored passwords).
func (c *Config) SecretKeyPath() string { return filepath.Join(c.DataDir, "secret.key") }

// SetupCodePath holds the first-run setup code while no user exists.
func (c *Config) SetupCodePath() string { return filepath.Join(c.DataDir, "setup-code.txt") }

// EnsureDirs creates the data directory layout.
func (c *Config) EnsureDirs() error {
	for _, d := range []string{c.DataDir, c.CacheDir(), c.ArtworkCacheDir(), c.TrashDir(), c.TmpDir(), c.StagingDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", d, err)
		}
	}
	return nil
}
