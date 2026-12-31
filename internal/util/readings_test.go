package util

import (
	"strings"
	"testing"
)

func TestReadings(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"音乐"}, "yin le|yue"},
		{[]string{"重庆"}, "zhong|chong|tong qing"},
		{[]string{"绿"}, "lv|lu"},
		{[]string{"すし", "スシ", "ｽｼ"}, "su shi|si"}, // the same reading is kept once
		{[]string{"你好，世界", "ab天c地"}, "ni hao shi jie/tian/di|de"},
		{[]string{"Plain 100%", "", "한국"}, ""},
	}
	for _, c := range cases {
		if got := Readings(c.in...); got != c.want {
			t.Errorf("Readings(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMatchReadings(t *testing.T) {
	cases := []struct {
		text    string
		yes, no string // search words, separated by spaces
	}{
		// Every reading of a character, and names that are not typed to the end.
		{text: "音乐", yes: "yinyue yinle yue yiny y", no: "inyue yinyuea yueyin"},
		{text: "重庆测试", yes: "chongqing zhongqingceshi qingce chongq", no: "hongqing chongce"},
		{text: "银行长行", yes: "yinhang hangzhang changxing"},
		{text: "女儿 绿色", yes: "nver nuer lvse luse nverlv"},
		{text: "佐々木", yes: "zuozuomu"},
		// Hepburn and other spellings, long vowels written or not.
		{text: "とうきょう", yes: "tokyo toukyou toukyo kyou", no: "tokya"},
		{text: "コーヒー", yes: "kohi koohii kouhii kohii"},
		{text: "おおさか", yes: "osaka oosaka"},
		{text: "しんぶん", yes: "shimbun shinbun sinbun"},
		{text: "いっしょ マッチ がっこう", yes: "issho issyo matchi macchi gakko gakkou"},
		{text: "ジャズ チャチャ シャツ", yes: "jazu zyazu jyazu chacha tyatya shatsu syatu"},
		{text: "ファンタジー ヴァイオリン ウィーク チェリー", yes: "fantaji fantajii vaiorin wiiku cheri"},
		{text: "こんにちは", yes: "konnichiwa konnichiha konniti"},
		{text: "みすゞ ねぇ", yes: "misuzu nee ne"},
		// A word spans spaces and punctuation, but not other letters.
		{text: "合成するフォーマット・チェッカー", yes: "suru fomattochekka", no: "gouseisuru"},
		{text: "天a地", yes: "tian di", no: "tiandi"},
	}
	for _, c := range cases {
		r := Readings(c.text)
		for w := range strings.FieldsSeq(c.yes) {
			if !MatchReadings(r, w) {
				t.Errorf("%q does not match %s (%s)", w, c.text, r)
			}
		}
		for w := range strings.FieldsSeq(c.no) {
			if MatchReadings(r, w) {
				t.Errorf("%q matches %s (%s)", w, c.text, r)
			}
		}
	}
	if MatchReadings(Readings("天", "地"), "tiandi") {
		t.Error("a word matches across two names")
	}
	long := Readings(strings.Repeat("天", 40))
	if !MatchReadings(long, strings.Repeat("tian", 16)) || MatchReadings(long, strings.Repeat("tian", 17)) {
		t.Error("a word of 64 letters must match, a longer one never does")
	}
	for _, w := range []string{"", "天", "a b", "a1", "A"} {
		if IsReadingToken(w) || MatchReadings("a", w) {
			t.Errorf("%q must not match readings", w)
		}
	}
}
