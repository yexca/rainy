package util

import "testing"

func TestNormalizeDate(t *testing.T) {
	cases := map[string]string{
		"2023":                        "2023",
		" 2023 ":                      "2023",
		"2023-05":                     "2023-05",
		"2023-05-04":                  "2023-05-04",
		"2023.05.04":                  "2023-05-04",
		"2023/5/4":                    "2023-05-04",
		"2023.5":                      "2023-05",
		"2023-05-04T10:20:30Z":        "2023-05-04",
		"2023-05-04T10:20:30.5+09:00": "2023-05-04",
		"2023-05-04 10:20":            "2023-05-04",
		"20230504":                    "2023-05-04",
		"2023年5月4日":                   "2023-05-04",
		"2023年05月":                    "2023-05",
		"2024-02-29":                  "2024-02-29",

		"":                "",
		"unknown":         "",
		"0000":            "",
		"3001":            "",
		"23-05-04":        "",
		"2023-13-01":      "",
		"2023-00":         "",
		"2023-02-30":      "",
		"2023-05-00":      "",
		"2023-05/04":      "",
		"2023-05-04x":     "",
		"2023-05-04/06":   "",
		"2023-05T10:00":   "",
		"2023 (remaster)": "",
		"2023-05-04T":     "",
		"20231304":        "",
		"May 4, 2023":     "",
	}
	for in, want := range cases {
		if got := NormalizeDate(in); got != want {
			t.Errorf("NormalizeDate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReleaseDate(t *testing.T) {
	for _, c := range []struct {
		date string
		year int
		want string
	}{
		{"2023.5.4", 2022, "2023-05-04"},
		{"2023-05", 2023, "2023-05"},
		{"unknown", 2019, "2019"},
		{"2023-02-30", 2023, "2023"},
		{"", 2019, "2019"},
		{"", 0, ""},
		{"unknown", 0, ""},
	} {
		if got := ReleaseDate(c.date, c.year); got != c.want {
			t.Errorf("ReleaseDate(%q, %d) = %q, want %q", c.date, c.year, got, c.want)
		}
	}
}

func TestDateParts(t *testing.T) {
	cases := map[string][3]int{
		"2023":       {2023, 0, 0},
		"2023-05":    {2023, 5, 0},
		"2023-05-04": {2023, 5, 4},
		"":           {0, 0, 0},
	}
	for in, want := range cases {
		y, m, d := DateParts(in)
		if got := [3]int{y, m, d}; got != want {
			t.Errorf("DateParts(%q) = %v, want %v", in, got, want)
		}
	}
}
