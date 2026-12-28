package transcode

import (
	"context"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"rainy/internal/model"
)

func TestSoundSpan(t *testing.T) {
	s := requireFFmpeg(t)
	between := func(from, to float64) func(float64) float64 {
		return func(at float64) float64 {
			if at < from || at >= to {
				return 0
			}
			return 1
		}
	}
	ramp := func(at, from, to float64) float64 { return min(1, max(0, (at-from)/(to-from))) }
	db := func(v float64) float64 { return math.Pow(10, v/20) }
	cases := []struct {
		name    string
		seconds float64
		level   func(float64) float64
		want    model.SoundSpan
	}{
		{"sound from start to end", 15, between(0, 15), model.SoundSpan{Start: 0, Rise: 0, Fall: 15, End: 15}},
		{"silence around a hard start and stop", 20, between(1.5, 17), model.SoundSpan{Start: 1.5, Rise: 1.5, Fall: 17, End: 17}},
		// A third as loud is 10 dB down: 6.8 s into a straight 10 s fade.
		{"fades in and out", 40, func(at float64) float64 { return min(ramp(at, 1, 7), 1-ramp(at, 27, 37)) },
			model.SoundSpan{Start: 1.1, Rise: 2.9, Fall: 33.9, End: 36.8}},
		// A quiet ending is as loud as the file closes, and no fade of the part before it.
		{"quiet ending", 40, func(at float64) float64 {
			if at < 20 {
				return 1
			}
			return db(-20) * between(0, 36)(at)
		}, model.SoundSpan{Start: 0, Rise: 0, Fall: 36, End: 36}},
		{"silence", 3, between(0, 0), model.SoundSpan{Start: 3, Rise: 3, Fall: 3, End: 3}},
		{"a click", 5, between(2, 2.05), model.SoundSpan{Start: 2, Rise: 2, Fall: 2, End: 2.1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in := filepath.Join(t.TempDir(), "in.wav")
			writeTone(t, in, c.seconds, c.level)
			l, err := s.Loudness(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			got := l.Sound
			for _, d := range []float64{got.Start - c.want.Start, got.Rise - c.want.Rise, got.Fall - c.want.Fall, got.End - c.want.End} {
				if math.Abs(d) > 0.25 {
					t.Fatalf("sound %+v, want about %+v", got, c.want)
				}
			}
			if got.Start > got.Rise || got.Rise > got.Fall || got.Fall > got.End || got.End > c.seconds+0.1 {
				t.Fatalf("out of order: %+v", got)
			}
		})
	}
	if got := soundSpan(nil, SilenceLUFS); got != (model.SoundSpan{}) {
		t.Fatalf("without frames %+v", got)
	}
}

// ffmpeg's output arrives in pieces that end anywhere.
func TestMomentaryReadsSplitLines(t *testing.T) {
	out := "frame:0    pts:0       pts_time:0\nlavfi.r128.M=-120.691\nframe:1    pts:4410    pts_time:0.1\r\nlavfi.r128.M=-23.5\r\nlavfi.r128.M=nan\nlavfi.r128.M=-9"
	want := []float32{-120.691, -23.5, float32(math.Inf(-1))}
	for size := 1; size <= len(out); size += 7 {
		m := &momentary{}
		for chunk := range slices.Chunk([]byte(out), size) {
			if n, err := m.Write(chunk); n != len(chunk) || err != nil {
				t.Fatal(n, err)
			}
		}
		if !slices.Equal(m.values, want) {
			t.Fatalf("in pieces of %d: %v", size, m.values)
		}
	}
}
