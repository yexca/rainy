package util

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// 2023, 2023-05, 2023-05-04, 2023.5.4, 2023/05/04, with an optional ISO time after a day.
	dateSepRe = regexp.MustCompile(`^(\d{4})(?:([-./])(\d{1,2})(?:([-./])(\d{1,2})` +
		`(?:[T ]\d{1,2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}(?::?\d{2})?)?)?)?)?$`)
	dateCompactRe = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)                  // 20230504
	dateKanjiRe   = regexp.MustCompile(`^(\d{4})年(?:(\d{1,2})月(?:(\d{1,2})日)?)?$`) // 2023年5月4日
)

// NormalizeDate returns a tag date as "YYYY", "YYYY-MM" or "YYYY-MM-DD", or "" when s is
// not a valid date of a year from 1000 to 2999. It accepts "-", "." or "/" between the
// parts (one kind per date), unpadded months and days, an ISO time after a day
// ("2023-05-04T10:00:00Z"), "20230504" and "2023年5月4日".
func NormalizeDate(s string) string {
	s = strings.TrimSpace(s)
	var y, m, d string
	if p := dateSepRe.FindStringSubmatch(s); p != nil {
		if p[4] != "" && p[4] != p[2] {
			return ""
		}
		y, m, d = p[1], p[3], p[5]
	} else if p := dateCompactRe.FindStringSubmatch(s); p != nil {
		y, m, d = p[1], p[2], p[3]
	} else if p := dateKanjiRe.FindStringSubmatch(s); p != nil {
		y, m, d = p[1], p[2], p[3]
	} else {
		return ""
	}
	year, _ := strconv.Atoi(y)
	if year < 1000 || year > 2999 {
		return ""
	}
	if m == "" {
		return y
	}
	month, _ := strconv.Atoi(m)
	if month < 1 || month > 12 {
		return ""
	}
	if d == "" {
		return fmt.Sprintf("%04d-%02d", year, month)
	}
	day, _ := strconv.Atoi(d)
	if day < 1 || time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Day() != day {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
}

// DateParts splits a date from NormalizeDate into its year, month and day; the parts it
// does not have are 0.
func DateParts(date string) (year, month, day int) {
	parts := strings.SplitN(date, "-", 3)
	year, _ = strconv.Atoi(parts[0])
	if len(parts) > 1 {
		month, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		day, _ = strconv.Atoi(parts[2])
	}
	return year, month, day
}
