// Package transcode runs ffmpeg and decides when a track is transcoded: docs/architecture/contract.md §5.10.
package transcode

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"rainy/internal/model"
)

const (
	FormatMP3  = "mp3"
	FormatOpus = "opus"
	FormatAAC  = "aac"
	FormatRaw  = "raw"
)

const (
	MinBitRate     = 32
	DefaultBitRate = 192
)

// libopus rejects more than 256 kbps for mono, and channel counts from tags are not reliable
// enough to decide per file.
var maxBitRate = map[string]int{FormatMP3: 320, FormatOpus: 256, FormatAAC: 320}

var ErrUnavailable = errors.New("transcode: ffmpeg is not available")

var ErrBusy = errors.New("transcode: too many streams are being transcoded")

var ErrUnsupportedFormat = errors.New("transcode: unsupported format")

const stderrLimit = 4 << 10

type Service struct {
	path string
	sem  chan struct{}

	mu        sync.Mutex
	checkedAt time.Time
	resolved  string
	version   string
}

const availabilityTTL = time.Minute

func New(ffmpegPath string) *Service {
	if strings.TrimSpace(ffmpegPath) == "" {
		ffmpegPath = "ffmpeg"
	}
	return &Service{path: ffmpegPath, sem: make(chan struct{}, maxStreams())}
}

func maxStreams() int { return min(max(runtime.NumCPU()*4, 16), 64) }

var slotWait = 5 * time.Second

func (s *Service) Path() string { return s.path }

func (s *Service) probe() (resolved, version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.checkedAt.IsZero() && time.Since(s.checkedAt) < availabilityTTL {
		return s.resolved, s.version
	}
	s.checkedAt = time.Now()
	s.resolved, s.version = "", ""
	p, err := exec.LookPath(s.path)
	if err != nil {
		return "", ""
	}
	s.resolved = p
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, "-hide_banner", "-version").Output()
	if err == nil {
		s.version = parseVersion(string(out))
	}
	return s.resolved, s.version
}

func parseVersion(out string) string {
	line, _, _ := strings.Cut(out, "\n")
	fields := strings.Fields(line)
	for i, f := range fields {
		if f == "version" && i+1 < len(fields) {
			return fields[i+1]
		}
	}
	return strings.TrimSpace(line)
}

func (s *Service) Available() bool {
	p, _ := s.probe()
	return p != ""
}

func (s *Service) Version() string {
	_, v := s.probe()
	return v
}

type Options struct {
	Format  string
	BitRate int
	Offset  float64
}

func IsFormat(f string) bool {
	_, ok := maxBitRate[f]
	return ok
}

func ClampBitRate(format string, kbps int) int {
	if kbps <= 0 {
		kbps = DefaultBitRate
	}
	hi, ok := maxBitRate[format]
	if !ok {
		hi = 320
	}
	return min(max(kbps, MinBitRate), hi)
}

func Args(inputPath string, o Options) ([]string, error) {
	if !IsFormat(o.Format) {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedFormat, o.Format)
	}
	br := strconv.Itoa(ClampBitRate(o.Format, o.BitRate)) + "k"
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if o.Offset > 0 {
		// Before -i: a fast seek in the demuxer.
		args = append(args, "-ss", strconv.FormatFloat(o.Offset, 'f', 3, 64))
	}
	args = append(args, "-i", inputURL(inputPath),
		"-map", "0:a:0", // not the embedded cover, a "video" stream
		"-vn", "-sn", "-dn",
		"-map_metadata", "-1",
	)
	switch o.Format {
	case FormatMP3:
		args = append(args, "-c:a", "libmp3lame", "-b:a", br, "-write_xing", "0", "-id3v2_version", "0", "-f", "mp3")
	case FormatOpus:
		args = append(args, "-c:a", "libopus", "-b:a", br, "-vbr", "on", "-ar", "48000", "-f", "ogg")
	case FormatAAC:
		args = append(args, "-c:a", "aac", "-b:a", br, "-f", "adts")
	}
	return append(args, "pipe:1"), nil
}

// An explicit file: URL keeps ffmpeg from reading a path as an option ("-x.flac") or another
// protocol ("concat:…", "http:…").
func inputURL(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return "file:" + p
}

