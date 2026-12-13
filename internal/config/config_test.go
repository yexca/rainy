package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestLoadDefaults(t *testing.T) {
	c, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 7650 || c.Address != "0.0.0.0" || c.ScanInterval != 0 || c.ScanOnStart ||
		c.FFmpegPath != "ffmpeg" || c.LogLevel != "info" || c.LogFormat != "text" ||
		c.SessionTTL != 720*time.Hour || c.TrustProxy || c.DevCORS != "" || c.Mode != ModeProduction ||
		c.Development() || c.Demo() || c.DevUser != "dev" || c.BackupInterval != 24*time.Hour || c.BackupKeep != 7 ||
		!c.BackupOnUpgrade {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if !filepath.IsAbs(c.DataDir) || !filepath.IsAbs(c.MusicDir) {
		t.Fatalf("paths must be absolute: %q %q", c.DataDir, c.MusicDir)
	}
	configDir, _ := filepath.Abs("./config")
	musicDir, _ := filepath.Abs("./data")
	if c.DataDir != configDir || c.MusicDir != musicDir {
		t.Fatalf("state and music defaults must be separate: %q %q", c.DataDir, c.MusicDir)
	}
	if c.ListenAddr() != "0.0.0.0:7650" {
		t.Fatalf("ListenAddr = %q", c.ListenAddr())
	}
	if filepath.Base(c.DBPath()) != "rainy.db" || filepath.Dir(c.ArtworkCacheDir()) != c.CacheDir() {
		t.Fatal("bad derived paths")
	}
}

func TestLoadOverrides(t *testing.T) {
	dir := t.TempDir()
	c, err := LoadFrom(env(map[string]string{
		"RAINY_ADDRESS": "::1", "RAINY_PORT": "8080", "RAINY_DATA_DIR": dir, "RAINY_MUSIC_DIR": dir,
		"RAINY_SCAN_INTERVAL": "0", "RAINY_SCAN_ON_START": "false", "RAINY_FFMPEG_PATH": "/usr/bin/ffmpeg",
		"RAINY_LOG_LEVEL": "DEBUG", "RAINY_LOG_FORMAT": "json", "RAINY_SESSION_TTL": "7d",
		"RAINY_TRUST_PROXY": "1", "RAINY_DEV_CORS": "http://localhost:5173/",
		"RAINY_MODE": "Development", "RAINY_DEV_USER": "preview", "RAINY_BACKUP_INTERVAL": "0", "RAINY_BACKUP_KEEP": "3", "RAINY_BACKUP_ON_UPGRADE": "off",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8080 || c.ScanInterval != 0 || c.ScanOnStart || c.LogLevel != "debug" || c.LogFormat != "json" ||
		c.SessionTTL != 7*24*time.Hour || !c.TrustProxy || c.DevCORS != "http://localhost:5173" || c.DataDir != dir ||
		!c.Development() || c.DevUser != "preview" || c.BackupInterval != 0 || c.BackupKeep != 3 || c.BackupOnUpgrade {
		t.Fatalf("unexpected: %+v", c)
	}
	if c.ListenAddr() != "[::1]:8080" {
		t.Fatalf("ListenAddr = %q", c.ListenAddr())
	}
}

// RAINY_DEV_HOSTS is compared with request Host names, so it holds bare lower-case names.
func TestLoadDevHosts(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir(), "RAINY_DEV_HOSTS": " Rainy.TEST, ,dev-box.example.com. "}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.DevHosts, "|") != "rainy.test|dev-box.example.com" {
		t.Fatalf("DevHosts = %q", c.DevHosts)
	}
	for _, v := range []string{"http://rainy.test", "rainy.test:7650", "*.example.com", "rainy test", "a..example.com", "[::1]"} {
		if _, err := LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir(), "RAINY_DEV_HOSTS": v})); err == nil ||
			!strings.Contains(err.Error(), "RAINY_DEV_HOSTS") {
			t.Errorf("%q: err = %v, want a RAINY_DEV_HOSTS error", v, err)
		}
	}
}

