package tags

import (
	"encoding/binary"
	"io"
	"os"
	"strings"
)

// The TagLib bridge names only AAC and ALAC in MP4. The names here are those of ffprobe.
var mp4Codecs = map[string]string{
	"fLaC": "flac", "Opus": "opus", ".mp3": "mp3", "ac-3": "ac3", "ec-3": "eac3",
	"ipcm": "pcm", "fpcm": "pcm", "lpcm": "pcm", "sowt": "pcm", "twos": "pcm", "raw ": "pcm",
	"in24": "pcm", "in32": "pcm", "fl32": "pcm", "fl64": "pcm",
}

const maxMP4Boxes = 4096

type mp4Reader struct {
	r     io.ReaderAt
	boxes int
}

// each calls fn with the boxes between from and to until fn returns false.
func (m *mp4Reader) each(from, to int64, fn func(kind string, from, to int64) bool) {
	for from+8 <= to && m.boxes < maxMP4Boxes {
		m.boxes++
		var head [16]byte
		if _, err := m.r.ReadAt(head[:8], from); err != nil {
			return
		}
		size, body := int64(binary.BigEndian.Uint32(head[:4])), int64(8)
		switch size {
		case 0:
			size = to - from
		case 1:
			if _, err := m.r.ReadAt(head[8:], from+8); err != nil {
				return
			}
			size, body = int64(binary.BigEndian.Uint64(head[8:])), 16
		}
		if size < body || size > to-from || !fn(string(head[4:8]), from+body, from+size) {
			return
		}
		from += size
	}
}

func (m *mp4Reader) find(from, to int64, path ...string) (int64, int64, bool) {
	for _, want := range path {
		found := false
		at, end := from, to
		m.each(at, end, func(kind string, boxFrom, boxTo int64) bool {
			if kind == want {
				from, to, found = boxFrom, boxTo, true
			}
			return !found
		})
		if !found {
			return 0, 0, false
		}
	}
	return from, to, true
}

// audioEntry returns the type of the first audio track's sample entry.
func (m *mp4Reader) audioEntry(size int64) string {
	from, to, ok := m.find(0, size, "moov")
	if !ok {
		return ""
	}
	entry := ""
	m.each(from, to, func(kind string, from, to int64) bool {
		if kind != "trak" {
			return true
		}
		mediaFrom, mediaTo, ok := m.find(from, to, "mdia")
		if !ok {
			return true
		}
		// hdlr: version and flags (4), pre_defined (4), handler type.
		var handler [12]byte
		at, end, ok := m.find(mediaFrom, mediaTo, "hdlr")
		if !ok || end-at < int64(len(handler)) {
			return true
		}
		if _, err := m.r.ReadAt(handler[:], at); err != nil || string(handler[8:]) != "soun" {
			return true
		}
		// stsd: version and flags (4), entry count (4), then the entries as boxes.
		if at, end, ok = m.find(mediaFrom, mediaTo, "minf", "stbl", "stsd"); ok {
			m.each(at+8, end, func(kind string, _, _ int64) bool {
				entry = kind
				return false
			})
		}
		return entry == ""
	})
	return entry
}

// mp4Codec names a codec that TagLib does not know, by the type of its sample entry when it has no other name.
func mp4Codec(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return ""
	}
	entry := (&mp4Reader{r: f}).audioEntry(fi.Size())
	if name, ok := mp4Codecs[entry]; ok {
		return name
	}
	return strings.ToLower(strings.TrimFunc(entry, func(r rune) bool { return r <= ' ' || r > '~' }))
}
