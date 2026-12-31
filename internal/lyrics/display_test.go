package lyrics

import (
	"reflect"
	"testing"
)

func TestSplitBilingual(t *testing.T) {
	for _, c := range []struct{ line, original, translation string }{
		// Japanese, Korean and English originals before a Chinese translation.
		{"君の名前を呼んだ 我呼唤了你的名字", "君の名前を呼んだ", "我呼唤了你的名字"},
		{"사랑해 我爱你", "사랑해", "我爱你"},
		{"Hello, my old friend 你好，老朋友", "Hello, my old friend", "你好，老朋友"},
		// Spaces inside the translation and kanji words inside the original.
		{"夢 を見た 做了 一个梦", "夢 を見た", "做了 一个梦"},
		{"Route 66 66号公路", "Route 66", "66号公路"},
		{"La la la ♪ 啦啦啦", "La la la ♪", "啦啦啦"},
		// A few Latin letters inside the Chinese translation.
		{"白いTシャツを着て　出かけよう 穿上白色T恤出发吧", "白いTシャツを着て 出かけよう", "穿上白色T恤出发吧"},
		// A Latin or Hangul original followed directly by the translation.
		{"사랑해我爱你", "사랑해", "我爱你"},
		// A bracketed translation that ends the line.
		{"待ってわかってよ「等一下 拜托你理解我」", "待ってわかってよ", "等一下 拜托你理解我"},
		{"空中散歩のSOS「空中散步的SOS」", "空中散歩のSOS", "空中散步的SOS"},
		{"Deserts were oceans once「沙漠曾是海洋」", "Deserts were oceans once", "沙漠曾是海洋"},
		{"「さよなら」と言った『说了再见』", "「さよなら」と言った", "说了再见"},
		{"Hold me tight (抱紧我)", "Hold me tight", "抱紧我"},
	} {
		if original, translation, ok := splitBilingual(c.line); !ok || original != c.original || translation != c.translation {
			t.Errorf("%q: got %q, %q, %v", c.line, original, translation, ok)
		}
	}
	for _, line := range []string{
		"我们的 love story",
		"我爱你 baby 我的BB宝贝",
		"我却背着我的ABC",
		"君の声が聞こえた我听见了你的声音",
		"Song - 某某 (ソング)",
		"【Singer】",
		"「我爱你」",
		"君に言った「愛してる」",
		"Stay with me (oh yeah)",
		"我们的歌（副歌）",
		"待って「」",
		"Baby 我爱你 baby",
		"作词：某某",
		"夢の中へ 夢の中へ",
		"Just an English line",
		"Café au lait",
		"你好 世界",
		"",
		"♪",
	} {
		if original, translation, ok := splitBilingual(line); ok {
			t.Errorf("%q was split into %q, %q", line, original, translation)
		}
	}
}

