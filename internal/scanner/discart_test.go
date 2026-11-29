package scanner

import (
	"maps"
	"os"
	"testing"
)

// Scans find disc art next to an album's tracks: a numbered image names its disc, a numberless
// one belongs to its folder's disc (a disc folder before the album folder), and discs the
// album does not have are ignored. Removing an image drops it on the next rescan.
func TestDiscArt(t *testing.T) {
	e := newEnv(t)
	img, err := os.ReadFile(e.abs("示例歌手1/测试专辑2 (2019)/cover.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	multi := "Synthetic Artist 1/Synthetic Album 1"
	single := "Synthetic Artist 4/Synthetic Album 4"
	for _, rel := range []string{
		multi + "/CD1/disc.jpg", multi + "/disc.jpg", multi + "/cd2.jpg", multi + "/disc3.jpg",
		single + "/Disc 1.jpg", single + "/notes.jpg",
	} {
		if err := os.WriteFile(e.abs(rel), img, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e.run(false)

	art := func(name string) map[int]string {
		t.Helper()
		all, err := e.st.ListDiscArt(e.ctx)
		if err != nil {
			t.Fatal(err)
		}
		return all[e.album(name).ID]
	}
	if got, want := art("Synthetic Album 1"), map[int]string{1: e.abs(multi + "/CD1/disc.jpg"), 2: e.abs(multi + "/cd2.jpg")}; !maps.Equal(got, want) {
		t.Fatalf("multi-disc art = %v, want %v", got, want)
	}
	if got, want := art("Synthetic Album 4"), map[int]string{1: e.abs(single + "/Disc 1.jpg")}; !maps.Equal(got, want) {
		t.Fatalf("single-disc art = %v, want %v", got, want)
	}
	if got := art("测试专辑2"); len(got) != 0 {
		t.Fatalf("album without disc art: %v", got)
	}

	// The album folder's numberless image takes over disc 1; the album version moves on.
	before := e.album("Synthetic Album 1")
	if err := os.Remove(e.abs(multi + "/CD1/disc.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := e.sc.RescanDir(e.ctx, e.lib.ID, multi); err != nil {
		t.Fatal(err)
	}
	if got := art("Synthetic Album 1"); got[1] != e.abs(multi+"/disc.jpg") || len(got) != 2 {
		t.Fatalf("after removing CD1/disc.jpg: %v", got)
	}
	if after := e.album("Synthetic Album 1"); after.UpdatedAt <= before.UpdatedAt {
		t.Fatalf("updated_at not bumped: %d → %d", before.UpdatedAt, after.UpdatedAt)
	}
	if err := os.Remove(e.abs(single + "/Disc 1.jpg")); err != nil {
		t.Fatal(err)
	}
	e.run(false)
	if got := art("Synthetic Album 4"); len(got) != 0 {
		t.Fatalf("removed disc art kept: %v", got)
	}
}
