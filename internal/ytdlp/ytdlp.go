// Package ytdlp downloads audio from YouTube, bilibili and SoundCloud: docs/architecture/contract.md §5.14.
package ytdlp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalid             = errors.New("invalid input")
	ErrNotInstalled        = errors.New("yt-dlp is not installed")
	ErrUnmanaged           = errors.New("yt-dlp is managed by the server administrator (RAINY_YTDLP_PATH); update it there")
	ErrBusy                = errors.New("yt-dlp is already being installed")
	ErrUpstream            = errors.New("upstream error")
	ErrUnsupportedPlatform = errors.New("unsupported platform")
	ErrNoFFmpeg            = errors.New("ffmpeg is not installed; yt-dlp needs it to extract audio")
	ErrPlaylist            = errors.New("the link is a playlist; turn on Whole playlist to download it")
)

type Cipher interface {
	Encrypt(plain string) (string, error)
	Decrypt(enc string) (string, error)
}

type Options struct {
	Dir             string
	TmpDir          string
	BinaryPath      string
	FFmpegPath      string
	Cipher          Cipher
	Client          *http.Client
	UserAgent       string
	BilibiliRefresh func(ctx context.Context) bool
	BilibiliClient  *http.Client
}

type InstallState struct {
	Running    bool   `json:"running"`
	Error      string `json:"error"`
	FinishedAt int64  `json:"finishedAt"`
}

type Status struct {
	Managed   bool         `json:"managed"`
	Installed bool         `json:"installed"`
	Version   string       `json:"version"`
	Error     string       `json:"error"`
	Latest    string       `json:"latest"`
	CheckedAt int64        `json:"checkedAt"`
	Asset     string       `json:"asset"`
	JSRuntime string       `json:"jsRuntime"`
	FFmpeg    bool         `json:"ffmpeg"`
	Install   InstallState `json:"install"`
}

type Service struct {
	opt    Options
	client *http.Client
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu        sync.Mutex
	ver       versionCache
	latest    string
	checkedAt int64
	install   InstallState

	cookieMu sync.Mutex

	// Lock order: biliMu, qrMu, cookieMu.
	biliClient   *http.Client
	biliPassport string
	biliWWW      string
	biliMu       sync.Mutex // storing a QR sign-in and renewing it exclude each other
	qrStart      sync.Mutex
	qrMu         sync.Mutex
	qrPoll       time.Duration
	qr           biliQR
}

type versionCache struct {
	path    string
	size    int64
	mod     time.Time
	version string
	err     error
}

func New(opt Options) *Service {
	if opt.Client == nil {
		opt.Client = newHTTPClient()
	}
	if opt.UserAgent == "" {
		opt.UserAgent = "Rainy"
	}
	ctx, cancel := context.WithCancel(context.Background())
	if opt.BilibiliClient == nil {
		opt.BilibiliClient = newBiliClient()
	}
	s := &Service{opt: opt, client: opt.Client, ctx: ctx, cancel: cancel,
		biliClient: opt.BilibiliClient, biliPassport: biliPassportBase, biliWWW: biliWWWBase, qrPoll: biliQRPollEvery}
	for _, pattern := range []string{filepath.Join(opt.TmpDir, "ytdlp-*"), filepath.Join(opt.Dir, ".yt-dlp-download-*")} {
		if stale, _ := filepath.Glob(pattern); len(stale) > 0 {
			for _, p := range stale {
				_ = os.RemoveAll(p)
			}
		}
	}
	if opt.BilibiliRefresh != nil {
		s.wg.Add(1)
		go s.refreshLoop()
	}
	return s
}

func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

func (s *Service) Managed() bool { return s.opt.BinaryPath == "" }

func (s *Service) binaryPath() string {
	if !s.Managed() {
		return s.opt.BinaryPath
	}
	name := "yt-dlp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(s.opt.Dir, name)
}