func TestLoadDemoMode(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir(), "RAINY_MODE": "DEMO"}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Demo() || c.Development() {
		t.Fatalf("mode %q: Demo() = %v, Development() = %v", c.Mode, c.Demo(), c.Development())
	}
}

// The demo contact is rendered as a mailto: or web link, so nothing else is accepted.
func TestLoadDemoContact(t *testing.T) {
	withUser := strings.Replace("https://example.com", "://", "://someone@", 1)
	for _, v := range []string{"copyright@example.com", "https://example.com/contact", "http://example.org"} {
		c, err := LoadFrom(env(map[string]string{"RAINY_DEMO_CONTACT": v}))
		if err != nil || c.DemoContact != v {
			t.Errorf("%q: contact %q, err %v", v, c.DemoContact, err)
		}
	}
	for _, v := range []string{"javascript:alert(1)", "Name <a@example.com>", "mailto:a@example.com", withUser, "ftp://example.com", "not an address"} {
		if _, err := LoadFrom(env(map[string]string{"RAINY_DEMO_CONTACT": v})); err == nil || !strings.Contains(err.Error(), "RAINY_DEMO_CONTACT") {
			t.Errorf("%q: err %v, want a RAINY_DEMO_CONTACT error", v, err)
		}
	}
	// The error goes to the logs: a rejected link with credentials is not repeated.
	secret := strings.Replace("https://example.com", "://", "://someone:synthetic-secret@", 1)
	if _, err := LoadFrom(env(map[string]string{"RAINY_DEMO_CONTACT": secret})); err == nil || strings.Contains(err.Error(), "synthetic-secret") {
		t.Errorf("err %v repeats the rejected value", err)
	}
}

func TestLoadErrors(t *testing.T) {
	_, err := LoadFrom(env(map[string]string{
		"RAINY_PORT": "99999", "RAINY_SCAN_INTERVAL": "soon", "RAINY_LOG_LEVEL": "loud", "RAINY_TRUST_PROXY": "maybe",
		"RAINY_MODE": "dev", "RAINY_BACKUP_INTERVAL": "30m", "RAINY_BACKUP_KEEP": "0", "RAINY_BACKUP_ON_UPGRADE": "later",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"RAINY_PORT", "RAINY_SCAN_INTERVAL", "RAINY_LOG_LEVEL", "RAINY_TRUST_PROXY", "RAINY_MODE", "RAINY_BACKUP_INTERVAL", "RAINY_BACKUP_KEEP", "RAINY_BACKUP_ON_UPGRADE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"0": 0, "1h": time.Hour, "90m": 90 * time.Minute, "2d": 48 * time.Hour, "1d12h": 36 * time.Hour,
	} {
		got, err := ParseDuration(in)
		if err != nil || got != want {
			t.Errorf("ParseDuration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"x", "1x", "d", "1dq", "106752d", "999999999d"} {
		if _, err := ParseDuration(in); err == nil {
			t.Errorf("ParseDuration(%q) should fail", in)
		}
	}
}

func TestDevelopmentModeDefaultsToLoopback(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir(), "RAINY_MODE": "development"}))
	if err != nil {
		t.Fatalf("default dev mode: %v", err)
	}
	if c.Address != "127.0.0.1" || !c.LoopbackAddress() {
		t.Fatalf("dev mode default address = %q, want 127.0.0.1", c.Address)
	}
	// An explicit address is honoured: the development container binds every interface.
	c, err = LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir(), "RAINY_MODE": "development", "RAINY_ADDRESS": "0.0.0.0"}))
	if err != nil || c.Address != "0.0.0.0" || c.LoopbackAddress() {
		t.Fatalf("explicit dev address: %+v, %v", c, err)
	}
	if c, err = LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir(), "RAINY_MODE": "development", "RAINY_ADDRESS": "::1"})); err != nil || !c.LoopbackAddress() {
		t.Fatalf("dev mode ::1: %+v, %v", c, err)
	}
	// Production keeps listening on every interface by default.
	if c, err = LoadFrom(env(map[string]string{"RAINY_DATA_DIR": t.TempDir()})); err != nil || c.Address != "0.0.0.0" {
		t.Fatalf("production default address: %+v, %v", c, err)
	}
}
