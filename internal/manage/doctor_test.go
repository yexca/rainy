package manage

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

// gbkMojibake returns s encoded as GBK and wrongly decoded as Latin-1.
func gbkMojibake(t *testing.T, s string) string {
	t.Helper()
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func TestIssues(t *testing.T) {
	e := newEnv(t)
	sum, err := e.issueCounts(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range IssueTypes {
		if _, ok := sum[typ]; !ok {
			t.Errorf("summary lacks %s", typ)
		}
	}
	if sum[IssueMissingTags] != 1 || sum[IssueDuplicates] != 0 || sum[IssueAlbumDupes] != 0 || sum[IssueMissingFiles] != 0 {
		t.Fatalf("summary %v", sum)
	}
	items, total, err := e.svc.Issues(e.ctx, e.user.ID, IssueMissingTags, 0, 10)
	if err != nil || total != 1 || len(items) != 1 || items[0].Tracks[0].Path != "Unsorted/untagged demo.mp3" ||
		!strings.Contains(items[0].Message, "artist") || !slices.Contains(items[0].Fields, "ARTIST") {
		t.Fatalf("missing tags %+v %d %v", items, total, err)
	}

	// No cover: every seeded album; giving one a folder image removes it from the list.
	albums, n, _ := e.st.ListAlbums(e.ctx, store.AlbumQuery{})
	if sum[IssueNoCover] != n || n == 0 {
		t.Fatalf("no_cover %d of %d albums", sum[IssueNoCover], n)
	}
	if err := e.st.SetAlbumCoverPath(e.ctx, albums[0].ID, e.abs("x/cover.jpg")); err != nil {
		t.Fatal(err)
	}
	items, total, err = e.svc.Issues(e.ctx, e.user.ID, IssueNoCover, 0, 100)
	if err != nil || total != n-1 || len(items) != n-1 || items[0].Album == nil || len(items[0].Tracks) == 0 {
		t.Fatalf("no cover %d %v", total, err)
	}

	// Duplicates: same normalized artist + title within 2 s.
	orig := e.track("Synthetic Artist 3/Synthetic Album 3/01 Synthetic Album 3.opus")
	dup := model.Track{LibraryID: e.lib.ID, Path: "Dupes/synthetic album 3.mp3", Title: "SYNTHETIC  ALBUM 3", Artist: "synthetic artist 3",
		Album: "Dupes", AlbumArtist: "x", AlbumID: "d", ArtistID: "a", AlbumArtistID: "x", Duration: orig.Duration + 1.5}
	far := dup
	far.Path, far.Duration = "Dupes/long.mp3", orig.Duration+30
	if err := e.st.UpsertTracks(e.ctx, []model.Track{dup, far}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.issueCounts(e.ctx); err != nil { // the tracks came after the last check
		t.Fatal(err)
	}
	items, total, err = e.svc.Issues(e.ctx, e.user.ID, IssueDuplicates, 0, 10)
	if err != nil || total != 1 || len(items[0].Tracks) != 2 {
		t.Fatalf("duplicates %+v %d %v", items, total, err)
	}
	if _, _, err := e.svc.Issues(e.ctx, e.user.ID, "bogus", 0, 10); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("unknown type: %v", err)
	}
}

// The doctor checks only when asked and serves its last report: a problem that appears
// later waits for the next check, and a problem fixed since leaves the list and the counts
// when its page is listed.
func TestDoctorKeepsTheLastReport(t *testing.T) {
	e := newEnv(t)
	if rep := e.svc.IssueReport(e.ctx); rep.CheckedAt != nil || rep.Counts != nil || rep.Running {
		t.Fatalf("report before a check %+v", rep)
	}
	if items, total, err := e.svc.Issues(e.ctx, e.user.ID, IssueMissingTags, 0, 10); err != nil || total != 0 || items == nil || len(items) != 0 {
		t.Fatalf("issues before a check %+v %d %v", items, total, err)
	}
	if _, err := e.issueCounts(e.ctx); err != nil {
		t.Fatal(err)
	}
	rep := e.svc.IssueReport(e.ctx)
	if rep.CheckedAt == nil || *rep.CheckedAt == 0 || rep.Counts[IssueMissingTags] != 1 {
		t.Fatalf("report %+v", rep)
	}

	// A new untagged track is not reported until the next check.
	untagged := e.track("Unsorted/untagged demo.mp3")
	extra := *untagged
	extra.ID, extra.Path, extra.Filename = "", "Unsorted/another demo.mp3", "another demo.mp3"
	extra.Title = "another demo"
	if err := e.st.UpsertTracks(e.ctx, []model.Track{extra}); err != nil {
		t.Fatal(err)
	}
	if items, total, _ := e.svc.Issues(e.ctx, e.user.ID, IssueMissingTags, 0, 10); total != 1 || len(items) != 1 {
		t.Fatalf("listed before the next check: %d", total)
	}
	sum, err := e.issueCounts(e.ctx)
	if err != nil || sum[IssueMissingTags] != 2 {
		t.Fatalf("after the next check %v %v", sum, err)
	}

	// Tagging one fixes it: listing drops it, and the counts follow.
	fixed := *untagged
	fixed.Title, fixed.Artist, fixed.Album, fixed.TrackNumber = "Tagged", "Someone", "Something", 1
	if err := e.st.UpsertTracks(e.ctx, []model.Track{fixed}); err != nil {
		t.Fatal(err)
	}
	items, total, err := e.svc.Issues(e.ctx, e.user.ID, IssueMissingTags, 0, 10)
	if err != nil || total != 1 || len(items) != 1 || items[0].Tracks[0].Path != "Unsorted/another demo.mp3" {
		t.Fatalf("after a fix %+v %d %v", items, total, err)
	}
	if rep := e.svc.IssueReport(e.ctx); rep.Counts[IssueMissingTags] != 1 {
		t.Fatalf("counts after a fix %v", rep.Counts)
	}
}

// Checks asked for at the same time in one scope share a run, and all of them get its report.
func TestConcurrentChecks(t *testing.T) {
	e := newEnv(t)
	reports := make([]*IssueReport, 4)
	errs := make([]error, len(reports))
	var wg sync.WaitGroup
	for i := range reports {
		wg.Go(func() { reports[i], errs[i] = e.svc.CheckIssues(e.ctx) })
	}
	wg.Wait()
	for i, rep := range reports {
		if errs[i] != nil || rep.CheckedAt == nil || rep.Running || rep.Counts[IssueMissingTags] != 1 {
			t.Fatalf("check %d: %+v %v", i, rep, errs[i])
		}
	}
	if rep := e.svc.IssueReport(e.ctx); rep.Running || rep.CheckedAt == nil {
		t.Fatalf("after the checks %+v", rep)
	}
}

// A page re-checks its issues without holding the report's lock, so the summary is not held
// up; a list another page stored meanwhile is kept.
func TestPrunePageReleasesTheReport(t *testing.T) {
	rep := &doctorReport{missingTags: []string{"a", "b", "c"}}
	entered, release := make(chan struct{}), make(chan struct{})
	type result struct {
		page  []string
		total int
		err   error
	}
	done := make(chan result)
	go func() {
		page, total, err := prunePage(rep, &rep.missingTags, 0, 3, func(batch []string) ([][]string, error) {
			close(entered)
			<-release
			return keepIDs(batch, []string{"b", "c"}), nil
		})
		done <- result{page, total, err}
	}()
	<-entered
	if rep := (&Service{doctor: doctorState{reports: map[string]*doctorReport{"tracks": rep}}}).IssueReport(t.Context()); rep.Counts[IssueMissingTags] != 3 {
		t.Fatalf("summary during a page %+v", rep)
	}
	rep.mu.Lock()
	rep.missingTags = []string{"c"} // another page pruned the list meanwhile
	rep.mu.Unlock()
	close(release)
	if r := <-done; r.err != nil || !slices.Equal(r.page, []string{"b", "c"}) || r.total != 1 || !slices.Equal(rep.missingTags, []string{"c"}) {
		t.Fatalf("page %+v list %v", r, rep.missingTags)
	}

	if page, total, err := prunePage(rep, &rep.missingTags, 0, 3, func(batch []string) ([][]string, error) {
		return make([][]string, len(batch)), nil // fixed
	}); err != nil || len(page) != 0 || total != 0 || len(rep.missingTags) != 0 {
		t.Fatalf("after a fix %v %d %v %v", page, total, err, rep.missingTags)
	}
}

// Entries fixed on a later page leave the list without shifting the pages already shown;
// an entry that splits takes the place of the one it was.
func TestPrunedPages(t *testing.T) {
	list := []string{"a", "b", "c", "d", "e"}
	verify := func(batch []string) ([][]string, error) {
		out := make([][]string, len(batch))
		for i, v := range batch {
			switch v {
			case "c": // fixed
			case "d":
				out[i] = []string{"d1", "d2"}
			default:
				out[i] = []string{v}
			}
		}
		return out, nil
	}
	next, page, err := pruned(list, 1, 2, verify)
	if err != nil || !slices.Equal(page, []string{"b", "d1"}) || !slices.Equal(next, []string{"a", "b", "d1", "d2", "e"}) {
		t.Fatalf("page %v list %v %v", page, next, err)
	}
	if next, page, _ := pruned(next, 5, 2, verify); page != nil || len(next) != 5 {
		t.Fatalf("past the end %v %v", page, next)
	}
}

// An album that merged two copies of a release lists the same song twice, often under
// different artist spellings; the album check reports each such set once.
func TestAlbumDuplicates(t *testing.T) {
	e := newEnv(t)
	trk := func(path, title, artist, album string, disc, track int, dur float64) model.Track {
		return model.Track{LibraryID: e.lib.ID, Path: path, Title: title, Artist: artist, Album: album,
			AlbumArtist: "Merged Circle", AlbumID: "merged-" + album, ArtistID: "a", AlbumArtistID: "c",
			DiscNumber: disc, TrackNumber: track, Duration: dur}
	}
	if err := e.st.UpsertTracks(e.ctx, []model.Track{
		// Same title and length, artists differ, numbers match too: one group.
		trk("Merged/A/01 Song.flac", "Synthetic Song", "Singer", "A", 1, 1, 200),
		trk("Merged/A copy/01 Song.flac", "synthetic  SONG", "Singer / Guest", "A", 1, 1, 201),
		// Same disc and track number, different titles: a group.
		trk("Merged/A/02 Two.flac", "Track Two", "Singer", "A", 1, 2, 180),
		trk("Merged/A copy/02 Second.flac", "Second Track", "Guest", "A", 1, 2, 240),
		// Same title, far apart in length (a remix): not a duplicate.
		trk("Merged/A/03 Song.flac", "Synthetic Song", "Singer", "A", 1, 3, 320),
		// No track numbers and different titles: not a duplicate.
		trk("Merged/A/Bonus one.flac", "Bonus One", "Singer", "A", 0, 0, 100),
		trk("Merged/A/Bonus two.flac", "Bonus Two", "Singer", "A", 0, 0, 110),
		// Same artist and title: the duplicates check reports it, the album check does not.
		trk("Merged/A/05 Same.flac", "Same Everywhere", "Singer", "A", 1, 5, 150),
		trk("Merged/A copy/05 Same.flac", "Same Everywhere", "Singer", "A", 1, 5, 150),
		// The same song on another album is not an album duplicate.
		trk("Merged/B/01 Song.flac", "Synthetic Song", "Other", "B", 1, 1, 200),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.RefreshAll(e.ctx); err != nil {
		t.Fatal(err)
	}
	sum, err := e.issueCounts(e.ctx)
	if err != nil || sum[IssueAlbumDupes] != 2 || sum[IssueDuplicates] != 1 {
		t.Fatalf("summary %v %v", sum, err)
	}
	items, total, err := e.svc.Issues(e.ctx, e.user.ID, IssueAlbumDupes, 0, 10)
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("album duplicates %+v %d %v", items, total, err)
	}
	paths := func(is Issue) []string {
		var out []string
		for _, tr := range is.Tracks {
			out = append(out, tr.Path)
		}
		return out
	}
	// Tracks of a group are in disc, track, then path order.
	if got := paths(items[0]); !slices.Equal(got, []string{"Merged/A copy/01 Song.flac", "Merged/A/01 Song.flac"}) ||
		items[0].Message != `2 copies of "synthetic  SONG" on this album` || items[0].Shared != SharedTitle || items[0].Album == nil || items[0].Album.ID != "merged-A" {
		t.Fatalf("title group %v %q %+v", got, items[0].Message, items[0].Album)
	}
	if got := paths(items[1]); !slices.Equal(got, []string{"Merged/A copy/02 Second.flac", "Merged/A/02 Two.flac"}) ||
		items[1].Message != "2 tracks numbered disc 1, track 2" || items[1].Shared != SharedNumber {
		t.Fatalf("number group %v %q", got, items[1].Message)
	}
	if next, total, err := e.svc.Issues(e.ctx, e.user.ID, IssueAlbumDupes, 1, 10); err != nil || total != 2 || len(next) != 1 || next[0].Key != items[1].Key {
		t.Fatalf("second page %+v %d %v", next, total, err)
	}
}

func TestEncodingFromDBFields(t *testing.T) {
	e := newEnv(t)
	tr := e.track("Unsorted/untagged demo.mp3")
	tr.Title = gbkMojibake(t, "你好世界")
	if err := e.st.UpsertTracks(e.ctx, []model.Track{*tr}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.issueCounts(e.ctx); err != nil {
		t.Fatal(err)
	}
	items, total, err := e.svc.Issues(e.ctx, e.user.ID, IssueEncoding, 0, 10)
	if err != nil || total != 1 || items[0].Tracks[0].ID != tr.ID || !strings.Contains(items[0].Message, "TITLE") ||
		!slices.Equal(items[0].Fields, []string{"TITLE"}) || items[0].Encoding == "" {
		t.Fatalf("encoding issues %+v %d %v", items, total, err)
	}
}

func TestEncodingFixRawTags(t *testing.T) {
	e := newEnv(t)
	rel := "示例歌手1/测试专辑1 (2021)/02 测试歌曲1.mp3"
	requireTags(t, e.abs(rel))
	tr := e.track(rel)
	bad := gbkMojibake(t, "测试歌曲1")
	if err := tags.Write(e.abs(rel), map[string][]string{"TITLE": {bad}}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := tags.ReadRaw(e.abs(rel)); !slices.Equal(raw["TITLE"], []string{bad}) {
		t.Skipf("tag round trip changed the mojibake: %q", raw["TITLE"])
	}
	sum, err := e.issueCounts(e.ctx)
	if err != nil || sum[IssueEncoding] != 1 {
		t.Fatalf("summary %v %v", sum, err)
	}
	prev, err := e.svc.Encoding(e.ctx, e.user, []string{tr.ID}, false)
	if err != nil || len(prev.Items) != 1 || prev.Result != nil {
		t.Fatalf("preview %+v %v", prev, err)
	}
	if c := prev.Items[0].Changes["TITLE"]; prev.Items[0].Encoding != "gbk" || !slices.Equal(c.New, []string{"测试歌曲1"}) {
		t.Fatalf("fix %+v", prev.Items[0])
	}
	if raw, _ := tags.ReadRaw(e.abs(rel)); raw["TITLE"][0] != bad {
		t.Fatal("preview wrote the file")
	}
	res, err := e.svc.Encoding(e.ctx, e.user, nil, true) // nil = every detected issue
	if err != nil || res.Result == nil || len(res.Result.Updated) != 1 || len(res.Result.Errors) != 0 {
		t.Fatalf("apply %+v %v", res, err)
	}
	if raw, _ := tags.ReadRaw(e.abs(rel)); raw["TITLE"][0] != "测试歌曲1" {
		t.Fatalf("not fixed: %q", raw["TITLE"])
	}
	if acts := e.logActions(tr.ID); len(acts) != 1 || acts[0] != "encoding" {
		t.Fatalf("log %v", acts)
	}
	if sum, _ := e.issueCounts(e.ctx); sum[IssueEncoding] != 0 {
		t.Fatalf("still reported: %v", sum)
	}
}

// "Fix all" names no tracks, so the limit on named ones must not refuse a library with more garbled tracks.
func TestEncodingOfEveryFlaggedTrackHasNoLimit(t *testing.T) {
	e := newEnv(t)
	rel := "示例歌手1/测试专辑1 (2021)/02 测试歌曲1.mp3"
	requireTags(t, e.abs(rel))
	bad := gbkMojibake(t, "测试歌曲1")
	if err := tags.Write(e.abs(rel), map[string][]string{"TITLE": {bad}}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := tags.ReadRaw(e.abs(rel)); !slices.Equal(raw["TITLE"], []string{bad}) {
		t.Skipf("tag round trip changed the mojibake: %q", raw["TITLE"])
	}
	// Paths outside the library, which are refused without a look at the disk, keep the test fast.
	flagged := make([]model.Track, maxBatch)
	ids := make([]string, 0, maxBatch+1)
	for i := range flagged {
		flagged[i] = model.Track{ID: util.NewID(), LibraryID: e.lib.ID, Path: fmt.Sprintf("../%d.mp3", i), Dir: "..",
			Title: bad, Artist: "A", Album: "B", AlbumArtist: "A", Suffix: "mp3"}
		ids = append(ids, flagged[i].ID)
	}
	if err := e.st.UpsertTracks(e.ctx, flagged); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Encoding(e.ctx, e.user, nil, false)
	if err != nil || len(res.Items) != 1 || res.Items[0].Path != rel {
		t.Fatalf("every flagged track: %+v %v", res, err)
	}
	if _, err := e.svc.Encoding(e.ctx, e.user, append(ids, e.track(rel).ID), false); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("%d named tracks: %v", maxBatch+1, err)
	}
}

func TestListFolder(t *testing.T) {
	e := newEnv(t)
	root, err := e.svc.ListFolder(e.ctx, 0, "", e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if root.Parent != nil || root.Dir != "" || !root.Writable || len(root.Folders) != 8 {
		t.Fatalf("root %+v", root)
	}
	l, err := e.svc.ListFolder(e.ctx, e.lib.ID, "/示例歌手1/测试专辑1 (2021)/", e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if l.Parent == nil || *l.Parent != "示例歌手1" || len(l.Folders) != 0 || len(l.Files) != 6 {
		t.Fatalf("listing %+v", l)
	}
	if f := l.Files[0]; f.Name != "01 测试专辑1.mp3" || !f.IsAudio || f.TrackID == nil || f.Track == nil || f.Path != "示例歌手1/测试专辑1 (2021)/01 测试专辑1.mp3" {
		t.Fatalf("file %+v", f)
	}
	art, _ := e.svc.ListFolder(e.ctx, e.lib.ID, "示例歌手1", e.user.ID)
	if len(art.Files) != 1 || !art.Files[0].IsImage || art.Files[0].TrackID != nil {
		t.Fatalf("artist dir %+v", art.Files)
	}
	for _, bad := range []string{"../x", "nope"} {
		if _, err := e.svc.ListFolder(e.ctx, e.lib.ID, bad, e.user.ID); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := e.svc.RescanFolder(e.ctx, e.lib.ID, "示例歌手1"); err != nil {
		t.Fatal(err)
	}
}

func pngImage(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPrepareCover(t *testing.T) {
	small := pngImage(t, 300, 300)
	pc, err := prepareCover(small)
	if err != nil || pc.ext != "png" || !bytes.Equal(pc.data, small) {
		t.Fatalf("small png must be kept: %v", err)
	}
	big := pngImage(t, 2000, 1000)
	pc, err = prepareCover(big)
	if err != nil || pc.ext != "jpg" {
		t.Fatalf("big: %v", err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(pc.data))
	if err != nil || format != "jpeg" || cfg.Width != 1400 || cfg.Height != 700 {
		t.Fatalf("resized %v %s %dx%d", err, format, cfg.Width, cfg.Height)
	}
	for _, bad := range [][]byte{nil, []byte("not an image")} {
		if _, err := prepareCover(bad); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("bad image accepted: %v", err)
		}
	}
}

func TestSetAndRemoveCover(t *testing.T) {
	e := newEnv(t)
	dir := "Synthetic Artist 1/Synthetic Album 1/CD1"
	rel := dir + "/1-01 Synthetic Track 1.flac"
	requireTags(t, e.abs(rel))
	tr := e.track(rel)
	if err := os.WriteFile(e.abs(dir+"/Cover.PNG"), pngImage(t, 10, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.SetCover(e.ctx, e.user, CoverRequest{TrackIDs: []string{tr.ID}, Embed: true, SaveToFolder: true, Image: pngImage(t, 1800, 1800)})
	if err != nil || len(res.Errors) != 0 || len(res.Updated) != 1 {
		t.Fatalf("set cover %+v %v", res, err)
	}
	pic, err := tags.ReadPicture(e.abs(rel))
	if err != nil || len(pic) == 0 {
		t.Fatalf("picture not embedded: %v", err)
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(pic)); err != nil || format != "jpeg" || cfg.Width != 1400 {
		t.Fatalf("embedded %s %d %v", format, cfg.Width, err)
	}
	if !e.exists(dir+"/cover.jpg") || e.exists(dir+"/Cover.PNG") {
		t.Fatal("folder image not saved / old variant not removed")
	}
	al, _ := e.st.GetAlbum(e.ctx, tr.AlbumID, "")
	if al.CoverPath != e.abs(dir+"/cover.jpg") {
		t.Fatalf("album cover path %q", al.CoverPath)
	}
	if data, ctype, err := e.svc.Picture(e.ctx, tr.ID); err != nil || ctype != "image/jpeg" || len(data) == 0 {
		t.Fatalf("picture endpoint %s %v", ctype, err)
	}

	res, err = e.svc.RemoveCover(e.ctx, e.user, RemoveCoverRequest{TrackIDs: []string{tr.ID}, RemoveFolderImage: true})
	if err != nil || len(res.Errors) != 0 {
		t.Fatalf("remove %+v %v", res, err)
	}
	if e.exists(dir + "/cover.jpg") {
		t.Fatal("folder image not removed")
	}
	// The trash holds Cover.PNG (replaced by SetCover) and the cover.jpg removed now.
	if trash, _ := e.svc.ListTrash(e.ctx); len(trash) != 2 || trash[0].OriginalPath != dir+"/cover.jpg" {
		t.Fatalf("folder image must go to the trash: %+v", trash)
	}
	if al, _ := e.st.GetAlbum(e.ctx, tr.AlbumID, ""); al.CoverPath != "" {
		t.Fatalf("album cover path not cleared: %q", al.CoverPath)
	}
	if pic, _ := tags.ReadPicture(e.abs(rel)); len(pic) != 0 {
		t.Fatal("embedded picture not removed")
	}
	if acts := e.logActions(tr.ID); len(acts) != 2 || acts[0] != "cover" {
		t.Fatalf("log %v", acts)
	}
}

// A manager limited to some libraries sees, and counts, only the issues of those libraries.
func TestIssuesFollowTheLibraryScope(t *testing.T) {
	e := newEnv(t)
	other := &model.Library{Name: "other", Path: t.TempDir()}
	if err := e.st.CreateLibrary(e.ctx, other); err != nil {
		t.Fatal(err)
	}
	trk := func(lib int64, path, album string) model.Track {
		return model.Track{LibraryID: lib, Path: path, Title: "Twice", Artist: "Singer of " + path, Album: album,
			AlbumArtist: "Singer", AlbumID: "scope-" + album, ArtistID: "s-" + album, AlbumArtistID: "s",
			DiscNumber: 1, TrackNumber: 1, Duration: 200}
	}
	if err := e.st.UpsertTracks(e.ctx, []model.Track{
		trk(e.lib.ID, "Mine/01 Twice.flac", "Mine"), trk(e.lib.ID, "Mine/01 Twice copy.flac", "Mine"),
		trk(other.ID, "Theirs/01 Twice.flac", "Theirs"), trk(other.ID, "Theirs/01 Twice copy.flac", "Theirs"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.RefreshAll(e.ctx); err != nil {
		t.Fatal(err)
	}
	if sum, err := e.issueCounts(e.ctx); err != nil || sum[IssueAlbumDupes] != 2 {
		t.Fatalf("unscoped summary %v %v", sum, err)
	}
	scoped := store.WithLibraryScope(e.ctx, []int64{e.lib.ID})
	sum, err := e.issueCounts(scoped)
	if err != nil || sum[IssueAlbumDupes] != 1 {
		t.Fatalf("scoped summary %v %v", sum, err)
	}
	items, total, err := e.svc.Issues(scoped, e.user.ID, IssueAlbumDupes, 0, 10)
	if err != nil || total != 1 || len(items) != 1 || items[0].Album == nil || items[0].Album.ID != "scope-Mine" {
		t.Fatalf("scoped album duplicates %+v %d %v", items, total, err)
	}
}
