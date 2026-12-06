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
		if got := SplitArtists(c.in, c.seps, nil); !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArtists(%q, %q) = %q, want %q", c.in, c.seps, got, c.want)
		}
	}
}

// Names of the exception list, such as groups, stay whole wherever they fill a part.
func TestSplitArtistsKeepsNames(t *testing.T) {
	seps := []string{"/", "&", "feat.", "、", ","}
	keep := []string{"Synthetic & Band", "Up/Down", "Wind, Rain & Fire", "A & B", "A & B & C"}
	cases := []struct {
		in, want []string
	}{
		{[]string{"Synthetic & Band"}, []string{"Synthetic & Band"}},
		{[]string{"synthetic & band feat. Guest"}, []string{"synthetic & band", "Guest"}},
		{[]string{"Solo & Synthetic & Band"}, []string{"Solo", "Synthetic & Band"}},
		{[]string{"Solo (feat. Synthetic & Band)"}, []string{"Solo", "Synthetic & Band"}},
		{[]string{"Up/Down/Solo", "Wind, Rain & Fire"}, []string{"Up/Down", "Solo", "Wind, Rain & Fire"}},
		{[]string{"A & B & C & D"}, []string{"A & B & C", "D"}},               // the longest name wins
		{[]string{"Synthetic & Bandit"}, []string{"Synthetic", "Bandit"}},     // a name matches only whole
		{[]string{"New Synthetic & Band"}, []string{"New Synthetic", "Band"}}, // and only where a part starts
	}
	for _, c := range cases {
		if got := SplitArtists(c.in, seps, keep); !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArtists(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := SplitArtists([]string{"Synthetic & Band"}, nil, keep); !reflect.DeepEqual(got, []string{"Synthetic & Band"}) {
		t.Errorf("without separators = %q", got)
	}
}