func TestDisplay(t *testing.T) {
	words := func(texts ...string) (out []Word) {
		for i, text := range texts {
			out = append(out, Word{Start: int64(i) * 100, End: int64(i)*100 + 100, Text: text})
		}
		return out
	}
	line := func(start int64, text, lang string, words []Word, translations ...Translation) DisplayLine {
		return DisplayLine{Start: start, Text: text, Lang: lang, Translations: append([]Translation{}, translations...), Words: words}
	}
	zh := func(text string) Translation { return Translation{Text: text, Lang: "zh"} }
	for _, c := range []struct {
		name   string
		synced bool
		lines  []Line
		want   []DisplayLine
	}{
		{"pairs lines with the same start", true, []Line{
			{Start: 1000, Text: "Hold my hand"},
			{Start: 1000, Text: "牵着我的手"},
			{Start: 1000, Text: "내 손을 잡아"},
			{Start: 1000, Text: "牵着我的手"},
			{Start: 2000, Text: ""},
			{Start: 2000, Text: "君の名前"},
			{Start: 3000, Text: "Chorus"},
			{Start: 3000, Text: "Chorus"},
		}, []DisplayLine{
			line(1000, "Hold my hand", "", nil, zh("牵着我的手"), Translation{Text: "내 손을 잡아", Lang: "ko"}),
			line(2000, "", "", nil),
			line(2000, "君の名前", "ja", nil),
			line(3000, "Chorus", "", nil),
		}},
		{"splits joined lines when most lines are bilingual", false, []Line{
			{Start: -1, Text: "作词：Someone"},
			{Start: -1, Text: "Hold my hand 牵着我的手"},
			{Start: -1, Text: "Never let go 永不放开"},
			{Start: -1, Text: ""},
			{Start: -1, Text: "Oh oh oh"},
		}, []DisplayLine{
			line(-1, "作词：Someone", "", nil),
			line(-1, "Hold my hand", "", nil, zh("牵着我的手")),
			line(-1, "Never let go", "", nil, zh("永不放开")),
			line(-1, "", "", nil),
			line(-1, "Oh oh oh", "", nil),
		}},
		{"leaves a single joined line alone", true, []Line{
			{Start: 0, Text: "Hold my hand 牵着我的手"},
		}, []DisplayLine{
			line(0, "Hold my hand 牵着我的手", "", nil),
		}},
		{"leaves a mostly monolingual text alone", true, []Line{
			{Start: 0, Text: "愛してる 永遠"},
			{Start: 1000, Text: "君と歩いた 道"},
			{Start: 2000, Text: "忘れないで"},
			{Start: 3000, Text: "また明日"},
		}, []DisplayLine{
			line(0, "愛してる 永遠", "ja", nil),
			line(1000, "君と歩いた 道", "ja", nil),
			line(2000, "忘れないで", "ja", nil),
			line(3000, "また明日", "ja", nil),
		}},
		{"never pairs plain lines", false, []Line{
			{Start: -1, Text: "Same"},
			{Start: -1, Text: "Same"},
		}, []DisplayLine{
			line(-1, "Same", "", nil),
			line(-1, "Same", "", nil),
		}},
		{"keeps the words of the original", true, []Line{
			{Start: 0, Text: "Hold my hand", Words: words("Hold ", "my ", "hand")},
			{Start: 0, Text: "牵着我的手", Words: words("牵着", "我的手")},
			{Start: 1000, Text: "我们的 love"},
		}, []DisplayLine{
			line(0, "Hold my hand", "", words("Hold ", "my ", "hand"), zh("牵着我的手")),
			line(1000, "我们的 love", "", nil),
		}},
		// The words of a joined line end with the original, and go when they do not spell it.
		{"cuts the words of a joined line", true, []Line{
			{Start: 0, Text: "Hold my hand 牵着我的手", Words: words("Hold ", "my ", "hand ", "牵着", "我的手")},
			{Start: 1000, Text: "Never let go 永不放开", Words: words("Never ", "let go 永不", "放开")},
			{Start: 2000, Text: "Come  back 回来", Words: words("Come  ", "back ", "回来")},
		}, []DisplayLine{
			line(0, "Hold my hand", "", words("Hold ", "my ", "hand"), zh("牵着我的手")),
			line(1000, "Never let go", "", words("Never ", "let go"), zh("永不放开")),
			line(2000, "Come back", "", nil, zh("回来")),
		}},
	} {
		l := &Lyrics{Synced: c.synced, Lines: c.lines, Source: SourceLRC, Raw: "raw", Offset: 5, Lang: "xx"}
		want := &Display{Synced: c.synced, Lines: c.want, Source: SourceLRC, Raw: "raw", Offset: 5, Lang: "xx"}
		if got := l.Display(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, want)
		}
	}
}

func TestSegment(t *testing.T) {
	l := &Lyrics{Synced: true, Source: SourceLRC, Raw: "raw", Offset: 5, Lang: "ja", Lines: []Line{
		{Start: 7_999, Text: "before"},
		{Start: 8_000, Text: "lead", Words: []Word{{8_000, 9_000, "le"}, {9_500, 10_500, "ad"}}},
		{Start: 10_500, Text: "first", Words: []Word{{10_500, -1, "first"}}},
		{Start: 19_999, Text: "last"},
		{Start: 20_000, Text: "after"},
	}}
	want := &Lyrics{Synced: true, Source: SourceLRC, Offset: 5, Lang: "ja", Lines: []Line{
		{Start: 0, Text: "lead", Words: []Word{{0, 0, "le"}, {0, 500, "ad"}}, early: 2000},
		{Start: 500, Text: "first", Words: []Word{{500, -1, "first"}}},
		{Start: 9_999, Text: "last"},
	}}
	if got := l.Segment(10_000, 20_000); !reflect.DeepEqual(got, want) {
		t.Errorf("segment:\n got %+v\nwant %+v", got, want)
	}
	if l.Lines[1].Words[0].Start != 8_000 {
		t.Error("cutting changed the lyrics of the file")
	}
	none := &Lyrics{Source: SourceNone, Lines: []Line{}}
	if got := l.Segment(30_000, 40_000); !reflect.DeepEqual(got, none) {
		t.Errorf("segment without lines: %+v", got)
	}
	if got := Parse("one\ntwo").Segment(0, 10_000); !reflect.DeepEqual(got, none) {
		t.Errorf("segment of plain lyrics: %+v", got)
	}
}

// Lines that start at different times are no translations of each other, also when the start of a segment or a positive
// [offset:] moves both to 0.
func TestDisplayKeepsLinesHeldAtTheStartApart(t *testing.T) {
	check := func(name string, l *Lyrics, want ...string) {
		t.Helper()
		var got []string
		for _, line := range l.Display().Lines {
			text := line.Text
			for _, tr := range line.Translations {
				text += " = " + tr.Text
			}
			got = append(got, text)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	album := Parse("[00:58.50]Good night\n[00:58.50]晚安\n[00:59.20]Bye\n[01:00.00]Good morning\n[01:00.00]早安\n[01:05.00]Hello")
	check("a segment", album.Segment(60_000, 120_000), "Good night = 晚安", "Bye", "Good morning = 早安", "Hello")
	check("an offset", Parse("[offset:2000]\n[00:00.50]Title\n[00:01.50]Good morning\n[00:01.50]早安\n[00:02.00]Hello"),
		"Title", "Good morning = 早安", "Hello")
}
