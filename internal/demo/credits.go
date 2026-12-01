// Package demo reads what a RAINY_MODE=demo server shows its visitors besides the library:
// the music credits in <data>/credits.json.
package demo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// CreditsFile is the name of the credits file in the data directory.
const CreditsFile = "credits.json"

const (
	maxCreditsBytes = 1 << 20
	maxEntries      = 5000
	maxSources      = 20
	maxName         = 500
	maxNote         = 2000
	maxChanges      = 4000
	maxURL          = 2048
)

// Link is a named http(s) link: a source a work was taken from.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// License names the license a work is used under, with a link to its text when it has one.
type License struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Album credits one album of the demo library.
type Album struct {
	Title   string  `json:"title"`
	Artist  string  `json:"artist"`
	Year    int     `json:"year"`   // 0 when unknown
	Tracks  int     `json:"tracks"` // 0 when not given
	License License `json:"license"`
	Sources []Link  `json:"sources"`
	Note    string  `json:"note"`
}

// Image credits a picture shown in the library that is not an album's cover, such as an
// artist photo.
type Image struct {
	Subject string  `json:"subject"` // what the picture shows, such as the artist's name
	Author  string  `json:"author"`
	License License `json:"license"`
	Sources []Link  `json:"sources"`
	Note    string  `json:"note"`
}

// Credits is the content of credits.json.
type Credits struct {
	// Changes says how the works were changed from their sources (re-encoded, re-tagged),
	// which several Creative Commons licenses ask a reuser to state.
	Changes string  `json:"changes"`
	Albums  []Album `json:"albums"`
	Images  []Image `json:"images"`
}

// LoadCredits reads and checks <dataDir>/credits.json. Every album needs a title, an artist
// and a license name; every link must be an http(s) URL without credentials. Unknown fields
// are refused so a misspelt one is not silently dropped.
func LoadCredits(dataDir string) (*Credits, error) {
	path := filepath.Join(dataDir, CreditsFile)
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("demo mode needs the music credits in %s", path)
		}
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxCreditsBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	if len(b) > maxCreditsBytes {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, maxCreditsBytes)
	}
	c, err := ParseCredits(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// ParseCredits decodes and checks the content of a credits file (see LoadCredits).
func ParseCredits(b []byte) (*Credits, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var c Credits
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("invalid JSON: unexpected data after the top-level object")
	}
	if err := c.normalize(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Credits) normalize() error {
	var err error
	if c.Changes, err = text("changes", c.Changes, maxChanges, false); err != nil {
		return err
	}
	if len(c.Albums) == 0 {
		return errors.New("albums: list at least one album")
	}
	if len(c.Albums)+len(c.Images) > maxEntries {
		return fmt.Errorf("more than %d albums and images", maxEntries)
	}
	for i := range c.Albums {
		if err := c.Albums[i].normalize(fmt.Sprintf("albums[%d]", i)); err != nil {
			return err
		}
	}
	if c.Images == nil {
		c.Images = []Image{}
	}
	for i := range c.Images {
		if err := c.Images[i].normalize(fmt.Sprintf("images[%d]", i)); err != nil {
			return err
		}
	}
	return nil
}

func (a *Album) normalize(at string) error {
	var err error
	if a.Title, err = text(at+".title", a.Title, maxName, true); err != nil {
		return err
	}
	if a.Artist, err = text(at+".artist", a.Artist, maxName, true); err != nil {
		return err
	}
	if a.Year != 0 && (a.Year < 1000 || a.Year > 9999) {
		return fmt.Errorf("%s.year: %d is not a four-digit year", at, a.Year)
	}
	if a.Tracks < 0 {
		return fmt.Errorf("%s.tracks: must not be negative", at)
	}
	if a.Note, err = text(at+".note", a.Note, maxNote, false); err != nil {
		return err
	}
	if err := a.License.normalize(at + ".license"); err != nil {
		return err
	}
	a.Sources, err = links(at+".sources", a.Sources)
	return err
}

func (m *Image) normalize(at string) error {
	var err error
	if m.Subject, err = text(at+".subject", m.Subject, maxName, true); err != nil {
		return err
	}
	if m.Author, err = text(at+".author", m.Author, maxName, false); err != nil {
		return err
	}
	if m.Note, err = text(at+".note", m.Note, maxNote, false); err != nil {
		return err
	}
	if err := m.License.normalize(at + ".license"); err != nil {
		return err
	}
	m.Sources, err = links(at+".sources", m.Sources)
	return err
}

func (l *License) normalize(at string) error {
	var err error
	if l.Name, err = text(at+".name", l.Name, maxName, true); err != nil {
		return err
	}
	if l.URL, err = link(at+".url", l.URL, false); err != nil {
		return err
	}
	return nil
}

func links(at string, ls []Link) ([]Link, error) {
	if len(ls) > maxSources {
		return nil, fmt.Errorf("%s: more than %d links", at, maxSources)
	}
	out := make([]Link, len(ls))
	for i, l := range ls {
		var err error
		item := fmt.Sprintf("%s[%d]", at, i)
		if out[i].Name, err = text(item+".name", l.Name, maxName, true); err != nil {
			return nil, err
		}
		if out[i].URL, err = link(item+".url", l.URL, true); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// text trims s and checks its length (in characters) and, when required, that it is set.
func text(at, s string, limit int, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if required && s == "" {
		return "", fmt.Errorf("%s: required", at)
	}
	if utf8.RuneCountInString(s) > limit {
		return "", fmt.Errorf("%s: longer than %d characters", at, limit)
	}
	return s, nil
}

// link checks that s is an absolute http(s) URL without credentials: the web app renders it
// as a link, so no other scheme may reach it.
func link(at, s string, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		if required {
			return "", fmt.Errorf("%s: required", at)
		}
		return "", nil
	}
	if len(s) > maxURL {
		return "", fmt.Errorf("%s: longer than %d characters", at, maxURL)
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("%s: must be an http or https link without credentials", at)
	}
	return s, nil
}
