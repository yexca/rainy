package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestSettingsPreviews(t *testing.T) {
	e := newNativeEnv(t)
	rename := func(pattern, title string) string {
		t.Helper()
		return nativeJSON[struct{ Path string }](t, e.do(http.MethodPost, "/admin/settings/rename-preview", e.adminTok, map[string]any{
			"pattern": pattern, "sample": map[string]string{"title": title, "artist": "Artist A", "album": "Album A", "genre": "Pop", "composer": "Composer A"},
		}), http.StatusOK).Path
	}
	long := strings.Repeat("字", 100)
	for _, c := range []struct{ pattern, title, want string }{
		{" {albumartist}/{year} {album}/[{disc}-]{track:2} {title} ", "Song A", "Artist A/2024 Album A/01 Song A.flac"},
		{"{title}", "AC/DC?", "AC_DC_.flac"},
		// The rules of a real rename: names that Windows reserves, and at most 200 bytes.
		{"{title}/{title}", "con", "con_/con_.flac"},
		{"{title}", long, strings.Repeat("字", 65) + ".flac"},
		{"{title", "Song A", ""},
		{"no token", "Song A", ""},
		{"", "Song A", ""},
	} {
		if got := rename(c.pattern, c.title); got != c.want {
			t.Errorf("%q with %q: %q, want %q", c.pattern, c.title, got, c.want)
		}
	}

	split := func(value, separators, kept string) []string {
		t.Helper()
		return nativeJSON[struct{ Artists []string }](t, e.do(http.MethodPost, "/admin/settings/split-preview", e.adminTok, map[string]any{
			"value": value, "artistSeparators": separators, "artistSplitExceptions": kept,
		}), http.StatusOK).Artists
	}
	// The samples of splitSample in web/src/features/manage/lib/split-sample.ts.
	for _, c := range []struct {
		value, separators, kept string
		want                    []string
	}{
		{"Artist A、Artist B & Artist C feat. Artist D", "、 & feat.", "", []string{"Artist A", "Artist B", "Artist C", "Artist D"}},
		{"Artist A & Artist B / Example & Band", "& /", " Example & Band \nUp/Down", []string{"Artist A", "Artist B", "Example & Band"}},
		{"Artist A、Artist B feat. Artist C", "", "", []string{"Artist A、Artist B feat. Artist C"}},
	} {
		if got := split(c.value, c.separators, c.kept); !slices.Equal(got, c.want) {
			t.Errorf("%q splits into %q, want %q", c.value, got, c.want)
		}
	}
	if got := split(" ", "", ""); got == nil || len(got) != 0 {
		t.Errorf("a blank value splits into %#v", got)
	}

	for _, path := range []string{"/admin/settings/rename-preview", "/admin/settings/split-preview"} {
		nativeExpect(t, e.do(http.MethodPost, path, e.aliceTok, "{}"), http.StatusForbidden)
	}
}
