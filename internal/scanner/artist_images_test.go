package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rainy/internal/tags"
	"rainy/internal/util"
)

// TestFolderOwners covers who an artist.* file in a folder belongs to: the album artist
// named like the folder, else the one artist of most of its albums, else nobody.
func TestFolderOwners(t *testing.T) {
	articles := []string{"The"}
	folder := func(albums map[string][]string) *folderAlbums {
		c := &folderAlbums{albums: map[string]bool{}, artistAlbums: map[string]map[string]bool{}, names: map[string]string{}}
		for album, artists := range albums {
			c.albums[album] = true
			for _, name := range artists {
				id := util.ArtistID(name)
				if c.artistAlbums[id] == nil {
					c.artistAlbums[id] = map[string]bool{}
				}
				c.artistAlbums[id][album] = true
				c.names[id] = name
			}
		}
		return c
	}
	cases := []struct {
		name, dir string
		albums    map[string][]string
		want      string // "" = nobody
	}{
		{"named folder beats the majority", "Root/Solo Singer", map[string][]string{
			"a": {"Group Band"}, "b": {"Group Band"}, "c": {"Solo Singer"}}, "Solo Singer"},
		{"case, width and article aside", "Ｔｈｅ ｅｘａｍｐｌｅ ｂａｎｄ", map[string][]string{
			"a": {"Example Band"}, "b": {"Other Band"}, "c": {"Other Band"}}, "Example Band"},
		{"majority of the albums", "Root/Shelf", map[string][]string{
			"a": {"Main Artist"}, "b": {"Main Artist"}, "c": {"Group Band"}}, "Main Artist"},
		{"half is not a majority", "Root/Shelf", map[string][]string{
			"a": {"Main Artist"}, "b": {"Group Band"}}, ""},
		{"a collaboration alone in its folder", "Root/Joint", map[string][]string{
			"a": {"Left Artist", "Right Artist"}}, ""},
		{"a solo album alone in its folder", "Root/Own", map[string][]string{
			"a": {"Solo Singer"}}, "Solo Singer"},
	}
	for _, c := range cases {
		got := folderOwners(c.dir, folder(c.albums), articles)
		switch {
		case c.want == "" && len(got) != 0:
			t.Errorf("%s: owners %v, want nobody", c.name, got)
		case c.want != "" && (len(got) != 1 || !got[util.ArtistID(c.want)]):
			t.Errorf("%s: owners %v, want %s", c.name, got, c.want)
		}
	}
}

