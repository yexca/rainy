package util

import (
	"fmt"
	"testing"
)

func TestIsInstrumentalTitle(t *testing.T) {
	marked := []string{
		"Song (Instrumental)",
		"Song (instrumental ver.)",
		"Song [Inst.]",
		"Song (Inst)",
		"Song (TV Size Inst.)",
		"Song (Off Vocal Ver.)",
		"Song (off-vocal)",
		"Song -Instrumental-",
		"Song ~off vocal~",
		"Song 〜Off Vocal〜",
		"Song – Instrumental",
		"Song - Karaoke Version",
		"Song / off vocal",
		"Song (Original Karaoke)",
		"Song (Backing Track)",
		"Song (No Vocals)",
		"Song (Without Vocal)",
		"Song (Vocal Off)",
		"Song (MR)",
		"Song (Remastered) [Instrumental]",
		"Song (TV Size) - Instrumental",
		"Ｓｏｎｇ（Ｉｎｓｔｒｕｍｅｎｔａｌ）",
		"歌名 (伴奏)",
		"歌名（伴奏版）",
		"歌名【纯伴奏】",
		"歌名 - 伴奏",
		"歌名伴奏",
		"歌名 伴奏版",
		"歌名 (无人声版)",
		"歌名 (卡拉OK)",
		"曲名 (オリジナル・カラオケ)",
		"曲名 -off vocal-",
		"曲名 (オフボーカル)",
		"曲名 (インストゥルメンタル)",
		"曲名カラオケ版",
		"曲名 インスト ver.",
		"노래 (반주)",
		"Song Off Vocal",
		"Song Instrumental Ver.",
		"Song (Inst. [TV Size])",
		"Song [Off Vocal (Short)]",
		"Song (Instrumental Ver. 2)",
		"Song (Karaoke, Remastered)",
		// One space ends a note and starts the next.
		"Song -Live- -Instrumental-",
		// Spaces outside ASCII, half-width kana, and a decomposed title.
		"Song\u2028-\u2028Instrumental",
		" - 曲名 (No Vocals)",
		" - 歌名伴奏",
		"曲名 (ｶﾗｵｹ)",
		"\u1102\u1169\u1105\u1162 (\u1107\u1161\u11ab\u110c\u116e)",
	}
	for _, title := range marked {
		if !IsInstrumentalTitle(title) {
			t.Errorf("IsInstrumentalTitle(%q) = false", title)
		}
	}
	plain := []string{
		"Song",
		"Instrumental",
		"(Instrumental)",
		"伴奏",
		"Instrumental (Live)",
		"Karaoke (feat. Someone)",
		"Song Instrumental",
		"Example Karaoke",
		"Song (Instant Mix)",
		"Song (Acoustic)",
		"Song (TV Size)",
		"Song (Remix)",
		"Song (A Cappella)",
		"Mr. Example (Remix)",
		"Song (Mr. Edit)",
		"X-Ray - Y",
		"无伴奏合唱",
		"歌名 (无伴奏)",
		"纯音乐",
		"歌名 (纯音乐版)",
		// Ordinary titles that end in a marker word, and markers inside a name or credit.
		"曲名カラオケ",
		"ひとりカラオケ",
		"曲名インストゥルメンタル",
		"Song (feat. Karaoke Kid)",
		"Song (with The Instrumentals)",
		"Song (Live) - Instrumental Hall",
		"",
		"Song (instrumentalist)",
		"Song (Inst.2)",
		"Song Instrumental) (Live",
	}
	for _, title := range plain {
		if IsInstrumentalTitle(title) {
			t.Errorf("IsInstrumentalTitle(%q) = true", title)
		}
	}
}

// A page of 1,000 tracks, the largest the API returns. "marked" is the worst case: every title has a marker.
func BenchmarkIsInstrumentalTitle(b *testing.B) {
	pages := map[string][]string{
		"library": {"Example Song", "Second Example (Live at Example Hall)", "Mr. Example", "曲名のれい", "歌名示例", "Example Title (feat. Someone)",
			"Une Chanson d'Été", "Example (Remastered 2011)", "노래 제목", "Example Song (Instrumental)"},
		"marked": {"Song (Instrumental)", "Song -off vocal-", "歌名 (伴奏)", "曲名カラオケ版", "Song (Inst. [TV Size])"},
	}
	for name, titles := range pages {
		page := make([]string, 1000)
		for i := range page {
			page[i] = fmt.Sprintf("%s %d", titles[i%len(titles)], i)
			if name == "marked" {
				page[i] = fmt.Sprintf("%d %s", i, titles[i%len(titles)])
			}
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, title := range page {
					IsInstrumentalTitle(title)
				}
			}
		})
	}
}
