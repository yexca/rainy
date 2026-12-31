package util

import "testing"

func TestIsLossless(t *testing.T) {
	for _, c := range []struct {
		suffix, codec string
		bitDepth      int
		want          bool
	}{
		{suffix: "flac", want: true},
		{suffix: "WAV", want: true},
		{suffix: "m4a", codec: "ALAC", want: true},
		{suffix: "m4a", codec: "AAC"},
		{suffix: "mp3"},
		{suffix: "ogg", codec: "Vorbis"},
		{suffix: "mka", bitDepth: 24, want: true},
		{suffix: "wv", codec: "WavPack", want: true},
		{suffix: "opus", codec: "Opus"},
		{suffix: "dsf", codec: "DSD", want: true},
		{suffix: "mp4", codec: "PCM s16", want: true},
		{suffix: "wma", codec: "WMA Pro"},
		{suffix: "ape", codec: "Monkey's", want: true},
		// TagLib reports a nominal 16-bit depth for AAC in MP4.
		{suffix: "m4a", codec: "mp4/aac", bitDepth: 16},
		{suffix: "m4a", codec: "mp4/alac", bitDepth: 16, want: true},
		{suffix: "m4a", codec: "mp4/flac", want: true},
		{suffix: "m4a", codec: "mp4/ac3", bitDepth: 16},
		{suffix: "m4a", codec: "mp4", bitDepth: 16},
		// It reports a depth for lossy WMA too, and only "asf" for a codec it does not know.
		{suffix: "wma", codec: "asf/wma2", bitDepth: 16},
		{suffix: "wma", codec: "asf/wma9pro", bitDepth: 24},
		{suffix: "wma", codec: "asf", bitDepth: 16},
		{suffix: "wma", codec: "asf/wma9lossless", bitDepth: 16, want: true},
		// The names from ffprobe.
		{suffix: "wma", codec: "asf/wmav2"},
		{suffix: "wma", codec: "asf/wmalossless", bitDepth: 16, want: true},
		{suffix: "ogg", codec: "ogg/vorbis"},
		{suffix: "ogg", codec: "ogg/flac", want: true},
	} {
		if got := IsLossless(c.suffix, c.codec, c.bitDepth); got != c.want {
			t.Errorf("IsLossless(%q, %q, %d) = %v", c.suffix, c.codec, c.bitDepth, got)
		}
	}
}
