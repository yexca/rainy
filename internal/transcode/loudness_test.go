package transcode

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestParseLoudness(t *testing.T) {
	// Text before the summary (a file's own tags are printed there) is not a measurement.
	out := "    comment : Summary:\n    I: -1.0 LUFS\n[Parsed_ebur128_0 @ 0] Summary:\n\n  Integrated loudness:\n    I:         -10.8 LUFS\n" +
		"    Threshold: -21.0 LUFS\n\n  True peak:\n    Peak:        1.5 dBFS\n"
	l, ok := parseLoudness(out)
	if !ok || l.Integrated != -10.8 || math.Abs(l.Peak-1.1885) > 0.001 {
		t.Fatalf("parsed %+v %v", l, ok)
	}
	l, ok = parseLoudness("Summary:\n    I:  -inf LUFS\n    Peak:  -inf dBFS\n")
	if !ok || l.Integrated != SilenceLUFS || l.Peak != 0 {
		t.Fatalf("silence %+v %v", l, ok)
	}
	for _, bad := range []string{"", "    I: -10 LUFS\n    Peak: 0 dBFS\n", "Summary:\n    I: -10 LUFS\n", "Summary:\n    I: 1.2.3 LUFS\n    Peak: 0 dBFS\n"} {
		if l, ok := parseLoudness(bad); ok {
			t.Errorf("parseLoudness(%q) = %+v", bad, l)
		}
	}
}

func TestLoudness(t *testing.T) {
	s := requireFFmpeg(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "-tone.wav")
	writeWAV(t, in, 2)
	l, err := s.Loudness(context.Background(), in)
	if err != nil || l.Integrated >= 0 || l.Integrated <= SilenceLUFS || l.Peak <= 0 || l.Peak > 1.5 {
		t.Fatalf("Loudness = %+v, %v", l, err)
	}
	bad := filepath.Join(dir, "bad.mp3")
	if err := os.WriteFile(bad, []byte("not audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Loudness(context.Background(), bad); err == nil {
		t.Fatal("expected an error for a broken file")
	}
	if _, err := New(filepath.Join(dir, "no-ffmpeg")).Loudness(context.Background(), in); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("without ffmpeg: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Loudness(ctx, in); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}
