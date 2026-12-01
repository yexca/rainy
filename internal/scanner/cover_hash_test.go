package scanner

import (
	"testing"

	"rainy/internal/model"
)

// Songs embedding the same picture share one cover-art id; a library indexed before scans
// hashed pictures gets its hashes on the next quick scan without its tracks counting as
// updated or changing updated_at.
func TestSharedEmbeddedCovers(t *testing.T) {
	e := newEnv(t)
	e.run(false)
	album := "示例歌手1/测试专辑1 (2021)/"
	songs := []string{"01 测试专辑1.mp3", "02 测试歌曲1.mp3", "03 测试歌曲2.mp3"}
	first := e.byPath(album + songs[0])
	if !first.HasCover || len(first.CoverHash) != 64 {
		t.Fatalf("hash after scan: cover=%v hash=%q", first.HasCover, first.CoverHash)
	}
	for _, s := range songs[1:] {
		if tr := e.byPath(album + s); tr.CoverHash != first.CoverHash || tr.CoverArt != first.CoverArt {
			t.Errorf("%s: hash %q cover %q, want %q", s, tr.CoverHash, tr.CoverArt, first.CoverArt)
		}
	}
	if tr := e.byPath("示例歌手1/测试专辑2 (2019)/01 测试专辑2.flac"); tr.HasCover {
		t.Errorf("folder-image album has an embedded picture: %+v", tr)
	}

	// The state before migration 0017: pictures indexed without a hash.
	before := map[string]model.Track{}
	for _, tr := range e.tracks("") {
		before[tr.ID] = tr
	}
	if _, err := e.st.DB().W.ExecContext(e.ctx, `UPDATE tracks SET cover_hash = ''`); err != nil {
		t.Fatal(err)
	}
	if tr := e.byPath(album + songs[1]); tr.CoverArt == first.CoverArt {
		t.Fatalf("unhashed tracks still share %q", tr.CoverArt)
	}
	if st := e.run(false); counts(st) != [4]int{} || st.Errors != 0 {
		t.Fatalf("backfill scan: %+v", st)
	}
	for _, tr := range e.tracks("") {
		old := before[tr.ID]
		if tr.CoverHash != old.CoverHash || tr.CoverArt != old.CoverArt || tr.UpdatedAt != old.UpdatedAt {
			t.Errorf("%s after backfill: hash %q→%q cover %q→%q updated %d→%d", tr.Path,
				old.CoverHash, tr.CoverHash, old.CoverArt, tr.CoverArt, old.UpdatedAt, tr.UpdatedAt)
		}
	}
}
