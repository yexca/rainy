package demo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validCredits = `{
  "changes": "  Re-encoded to MP3 and re-tagged.  ",
  "albums": [
    {
      "title": " Synthetic Album ",
      "artist": "Example Artist",
      "year": 2020,
      "tracks": 3,
      "license": {"name": "CC BY 4.0", "url": "https://licenses.example.org/by/4.0/"},
      "sources": [{"name": "Example Archive", "url": "https://archive.example.org/album"}]
    },
    {"title": "Untitled", "artist": "Someone", "license": {"name": "CC0 1.0"}}
  ]
}`

func TestLoadCredits(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, CreditsFile), []byte(validCredits), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCredits(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Changes != "Re-encoded to MP3 and re-tagged." || len(c.Albums) != 2 || c.Albums[0].Title != "Synthetic Album" ||
		c.Albums[0].Sources[0].URL != "https://archive.example.org/album" || c.Albums[1].Year != 0 {
		t.Fatalf("credits = %+v", c)
	}
	// Lists are never null, so the web app can map over them.
	if c.Images == nil || c.Albums[1].Sources == nil {
		t.Fatalf("nil list in %+v", c)
	}
}

func TestLoadCreditsMissing(t *testing.T) {
	_, err := LoadCredits(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), CreditsFile) {
		t.Fatalf("err = %v, want one naming %s", err, CreditsFile)
	}
}

// Every link reaches the page as an <a href>, so only http(s) links without credentials pass,
// and mistakes are refused with the field they are in rather than silently dropped.
func TestParseCreditsRefuses(t *testing.T) {
	withUser := strings.Replace("https://archive.example.org/album", "://", "://someone@", 1)
	album := func(fields string) string {
		return `{"albums":[{"title":"T","artist":"A","license":{"name":"CC0 1.0"}` + fields + `}]}`
	}
	for want, in := range map[string]string{
		"albums: list at least one":  `{"albums":[]}`,
		"albums[0].title: required":  `{"albums":[{"artist":"A","license":{"name":"CC0"}}]}`,
		"albums[0].license.name":     `{"albums":[{"title":"T","artist":"A","license":{}}]}`,
		"albums[0].license.url":      `{"albums":[{"title":"T","artist":"A","license":{"name":"X","url":"javascript:alert(1)"}}]}`,
		"albums[0].sources[0].url":   album(`,"sources":[{"name":"S","url":"` + withUser + `"}]`),
		"albums[0].sources[0].name":  album(`,"sources":[{"url":"https://example.com"}]`),
		"albums[0].year":             album(`,"year":20`),
		"unknown field":              album(`,"lisence":"CC0"`),
		"after the top-level object": validCredits + `{}`,
		"images[0].subject":          `{"albums":[{"title":"T","artist":"A","license":{"name":"CC0"}}],"images":[{"license":{"name":"CC0"}}]}`,
	} {
		if _, err := ParseCredits([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
}
