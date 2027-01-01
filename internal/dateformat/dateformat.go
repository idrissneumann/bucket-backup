// Package dateformat renders the formats of GNU date (DATE_FORMAT=+%Y%m%d),
// in the C locale.
package dateformat

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Default is the format used without any DATE_FORMAT: 2026-12-30.
const Default = "+%F"

// Gitness is the format of the date in the names of the backups of Gitness:
// gitness-xxxxxxxx-20261230T030000Z.tar.gz.
const Gitness = "+%Y%m%dT%H%M%SZ"

// composites are the specifiers which stand for other ones.
var composites = map[byte]string{
	'c': "%a %b %e %H:%M:%S %Y",
	'D': "%m/%d/%y",
	'F': "%Y-%m-%d",
	'r': "%I:%M:%S %p",
	'R': "%H:%M",
	'T': "%H:%M:%S",
	'x': "%m/%d/%y",
	'X': "%H:%M:%S",
}

// clocks are the specifiers which change during the day, and what they match.
var clocks = map[byte]string{
	'H': ` *\d+`,
	'I': ` *\d+`,
	'k': ` *\d+`,
	'l': ` *\d+`,
	'M': ` *\d+`,
	'N': `\d+`,
	'p': `(?i:[ap]m)`,
	'P': `(?i:[ap]m)`,
	's': `\d+`,
	'S': ` *\d+`,
}

// Format renders t like `date "+..."`. The leading + is optional, and an
// unknown specifier is kept as it is.
func Format(t time.Time, format string) string {
	return render(t, format, false)
}

// DayPattern is a regular expression which matches the dates of the whole day
// of t, whatever their time.
func DayPattern(t time.Time, format string) string {
	return render(t, format, true)
}

// HasClock tells whether the date changes during the day.
func HasClock(format string) bool {
	noon := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	return DayPattern(noon, format) != regexp.QuoteMeta(Format(noon, format))
}

// render gives the date, or the regular expression of its day.
func render(t time.Time, format string, day bool) string {
	literal := func(s string) string {
		if day {
			return regexp.QuoteMeta(s)
		}
		return s
	}
	format = strings.TrimPrefix(format, "+")
	var out strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			out.WriteString(literal(format[i : i+1]))
			continue
		}
		start := i
		i++
		flag := byte(0)
		upper := false
		for ; i < len(format) && strings.IndexByte("-_0^#", format[i]) >= 0; i++ {
			if format[i] == '^' || format[i] == '#' {
				upper = true
			} else {
				flag = format[i]
			}
		}
		width := 0
		for ; i < len(format) && format[i] >= '0' && format[i] <= '9'; i++ {
			width = min(width*10+int(format[i]-'0'), 255)
		}
		colons := 0
		for ; i < len(format) && format[i] == ':'; i++ {
			colons++
		}
		if i == len(format) {
			out.WriteString(literal(format[start:]))
			break
		}
		if day {
			if clock, ok := clocks[format[i]]; ok {
				out.WriteString(clock)
				continue
			}
			if sub, ok := composites[format[i]]; ok && HasClock(sub) {
				out.WriteString("(?i:" + render(t, sub, true) + ")")
				continue
			}
		}
		value, known := specifier(t, format[i], flag, width, colons)
		if !known {
			out.WriteString(literal(format[start : i+1]))
			continue
		}
		if upper {
			value = strings.ToUpper(value)
		}
		out.WriteString(literal(value))
	}
	return out.String()
}

func specifier(t time.Time, c, flag byte, width, colons int) (string, bool) {
	number := func(n, digits int, pad byte) (string, bool) {
		return padded(strconv.Itoa(n), digits, pad, flag, width), true
	}
	text := func(s string) (string, bool) { return padded(s, 0, ' ', flag, width), true }

	if sub, ok := composites[c]; ok {
		return text(Format(t, sub))
	}
	hour12 := (t.Hour()+11)%12 + 1
	isoYear, isoWeek := t.ISOWeek()
	weekday := int(t.Weekday())
	switch c {
	case '%':
		return "%", true
	case 'n':
		return "\n", true
	case 't':
		return "\t", true
	case 'a':
		return text(t.Format("Mon"))
	case 'A':
		return text(t.Format("Monday"))
	case 'b', 'h':
		return text(t.Format("Jan"))
	case 'B':
		return text(t.Format("January"))
	case 'p':
		return text(t.Format("PM"))
	case 'P':
		return text(t.Format("pm"))
	case 'Z':
		return text(t.Format("MST"))
	case 'z':
		layouts := []string{"-0700", "-07:00", "-07:00:00"}
		if colons >= len(layouts) {
			return "", false
		}
		return t.Format(layouts[colons]), true
	case 'C':
		return number(t.Year()/100, 2, '0')
	case 'd':
		return number(t.Day(), 2, '0')
	case 'e':
		return number(t.Day(), 2, ' ')
	case 'g':
		return number(isoYear%100, 2, '0')
	case 'G':
		return number(isoYear, 4, '0')
	case 'H':
		return number(t.Hour(), 2, '0')
	case 'I':
		return number(hour12, 2, '0')
	case 'j':
		return number(t.YearDay(), 3, '0')
	case 'k':
		return number(t.Hour(), 2, ' ')
	case 'l':
		return number(hour12, 2, ' ')
	case 'm':
		return number(int(t.Month()), 2, '0')
	case 'M':
		return number(t.Minute(), 2, '0')
	case 'N':
		digits := 9
		if width > 0 && width < 9 {
			digits = width
		}
		return fmt.Sprintf("%09d", t.Nanosecond())[:digits], true
	case 'q':
		return number((int(t.Month())+2)/3, 1, '0')
	case 's':
		return number(int(t.Unix()), 1, '0')
	case 'S':
		return number(t.Second(), 2, '0')
	case 'u':
		return number((weekday+6)%7+1, 1, '0')
	case 'U':
		return number((t.YearDay()+6-weekday)/7, 2, '0')
	case 'V':
		return number(isoWeek, 2, '0')
	case 'w':
		return number(weekday, 1, '0')
	case 'W':
		return number((t.YearDay()+6-(weekday+6)%7)/7, 2, '0')
	case 'y':
		return number(t.Year()%100, 2, '0')
	case 'Y':
		return number(t.Year(), 4, '0')
	}
	return "", false
}

// padded applies the flags of GNU date: - no padding, _ spaces, 0 zeros.
func padded(s string, digits int, pad, flag byte, width int) string {
	switch flag {
	case '-':
		return s
	case '_':
		pad = ' '
	case '0':
		pad = '0'
	}
	return strings.Repeat(string(pad), max(0, max(digits, width)-len(s))) + s
}