func (s *Service) binary(ctx context.Context) (string, string, error) {
	p := s.binaryPath()
	if !s.Managed() && !strings.ContainsAny(p, `/\`) {
		lp, err := exec.LookPath(p)
		if err != nil {
			return "", "", ErrNotInstalled
		}
		p = lp
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return "", "", ErrNotInstalled
	}
	s.mu.Lock()
	c := s.ver
	s.mu.Unlock()
	if c.path == p && c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
		return p, c.version, c.err
	}
	v, err := s.probe(ctx, p)
	if err != nil {
		err = fmt.Errorf("yt-dlp cannot run: %w", err)
	}
	s.mu.Lock()
	s.ver = versionCache{path: p, size: fi.Size(), mod: fi.ModTime(), version: v, err: err}
	s.mu.Unlock()
	return p, v, err
}

func (s *Service) forgetVersion() {
	s.mu.Lock()
	s.ver = versionCache{}
	s.mu.Unlock()
}

func (s *Service) probe(ctx context.Context, bin string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	work, err := s.workDir("ytdlp-probe-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(work) }()
	cmd := exec.CommandContext(ctx, bin, "--ignore-config", "--no-plugin-dirs", "--version")
	cmd.Dir = work
	cmd.Env = childEnv(work)
	cmd.WaitDelay = waitDelay
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	setProcessGroup(cmd)
	if err = cmd.Start(); err != nil {
		return "", err
	}
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			t := time.NewTimer(waitDelay)
			defer t.Stop()
			select {
			case <-t.C:
				killProcessGroup(cmd)
			case <-finished:
			}
		case <-finished:
		}
	}()
	err = cmd.Wait()
	close(finished)
	killProcessGroup(cmd)
	if err != nil {
		if msg := lastLine(stderr.String()); msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	v := strings.TrimSpace(out.String())
	if !tagPattern.MatchString(v) {
		return "", fmt.Errorf("unexpected version output %q", truncate(v, 60))
	}
	return v, nil
}

func (s *Service) workDir(pattern string) (string, error) {
	if err := os.MkdirAll(s.opt.TmpDir, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(s.opt.TmpDir, pattern)
}

// An allowlist: the server's secrets must not reach yt-dlp or a site's scripts.
func childEnv(tmp string) []string {
	env := make([]string, 0, 20)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		u := strings.ToUpper(k)
		switch {
		case u == "PATH" || u == "HOME" || u == "USERPROFILE" ||
			u == "SYSTEMROOT" || u == "COMSPEC" || u == "PATHEXT" || u == "WINDIR" ||
			u == "LANG" || strings.HasPrefix(u, "LC_") ||
			u == "SSL_CERT_FILE" || u == "SSL_CERT_DIR" ||
			u == "REQUESTS_CA_BUNDLE" || u == "CURL_CA_BUNDLE" ||
			u == "HTTP_PROXY" || u == "HTTPS_PROXY" || u == "ALL_PROXY" || u == "NO_PROXY" ||
			strings.HasPrefix(u, "XDG_"):
			env = append(env, kv)
		}
	}
	return append(env, "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp, "PYTHONIOENCODING=utf-8")
}

// The status JSON must not name host paths.
func safeError(err error) string {
	if err == nil {
		return ""
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return fmt.Sprintf("filesystem error (%s): %v", pe.Op, pe.Err)
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return fmt.Sprintf("filesystem error (%s): %v", le.Op, le.Err)
	}
	return err.Error()
}

func (s *Service) Status(ctx context.Context) Status {
	st := Status{Managed: s.Managed()}
	if a, err := platformAsset(); err == nil {
		st.Asset = a
	}
	_, v, err := s.binary(ctx)
	switch {
	case errors.Is(err, ErrNotInstalled):
	case err != nil:
		st.Error = safeError(err)
	default:
		st.Installed, st.Version = true, v
	}
	st.JSRuntime, _ = jsRuntime()
	_, ffErr := s.ffmpeg()
	st.FFmpeg = ffErr == nil
	s.mu.Lock()
	st.Latest, st.CheckedAt, st.Install = s.latest, s.checkedAt, s.install
	s.mu.Unlock()
	return st
}

func (s *Service) Ready(ctx context.Context) error {
	if _, _, err := s.binary(ctx); err != nil {
		return err
	}
	_, err := s.ffmpeg()
	return err
}

func (s *Service) ffmpeg() (string, error) {
	name := s.opt.FFmpegPath
	if name == "" {
		name = "ffmpeg"
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", ErrNoFFmpeg
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return p, nil
}

func jsRuntime() (name, path string) {
	for _, c := range []struct{ name, bin string }{{"deno", "deno"}, {"node", "node"}, {"quickjs", "qjs"}} {
		if p, err := exec.LookPath(c.bin); err == nil {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
			return c.name, p
		}
	}
	return "", ""
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return truncate(strings.TrimSpace(lines[len(lines)-1]), 300)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
