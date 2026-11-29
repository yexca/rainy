package util

import (
	"reflect"
	"testing"
)

func TestSplitArtists(t *testing.T) {
	seps := []string{"/", "&", "feat.", "、", ","}
	cases := []struct {
		in   []string
		seps []string
		want []string
	}{
		{[]string{"Up/Down"}, nil, []string{"Up/Down"}},
		{[]string{" テスト歌手A ", "テスト歌手B", "テスト歌手A"}, nil, []string{"テスト歌手A", "テスト歌手B"}},
		{[]string{"テスト歌手A、テスト歌手B"}, seps, []string{"テスト歌手A", "テスト歌手B"}},
		{[]string{"A feat. B"}, seps, []string{"A", "B"}},
		{[]string{"A (Feat. B)"}, seps, []string{"A", "B"}},
		{[]string{"A [feat. B & C]"}, seps, []string{"A", "B", "C"}},
		{[]string{"Defeat.Me"}, seps, []string{"Defeat.Me"}}, // a word separator matches whole words only
		{[]string{"A / B", "b"}, seps, []string{"A", "B"}},
		{[]string{"(K)NoW_NAME"}, seps, []string{"(K)NoW_NAME"}},
		{[]string{"", " / "}, seps, []string{}},
	}
	for _, c := range cases {
		if got := SplitArtists(c.in, c.seps); !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArtists(%q, %q) = %q, want %q", c.in, c.seps, got, c.want)
		}
	}
}
