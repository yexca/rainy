package tags

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSniffFormat(t *testing.T) {
	dir := t.TempDir()
	// An ID3v2 tag with a 2-byte body in front of rest (a fresh slice every time).
	id3 := func(rest ...byte) []byte { return append([]byte("ID3\x04\x00\x00\x00\x00\x00\x02\x00\x00"), rest...) }
	for name, c := range map[string]struct {
		data   []byte
		format string
	}{
		"flac":        {[]byte("fLaC\x00\x00\x00\x22"), "flac"},
		"id3 flac":    {id3([]byte("fLaCxxxx")...), "flac"},
		"id3 mp3":     {id3(0xff, 0xfb, 0x90, 0x00), "mp3"},
		"id3 adts":    {id3(0xff, 0xf1, 0x50, 0x80), "aac"},
		"id3 unknown": {id3([]byte("nothing")...), ""},
		"mpeg":        {[]byte{0xff, 0xfb, 0x90, 0x44, 0, 0}, "mp3"},
		"adts":        {[]byte{0xff, 0xf1, 0x50, 0x80}, "aac"},
		"m4a":         {[]byte("\x00\x00\x00\x20ftypM4A \x00\x00\x00\x00"), "m4a"},
		"opus":        {[]byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x01\x02\x03\x04\x00\x00\x00\x00\x00\x00\x00\x00\x01\x13OpusHead"), "opus"},
		"vorbis":      {[]byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x01\x02\x03\x04\x00\x00\x00\x00\x00\x00\x00\x00\x01\x1e\x01vorbis"), "ogg"},
		"wav":         {[]byte("RIFF\x24\x00\x00\x00WAVEfmt "), "wav"},
		"aiff":        {[]byte("FORM\x00\x00\x00\x24AIFFCOMM"), "aiff"},
		"wma":         {[]byte("\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9"), "wma"},
		"html":        {[]byte("<!doctype html>"), ""},
		"text":        {[]byte("not audio at all"), ""},
		"empty":       {nil, ""},
	} {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_"))
		if err := os.WriteFile(p, c.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := SniffFormat(p); got != c.format {
			t.Errorf("%s: %q, want %q", name, got, c.format)
		}
	}
	if got := SniffFormat(filepath.Join(dir, "missing")); got != "" {
		t.Errorf("missing file: %q", got)
	}
}

func TestExtensionFits(t *testing.T) {
	for _, c := range []struct {
		ext, format string
		fits        bool
	}{
		{".mp3", "mp3", true}, {".M4B", "m4a", true}, {".alac", "m4a", true}, {".oga", "opus", true},
		{".aif", "aiff", true}, {".mp3", "flac", false}, {".aac", "m4a", false}, {".flac", "ogg", false},
	} {
		if got := ExtensionFits(c.ext, c.format); got != c.fits {
			t.Errorf("ExtensionFits(%q, %q) = %v", c.ext, c.format, got)
		}
	}
}
