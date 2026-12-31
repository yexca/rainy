// Package config reads the RAINY_* environment variables: docs/architecture/contract.md §4.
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

type Config struct {
	Address      string
	Port         int
	DataDir      string
	MusicDir     string
	ScanInterval time.Duration
	ScanOnStart  bool
	FFmpegPath   string
	YtdlpPath    string
	LogLevel     string
	LogFormat    string
	SessionTTL   time.Duration
	TrustProxy   bool
	DevCORS      string
	Mode         string
	DevUser      string
	DevHosts     []string
	DemoContact  string

	BackupInterval  time.Duration
	BackupKeep      int
	BackupOnUpgrade bool
}

const (
	ModeProduction  = "production"
	ModeDevelopment = "development"
	ModeDemo        = "demo"
)

func (c *Config) Development() bool { return c.Mode == ModeDevelopment }

func (c *Config) Demo() bool { return c.Mode == ModeDemo }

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

func Load() (*Config, error) { return LoadFrom(os.LookupEnv) }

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
			// The value is not repeated: it may be a link with credentials.
			errs = append(errs, errors.New("RAINY_DEMO_CONTACT: want an email address or an http(s) link without a user name or password"))
		}
	}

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

func (c *Config) LoopbackAddress() bool { return isLoopbackAddress(c.Address) }

func isLoopbackAddress(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && a.Unmap().IsLoopback()
}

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

func ParseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "y", "t":
		return true, nil
	case "0", "false", "no", "off", "n", "f", "":
		return false, nil
	}
	return false, fmt.Errorf("invalid boolean %q", s)
}

func (c *Config) ListenAddr() string {
	addr := c.Address
	if strings.Contains(addr, ":") && !strings.HasPrefix(addr, "[") {
		addr = "[" + addr + "]"
	}
	return addr + ":" + strconv.Itoa(c.Port)
}

func (c *Config) DBPath() string { return filepath.Join(c.DataDir, "rainy.db") }

func (c *Config) CacheDir() string { return filepath.Join(c.DataDir, "cache") }

func (c *Config) ArtworkCacheDir() string { return filepath.Join(c.CacheDir(), "artwork") }

func (c *Config) TrashDir() string { return filepath.Join(c.DataDir, "trash") }

func (c *Config) TmpDir() string { return filepath.Join(c.DataDir, "tmp") }

func (c *Config) StagingDir() string { return filepath.Join(c.DataDir, "staging") }

func (c *Config) YtdlpDir() string { return filepath.Join(c.DataDir, "ytdlp") }

func (c *Config) SecretKeyPath() string { return filepath.Join(c.DataDir, "secret.key") }

func (c *Config) SetupCodePath() string { return filepath.Join(c.DataDir, "setup-code.txt") }

func (c *Config) EnsureDirs() error {
	for _, d := range []string{c.DataDir, c.CacheDir(), c.ArtworkCacheDir(), c.TrashDir(), c.TmpDir(), c.StagingDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", d, err)
		}
	}
	return nil
}
