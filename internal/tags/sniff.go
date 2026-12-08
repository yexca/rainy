package tags

import (
	"bytes"
	"io"
	"os"
	"strings"
)

// sniffLen is how many bytes SniffFormat reads at the start of the audio data.
const sniffLen = 64

// SniffFormat returns the audio file extension (lower-case, without a dot) that the content
// of path belongs to, judged by its first bytes and skipping an ID3v2 tag in front of it,
// or "" when the content is not recognised (or cannot be read).
func SniffFormat(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, sniffLen)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if len(head) >= 10 && bytes.HasPrefix(head, []byte("ID3")) {
		size := int64(head[6]&0x7f)<<21 | int64(head[7]&0x7f)<<14 | int64(head[8]&0x7f)<<7 | int64(head[9]&0x7f)
		if head[5]&0x10 != 0 {
			size += 10 // footer
		}
		next := make([]byte, sniffLen)
		n, _ := f.ReadAt(next, 10+size)
		return sniffHead(next[:n])
	}
	return sniffHead(head)
}

// sniffHead recognises the audio formats Rainy scans by their signature.
func sniffHead(h []byte) string {
	at := func(off int, sig string) bool { return len(h) >= off+len(sig) && string(h[off:off+len(sig)]) == sig }
	switch {
	case at(0, "fLaC"):
		return "flac"
	case at(4, "ftyp"):
		return "m4a"
	case at(0, "OggS"):
		switch {
		case bytes.Contains(h, []byte("OpusHead")):
			return "opus"
		case bytes.Contains(h, []byte("Speex   ")):
			return "spx"
		}
		return "ogg"
	case at(0, "RIFF") && at(8, "WAVE"):
		return "wav"
	case at(0, "FORM") && (at(8, "AIFF") || at(8, "AIFC")):
		return "aiff"
	case at(0, "MAC "):
		return "ape"
	case at(0, "wvpk"):
		return "wv"
	case at(0, "TTA1"):
		return "tta"
	case at(0, "DSD "):
		return "dsf"
	case at(0, "FRM8"):
		return "dff"
	case at(0, "MPCK"), at(0, "MP+"):
		return "mpc"
	case at(0, "\x30\x26\xb2\x75\x8e\x66\xcf\x11"): // ASF header object
		return "wma"
	case len(h) >= 2 && h[0] == 0xff && h[1]&0xf6 == 0xf0:
		return "aac" // ADTS: a 12-bit sync word and layer bits 00
	case len(h) >= 2 && h[0] == 0xff && h[1]&0xe0 == 0xe0 && h[1]&0x06 != 0:
		return "mp3" // MPEG audio frame
	}
	return ""
}

// ExtensionFits reports whether a file named with extension ext may hold content that
// SniffFormat reported as format (extensions of one container count as the same).
func ExtensionFits(ext, format string) bool {
	family := func(e string) string {
		switch e = strings.ToLower(strings.TrimPrefix(e, ".")); e {
		case "m4a", "m4b", "alac", "mp4":
			return "mp4"
		case "ogg", "oga", "opus", "spx":
			return "ogg"
		case "aif":
			return "aiff"
		}
		return e
	}
	return family(ext) == family(format)
}
