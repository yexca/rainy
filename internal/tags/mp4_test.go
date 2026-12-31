package tags

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mp4Box(kind string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(b))), kind...), b...)
}

func mp4Track(handler, entry string) []byte {
	return mp4Box("trak", mp4Box("tkhd", make([]byte, 84)), mp4Box("mdia",
		mp4Box("hdlr", make([]byte, 8), []byte(handler), make([]byte, 12)),
		mp4Box("minf", mp4Box("smhd", make([]byte, 8)), mp4Box("stbl",
			mp4Box("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, mp4Box(entry, make([]byte, 28)))))))
}

func TestMP4AudioEntry(t *testing.T) {
	ftyp, flac := mp4Box("ftyp", []byte("M4A ")), mp4Track("soun", "fLaC")
	large := append(append([]byte{0, 0, 0, 1}, "mdat"...), binary.BigEndian.AppendUint64(nil, 16+5)...)
	large = append(large, "audio"...)
	toEnd := mp4Box("moov", flac)
	copy(toEnd, []byte{0, 0, 0, 0})
	cut := mp4Box("moov", flac)
	for _, c := range []struct {
		name string
		file []byte
		want string
	}{
		{"moov first", join(ftyp, mp4Box("moov", flac), mp4Box("mdat")), "fLaC"},
		{"after a 64-bit mdat", join(ftyp, large, mp4Box("moov", flac)), "fLaC"},
		{"moov up to the end of the file", join(ftyp, toEnd), "fLaC"},
		{"the audio track after a video track", join(ftyp, mp4Box("moov", mp4Track("vide", "avc1"), mp4Track("soun", "ac-3"))), "ac-3"},
		{"no audio track", join(ftyp, mp4Box("moov", mp4Track("vide", "avc1"))), ""},
		{"no moov", join(ftyp, mp4Box("mdat")), ""},
		{"cut off", join(ftyp, cut[:len(cut)-40]), ""},
		{"a box smaller than its header", join(ftyp, []byte{0, 0, 0, 4}, []byte("free"), mp4Box("moov", flac)), ""},
		{"a negative 64-bit size", join([]byte{0, 0, 0, 1}, []byte("free"), bytes.Repeat([]byte{0xff}, 8), mp4Box("moov", flac)), ""},
		{"endless empty boxes", join(bytes.Repeat(mp4Box("free"), 2*maxMP4Boxes), mp4Box("moov", flac)), ""},
	} {
		if got := (&mp4Reader{r: bytes.NewReader(c.file)}).audioEntry(int64(len(c.file))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func TestMP4CodecNames(t *testing.T) {
	for entry, want := range map[string]string{"fLaC": "flac", "Opus": "opus", "ac-3": "ac3", "dtsc": "dtsc", "\x00\x00\x00\x00": ""} {
		path := filepath.Join(t.TempDir(), "song.m4a")
		if err := os.WriteFile(path, mp4Box("moov", mp4Track("soun", entry)), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := mp4Codec(path); got != want {
			t.Errorf("%q: %q, want %q", entry, got, want)
		}
	}
}

func TestReadPropertiesNamesFLACInMP4(t *testing.T) {
	path := filepath.Join(t.TempDir(), "song.m4a")
	cmd := exec.Command(requireFFmpeg(t), "-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "sine=duration=1:sample_rate=48000",
		"-c:a", "flac", "-strict", "-2", "-f", "mp4", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg cannot write FLAC in MP4: %v\n%s", err, strings.TrimSpace(string(out)))
	}
	p, err := ReadProperties(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Codec != "mp4/flac" || p.BitDepth != 16 || p.SampleRate != 48000 {
		t.Errorf("properties %+v", *p)
	}
}
