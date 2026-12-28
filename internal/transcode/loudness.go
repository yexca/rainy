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

// Loudness is the EBU R 128 measurement of a file's first audio stream.
type Loudness struct {
	Integrated float64 // LUFS; SilenceLUFS for silence
	Peak       float64 // true peak, 1 = full scale
	Sound      model.SoundSpan
}

// SilenceLUFS is the measurement floor: nothing in the file passed the R 128 gate.
const SilenceLUFS = -70

// errNoSummary means ffmpeg succeeded without printing a measurement.
var errNoSummary = errors.New("no loudness summary")

// LoudnessArgs returns the ffmpeg arguments that measure inputPath: the audio is decoded once
// and discarded, the summary is printed to stderr, and the momentary loudness of each frame
// to stdout (momentary reads it).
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

// Loudness measures inputPath with ffmpeg until done or ctx is cancelled. It takes no
// transcoding slot: the caller bounds concurrent measurements.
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

// parseLoudness reads the last summary of ffmpeg's ebur128 filter.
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
