package transcode

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rainy/internal/model"
)

type Loudness struct {
	Integrated float64
	Peak       float64
	Sound      model.SoundSpan
}

const SilenceLUFS = -70

var errNoSummary = errors.New("no loudness summary")

func LoudnessArgs(inputPath string) []string {
	return []string{
		"-hide_banner", "-nostats", "-loglevel", "info", "-nostdin",
		"-threads", "1", "-filter_threads", "1",
		"-protocol_whitelist", "file", "-i", inputURL(inputPath),
		"-map", "0:a:0", "-vn", "-sn", "-dn",
		// framelog=verbose keeps the per-frame lines out of the info log.
		"-af", "ebur128=peak=true:framelog=verbose:metadata=1,ametadata=mode=print:key=" + momentaryKey + ":file=-",
		"-f", "null", "-",
	}
}

func (s *Service) Loudness(ctx context.Context, inputPath string) (Loudness, error) {
	bin, _ := s.probe()
	if bin == "" {
		return Loudness{}, ErrUnavailable
	}
	cmd := exec.CommandContext(ctx, bin, LoudnessArgs(inputPath)...)
	cmd.WaitDelay = 5 * time.Second
	stderr := &tailBuffer{limit: stderrLimit}
	cmd.Stderr = stderr
	frames := &momentary{}
	cmd.Stdout = frames
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Loudness{}, ctx.Err()
		}
		return Loudness{}, fmt.Errorf("transcode: measuring loudness: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	l, ok := parseLoudness(stderr.String())
	if !ok {
		return Loudness{}, fmt.Errorf("transcode: measuring loudness: %w", errNoSummary)
	}
	l.Sound = soundSpan(frames.values, l.Integrated)
	return l, nil
}

var (
	integratedRe = regexp.MustCompile(`(?m)^\s*I:\s+(-?[0-9.]+|-inf)\s+LUFS`)
	peakRe       = regexp.MustCompile(`(?m)^\s*Peak:\s+(-?[0-9.]+|-inf)\s+dBFS`)
)

func parseLoudness(out string) (Loudness, bool) {
	i := strings.LastIndex(out, "Summary:")
	if i < 0 {
		return Loudness{}, false
	}
	integrated, ok1 := parseLevel(integratedRe, out[i:])
	peak, ok2 := parseLevel(peakRe, out[i:])
	if !ok1 || !ok2 {
		return Loudness{}, false
	}
	return Loudness{Integrated: max(integrated, SilenceLUFS), Peak: math.Pow(10, peak/20)}, true
}

func parseLevel(re *regexp.Regexp, s string) (float64, bool) {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	if m[1] == "-inf" {
		return math.Inf(-1), true
	}
	f, err := strconv.ParseFloat(m[1], 64)
	return f, err == nil
}