// An artist.* file belongs to its own artist: a group's album or a collaboration kept in an
// artist's folder must not take that artist's picture, and a rescan that changes who owns a
// folder moves or clears the picture of the other artists there too.
func TestArtistImageOwnership(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "music", "Synthetic Artist 4", "Synthetic Album 4", "01 Synthetic Track 13.ogg")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("testdata/music missing (run: bash scripts/gen-testdata.sh)")
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "music"))
	write := func(rel string, content []byte) {
		t.Helper()
		abs := e.abs(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	song := func(rel string, albumArtists ...string) {
		t.Helper()
		write(rel, data)
		album := filepath.Base(filepath.Dir(rel))
		if err := tags.Write(e.abs(rel), map[string][]string{"ARTIST": albumArtists, "ALBUMARTIST": albumArtists,
			"TITLE": {album}, "ALBUM": {album}, "TRACKNUMBER": {"1"}, "COMPILATION": {}}); err != nil {
			t.Fatal(err)
		}
	}
	image := []byte("synthetic image")
	write("Solo Singer/artist.jpg", image)
	song("Solo Singer/Own/01.ogg", "Solo Singer")
	song("Solo Singer/Band Album/01.ogg", "Group Band")
	song("Solo Singer/Duet/01.ogg", "Guest Singer", "Solo Singer")
	write("Shelf/artist.jpg", image)
	song("Shelf/A1/01.ogg", "Main Artist")
	song("Shelf/A2/01.ogg", "Main Artist")
	song("Shelf/A3/01.ogg", "Other Artist")
	write("Pair/Joint/artist.jpg", image)
	song("Pair/Joint/01.ogg", "Left Artist", "Right Artist")
	write("Loose/Single/artist.png", image)
	song("Loose/Single/01.ogg", "Single Artist")
	write("Split/artist.jpg", image)
	song("Split/B1/01.ogg", "Lead Artist", "Rival Artist")
	song("Split/B2/01.ogg", "Lead Artist", "Rival Artist")
	song("Split/B3/01.ogg", "Lead Artist")
	song("Split/B4/01.ogg", "Rival Artist")

	check := func(when string, want map[string]string) {
		t.Helper()
		for name, rel := range want {
			ar, err := e.st.GetArtist(e.ctx, util.ArtistID(name), "")
			if err != nil {
				t.Fatalf("%s: artist %s: %v", when, name, err)
			}
			got := filepath.ToSlash(ar.ImagePath)
			if rel == "" && got != "" || rel != "" && !strings.HasSuffix(got, "/"+rel) {
				t.Errorf("%s: %s image %q, want %q", when, name, got, rel)
			}
		}
	}
	e.run(false)
	check("scan", map[string]string{
		"Solo Singer":   "Solo Singer/artist.jpg",
		"Group Band":    "",
		"Guest Singer":  "",
		"Main Artist":   "Shelf/artist.jpg",
		"Other Artist":  "",
		"Left Artist":   "",
		"Right Artist":  "",
		"Single Artist": "Loose/Single/artist.png",
		"Lead Artist":   "",
		"Rival Artist":  "",
	})

	// Other Artist catches up, then overtakes Main Artist on Shelf, one rescanned album at
	// a time: a tie gives the folder to nobody.
	song("Shelf/A4/01.ogg", "Other Artist")
	if err := e.sc.RescanDir(e.ctx, e.lib.ID, "Shelf/A4"); err != nil {
		t.Fatal(err)
	}
	check("tie", map[string]string{"Main Artist": "", "Other Artist": ""})
	song("Shelf/A5/01.ogg", "Other Artist")
	if err := e.sc.RescanDir(e.ctx, e.lib.ID, "Shelf/A5"); err != nil {
		t.Fatal(err)
	}
	check("overtaken", map[string]string{"Main Artist": "", "Other Artist": "Shelf/artist.jpg"})

	// Lead Artist and Rival Artist tie on Split until Rival Artist's solo album changes
	// hands: Lead Artist, no artist of that album, gains the folder on that rescan.
	song("Split/B4/01.ogg", "Newcomer Artist")
	if err := e.sc.RescanDir(e.ctx, e.lib.ID, "Split/B4"); err != nil {
		t.Fatal(err)
	}
	check("tie broken", map[string]string{"Lead Artist": "Split/artist.jpg", "Rival Artist": "", "Newcomer Artist": ""})
}

func TestNamedArtistImages(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "music", "Synthetic Artist 4", "Synthetic Album 4", "01 Synthetic Track 13.ogg")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("testdata/music missing (run: bash scripts/gen-testdata.sh)")
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "music"))
	write := func(rel string, content []byte) {
		t.Helper()
		abs := e.abs(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	song := func(rel string, artists, albumArtists []string) {
		t.Helper()
		write(rel, data)
		album := filepath.Base(filepath.Dir(rel))
		if err := tags.Write(e.abs(rel), map[string][]string{"ARTIST": artists, "ALBUMARTIST": albumArtists,
			"TITLE": {album}, "ALBUM": {album}, "TRACKNUMBER": {"1"}, "COMPILATION": {}}); err != nil {
			t.Fatal(err)
		}
	}
	image := []byte("synthetic image")
	song("Group Band/Live/01.ogg", []string{"Group Band", "Featured Singer"}, []string{"Group Band"})
	write("Group Band/artist.jpg", image)
	song("Duo/Joint/01.ogg", []string{"Left Member", "Right Member"}, []string{"Left Member", "Right Member"})
	write(".artists/Group Band.png", image)
	write(".artists/featured_singer.jpg", image) // the same name, once folded
	write(".artists/Featured Singer.webp", image)
	write(".artists/Left Member.jpg", image)
	write(".artists/Nobody Here.jpg", image)

	check := func(when string, want map[string]string) {
		t.Helper()
		for name, rel := range want {
			ar, err := e.st.GetArtist(e.ctx, util.ArtistID(name), "")
			if err != nil {
				t.Fatalf("%s: artist %s: %v", when, name, err)
			}
			got := filepath.ToSlash(ar.ImagePath)
			if rel == "" && got != "" || rel != "" && !strings.HasSuffix(got, "/"+rel) {
				t.Errorf("%s: %s image %q, want %q", when, name, got, rel)
			}
		}
	}
	e.run(false)
	check("scan", map[string]string{
		"Group Band":      ".artists/Group Band.png", // before its artist.jpg
		"Featured Singer": ".artists/Featured Singer.webp",
		"Left Member":     ".artists/Left Member.jpg",
		"Right Member":    "",
	})

	// A rescanned album's featured artist gets its picture without a full scan.
	write(".artists/Late Guest.jpg", image)
	song("Group Band/Second/01.ogg", []string{"Group Band", "Late Guest"}, []string{"Group Band"})
	if err := e.sc.RescanDir(e.ctx, e.lib.ID, "Group Band/Second"); err != nil {
		t.Fatal(err)
	}
	check("rescan", map[string]string{"Late Guest": ".artists/Late Guest.jpg"})

	// Without its named image, the group falls back to its folder's artist.jpg.
	if err := os.Remove(e.abs(".artists/Group Band.png")); err != nil {
		t.Fatal(err)
	}
	e.run(false)
	check("removed", map[string]string{"Group Band": "Group Band/artist.jpg", "Featured Singer": ".artists/Featured Singer.webp"})
}
