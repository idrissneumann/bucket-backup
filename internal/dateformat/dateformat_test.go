package dateformat

import (
	"regexp"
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

func TestDayPattern(t *testing.T) {
	day := time.Date(2026, 1, 4, 23, 59, 59, 0, time.UTC)
	for format, clock := range map[string]bool{
		"+%F": false, "+%Y%m%d": false, "db.(%d) 100%%": false, "+%Q|%": false,
		Gitness: true, "+%c": true, "+%^c": true, "+%F_%r": true, "+%F %_H:%M %P": true, "+%F-%3N": true,
	} {
		if HasClock(format) != clock {
			t.Errorf("HasClock(%q) = %t", format, !clock)
		}
		pattern := regexp.MustCompile("^" + DayPattern(day, format) + "$")
		if date := Format(day.Add(-17*time.Hour), format); !pattern.MatchString(date) {
			t.Errorf("%q: %s doesn't match %q, of the same day", format, pattern, date)
		}
		if date := Format(day.Add(time.Second), format); pattern.MatchString(date) != (format == "+%Q|%") {
			t.Errorf("%q: %s matches %q, of the next day", format, pattern, date)
		}
	}
}
