// Package tags reads and writes tags, audio properties and pictures with TagLib: docs/architecture/contract.md §5.7.
package tags

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	_ "image/gif"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	"go.senan.xyz/taglib"
)

var (
	ErrUnsupported  = errors.New("unsupported or corrupt audio file")
	ErrWriteFailed  = errors.New("could not save tags")
	ErrInvalidKey   = errors.New("invalid tag key")
	ErrInvalidImage = errors.New("invalid image")
)

var AudioExtensions = map[string]bool{
	"mp3": true, "flac": true, "m4a": true, "m4b": true, "aac": true, "alac": true,
	"ogg": true, "oga": true, "opus": true, "wav": true, "aif": true, "aiff": true, "wma": true,
	"ape": true, "wv": true, "mpc": true, "dsf": true, "dff": true, "tta": true, "spx": true,
}

func IsAudioFile(name string) bool {
	return AudioExtensions[strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))]
}

type Metadata struct {
	Title, Album, Artist, AlbumArtist string

	Artists, AlbumArtists []string

	TrackNumber, TrackTotal, DiscNumber, DiscTotal int
	DiscSubtitle                                   string

	Year         int
	Date         string
	OriginalYear int

	Genres                    []string
	Composer, Comment, Lyrics string
	BPM                       int
	Compilation               bool

	RGTrackGain, RGTrackPeak, RGAlbumGain, RGAlbumPeak *float64

	MbzTrackID, MbzAlbumID, MbzArtistID, MbzAlbumArtistID string
	SortTitle, SortAlbum, SortArtist, SortAlbumArtist     string

	Duration                                float64
	Bitrate, SampleRate, BitDepth, Channels int
	Codec                                   string
	HasPicture                              bool
	PictureHash                             string
	Raw                                     map[string][]string
}

type ReadOptions struct {
	FixEncoding bool
	HashPicture bool
}

type Picture struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType"`
}

type Properties struct {
	Format     string
	InnerCodec string
	Codec      string
	Duration   float64
	Bitrate    int
	SampleRate int
	BitDepth   int
	Channels   int
	Pictures   []Picture
}

func checkFile(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s: not a regular file: %w", filepath.Base(path), fs.ErrInvalid)
	}
	return nil
}

func wrapTaglib(op, path string, err error) error {
	if errors.Is(err, taglib.ErrInvalidFile) {
		return fmt.Errorf("%s %s: %w", op, filepath.Base(path), ErrUnsupported)
	}
	if errors.Is(err, taglib.ErrSavingFile) {
		return fmt.Errorf("%s %s: %w", op, filepath.Base(path), ErrWriteFailed)
	}
	return fmt.Errorf("%s %s: %w", op, filepath.Base(path), err)
}

func Read(path string, opt ReadOptions) (*Metadata, error) {
	raw, err := ReadRaw(path)
	if err != nil {
		return nil, err
	}
	props, err := ReadProperties(path)
	if err != nil {
		return nil, err
	}
	m := parse(raw)
	m.Duration = props.Duration
	m.Bitrate = props.Bitrate
	m.SampleRate = props.SampleRate
	m.BitDepth = props.BitDepth
	m.Channels = props.Channels
	m.Codec = props.Codec
	m.HasPicture = len(props.Pictures) > 0
	if opt.HashPicture {
		m.PictureHash = pictureHash(path, props.Pictures)
	}
	if opt.FixEncoding {
		m.fixEncoding()
	}
	return m, nil
}

func ReadRaw(path string) (map[string][]string, error) {
	if err := checkFile(path); err != nil {
		return nil, err
	}
	t, err := taglib.ReadTags(path)
	if err != nil {
		if raw, _, perr := probe(path); perr == nil {
			return raw, nil
		}
		return nil, wrapTaglib("reading tags of", path, err)
	}
	out := make(map[string][]string, len(t))
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		uk := strings.ToUpper(strings.TrimSpace(k))
		if uk == "" {
			continue
		}
		for _, v := range t[k] {
			out[uk] = append(out[uk], strings.ReplaceAll(v, "\x00", ""))
		}
	}
	return out, nil
}

func ReadProperties(path string) (*Properties, error) {
	if err := checkFile(path); err != nil {
		return nil, err
	}
	f, err := taglib.OpenReadOnly(path)
	if err != nil {
		if _, props, perr := probe(path); perr == nil {
			return props, nil
		}
		return nil, wrapTaglib("reading properties of", path, err)
	}
	defer func() { _ = f.Close() }()
	p := f.Properties()
	// TagLib "opens" arbitrary bytes with an audio extension but finds no stream.
	if p.SampleRate == 0 && p.Channels == 0 && p.Length == 0 {
		return nil, fmt.Errorf("reading properties of %s: no audio stream: %w", filepath.Base(path), ErrUnsupported)
	}
	format, inner := taglibFormatCodec(f.Format(), p.Codec)
	switch {
	case f.Format() == taglib.FormatWAV || f.Format() == taglib.FormatAIFF:
		inner = pcmContainerCodec(path, f.Format())
	case f.Format() == taglib.FormatMP4 && inner == "":
		inner = mp4Codec(path)
	}
	out := &Properties{
		Format:     format,
		InnerCodec: inner,
		Codec:      codecName(format, inner),
		Duration:   p.Length.Seconds(),
		Bitrate:    int(p.Bitrate),
		SampleRate: int(p.SampleRate),
		BitDepth:   int(p.BitsPerSample),
		Channels:   int(p.Channels),
		Pictures:   make([]Picture, 0, len(p.Images)),
	}
	for _, im := range p.Images {
		out.Pictures = append(out.Pictures, Picture{Type: im.Type, Description: im.Description, MimeType: im.MIMEType})
	}
	return out, nil
}