func (s *Service) Stream(ctx context.Context, w io.Writer, inputPath string, o Options) error {
	args, err := Args(inputPath, o)
	if err != nil {
		return err
	}
	bin, _ := s.probe()
	if bin == "" {
		return ErrUnavailable
	}
	if s.sem != nil {
		wait := time.NewTimer(slotWait)
		select {
		case s.sem <- struct{}{}:
			wait.Stop()
			defer func() { <-s.sem }()
		case <-wait.C:
			return ErrBusy
		case <-ctx.Done():
			wait.Stop()
			return ctx.Err()
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = 5 * time.Second
	stderr := &tailBuffer{limit: stderrLimit}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("transcode: stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("transcode: starting ffmpeg: %w", err)
	}

	_, copyErr := io.Copy(w, stdout)
	if copyErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()

	switch {
	case copyErr != nil:
		return fmt.Errorf("transcode: writing output: %w", copyErr)
	case waitErr != nil:
		if err := ctx.Err(); err != nil {
			return err
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return fmt.Errorf("transcode: ffmpeg: %w", waitErr)
		}
		return fmt.Errorf("transcode: ffmpeg: %w: %s", waitErr, msg)
	}
	return nil
}

type tailBuffer struct {
	mu    sync.Mutex
	limit int
	buf   bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(p)
	if len(p) > t.limit {
		p = p[len(p)-t.limit:]
	}
	if over := t.buf.Len() + len(p) - t.limit; over > 0 {
		t.buf.Next(over)
	}
	t.buf.Write(p)
	return n, nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

func ContentType(format string) string {
	switch format {
	case FormatMP3:
		return "audio/mpeg"
	case FormatOpus:
		return "audio/ogg"
	case FormatAAC:
		return "audio/aac"
	}
	return "application/octet-stream"
}

func Suffix(format string) string {
	switch format {
	case FormatMP3, FormatOpus, FormatAAC:
		return format
	}
	return ""
}

var losslessSuffixes = map[string]bool{
	"flac": true, "wav": true, "aif": true, "aiff": true, "ape": true, "wv": true,
	"alac": true, "dsf": true, "dff": true, "tta": true,
}

var (
	losslessCodecs = []string{"flac", "alac", "pcm", "wav", "aiff", "ape", "monkey", "wavpack", "tta", "dsd"}
	lossyCodecs    = []string{"aac", "mp3", "mpeg", "vorbis", "opus", "speex", "musepack", "mpc"}
)

func IsLossless(t *model.Track) bool {
	if losslessSuffixes[strings.ToLower(t.Suffix)] {
		return true
	}
	codec := strings.ToLower(t.Codec)
	for _, c := range losslessCodecs {
		if strings.Contains(codec, c) {
			return true
		}
	}
	for _, c := range lossyCodecs {
		if strings.Contains(codec, c) {
			return false
		}
	}
	return t.BitDepth > 0
}

func sameFormat(t *model.Track, f string) bool {
	suffix, codec := strings.ToLower(t.Suffix), strings.ToLower(t.Codec)
	switch f {
	case FormatMP3:
		return suffix == "mp3"
	case FormatOpus:
		return suffix == "opus" || (suffix == "ogg" || suffix == "oga") && strings.Contains(codec, "opus")
	case FormatAAC:
		return suffix == "aac" || (suffix == "m4a" || suffix == "mp4" || suffix == "m4b") && strings.Contains(codec, "aac")
	}
	return false
}

func Decide(t *model.Track, requestedFormat string, maxBitRate int, defFormat string, defBitRate int) (format string, bitRate int, transcode bool) {
	req := strings.ToLower(strings.TrimSpace(requestedFormat))
	if req == FormatRaw || t == nil {
		return FormatRaw, 0, false
	}
	if maxBitRate < 0 {
		maxBitRate = 0
	}
	if IsFormat(req) {
		if sameFormat(t, req) && (maxBitRate == 0 || (t.Bitrate > 0 && t.Bitrate <= maxBitRate)) {
			return FormatRaw, 0, false
		}
		br := maxBitRate
		if br == 0 {
			br = defBitRate
		}
		return req, ClampBitRate(req, br), true
	}
	if maxBitRate > 0 && (IsLossless(t) || t.Bitrate > maxBitRate) {
		f := strings.ToLower(defFormat)
		if !IsFormat(f) {
			f = FormatMP3
		}
		return f, ClampBitRate(f, maxBitRate), true
	}
	return FormatRaw, 0, false
}
