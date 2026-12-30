package dateformat

import (
	"testing"
	"time"
)

// The expected values come from the GNU date of the image 2.11.
func TestFormatLikeGNUDate(t *testing.T) {
	now := time.Date(2026, 1, 4, 0, 5, 9, 828233754, time.UTC)
	for format, want := range map[string]string{
		"+%F":                      "2026-01-04",
		"%F":                       "2026-01-04",
		"+%Y%m%d":                  "20260104",
		"+%Y_%m_%d":                "2026_01_04",
		"+db-%d%b%y %H:%M":         "db-04Jan26 00:05",
		"+%-d|%_d|%e|%-m|%_H|%-H":  "4| 4| 4|1| 0|0",
		"+%U|%V|%W|%G|%g|%j|%u|%w": "01|01|00|2026|26|004|7|0",
		"+%a|%A|%^a|%B|%h|%p|%P":   "Sun|Sunday|SUN|January|Jan|AM|am",
		"+%I|%l|%k|%r|%R|%T":       "12|12| 0|12:05:09 AM|00:05|00:05:09",
		"+%s|%N|%3N|%q|%C|%D":      "1767485109|828233754|828|1|20|01/04/26",
		"+%z|%:z|%::z|%Z|%%|%10Y":  "+0000|+00:00|+00:00:00|UTC|%|0000002026",
		"+%Q|%":                    "%Q|%",
	} {
		if got := Format(now, format); got != want {
			t.Errorf("Format(%q) = %q, want %q", format, got, want)
		}
	}
}