func codecName(format, inner string) string {
	switch format {
	case "":
		return inner
	case "mpeg":
		format = "mp3"
	}
	if inner == "" {
		return format
	}
	return format + "/" + inner
}

func Write(path string, changes map[string][]string) error {
	if len(changes) == 0 {
		return nil
	}
	if err := checkFile(path); err != nil {
		return err
	}
	clean := make(map[string][]string, len(changes))
	for k, vs := range changes {
		key := strings.ToUpper(strings.TrimSpace(k))
		if !validKey(key) {
			return fmt.Errorf("%w: %q", ErrInvalidKey, k)
		}
		clean[key] = append(clean[key], cleanValues(vs)...)
	}
	if err := taglib.WriteTags(path, clean, 0); err != nil {
		return wrapTaglib("writing tags to", path, err)
	}
	return nil
}

func ReadPicture(path string) ([]byte, error) {
	props, err := ReadProperties(path)
	if err != nil {
		return nil, err
	}
	return readPicture(path, props.Pictures)
}

const PictureHashUnreadable = "-"

func pictureHash(path string, pictures []Picture) string {
	if len(pictures) == 0 {
		return ""
	}
	pic, err := readPicture(path, pictures)
	if err != nil || len(pic) == 0 {
		return PictureHashUnreadable
	}
	sum := sha256.Sum256(pic)
	return hex.EncodeToString(sum[:])
}

func readPicture(path string, pictures []Picture) ([]byte, error) {
	if len(pictures) == 0 {
		return nil, nil
	}
	idx := 0
	for i, p := range pictures {
		if strings.EqualFold(p.Type, "Front Cover") {
			idx = i
			break
		}
	}
	img, err := taglib.ReadImageOptions(path, idx)
	if err != nil {
		if pic, perr := probePicture(path); perr == nil {
			return pic, nil
		}
		return nil, wrapTaglib("reading picture of", path, err)
	}
	if len(img) == 0 {
		return nil, nil
	}
	return img, nil
}

func WritePicture(path string, img []byte) error {
	if err := checkFile(path); err != nil {
		return err
	}
	before, err := ReadRaw(path)
	if err != nil {
		return err
	}
	if len(img) == 0 {
		props, err := ReadProperties(path)
		if err != nil {
			return err
		}
		for range props.Pictures {
			if err := taglib.WriteImageOptions(path, nil, 0, "", "", ""); err != nil {
				return wrapTaglib("removing picture from", path, err)
			}
		}
		return restoreTags(path, before)
	}
	data, mime, err := embeddable(img)
	if err != nil {
		return err
	}
	if err := taglib.WriteImageOptions(path, data, 0, "Front Cover", "", mime); err != nil {
		return wrapTaglib("writing picture to", path, err)
	}
	return restoreTags(path, before)
}

// A picture in a WAV creates an ID3v2 tag with nothing else in it, which TagLib then prefers over
// RIFF INFO when reading: the text tags are written back into it.
func restoreTags(path string, before map[string][]string) error {
	lost := func() (map[string][]string, error) {
		after, err := ReadRaw(path)
		if err != nil {
			return nil, err
		}
		out := map[string][]string{}
		for k, vs := range before {
			if want := cleanValues(vs); validKey(k) && len(want) > 0 && !slices.Equal(want, cleanValues(after[k])) {
				out[k] = vs
			}
		}
		return out, nil
	}
	missing, err := lost()
	if err != nil || len(missing) == 0 {
		return err
	}
	if err := Write(path, missing); err != nil {
		return fmt.Errorf("restoring tags after changing the picture: %w", err)
	}
	if missing, err = lost(); err != nil {
		return err
	}
	if len(missing) > 0 {
		keys := make([]string, 0, len(missing))
		for k := range missing {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return fmt.Errorf("writing picture to %s: tags %v could not be preserved: %w", filepath.Base(path), keys, ErrWriteFailed)
	}
	return nil
}

// The TagLib bridge separates values with \v and ends strings at \x00.
func cleanValues(vs []string) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		v = strings.NewReplacer("\v", " ", "\x00", "").Replace(v)
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

func validKey(k string) bool {
	return k != "" && !strings.ContainsAny(k, "\t\v\n\r\x00=")
}

func embeddable(img []byte) ([]byte, string, error) {
	switch {
	case bytes.HasPrefix(img, []byte("\xFF\xD8\xFF")):
		return img, "image/jpeg", nil
	case bytes.HasPrefix(img, []byte("\x89PNG\r\n\x1a\n")):
		return img, "image/png", nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	if cfg.Width*cfg.Height > 100_000_000 {
		return nil, "", fmt.Errorf("%w: %dx%d is too large", ErrInvalidImage, cfg.Width, cfg.Height)
	}
	decoded, _, err := image.Decode(bytes.NewReader(img))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	flat := image.NewRGBA(decoded.Bounds())
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), decoded, decoded.Bounds().Min, draw.Over)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 92}); err != nil {
		return nil, "", fmt.Errorf("converting picture to JPEG: %w", err)
	}
	return buf.Bytes(), "image/jpeg", nil
}
