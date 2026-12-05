package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// compiledDateFormat is a parsed date pattern that can format times without
// re-parsing the pattern on every call.
type compiledDateFormat struct {
	parts   []datePatternPart
	hasAMPM bool
}

type datePatternPart struct {
	token   dateToken
	isToken bool
	literal string
}

type dateToken struct {
	letter rune
	count  int
}

// nowFunc is the clock used for relative date labels; tests replace it.
var nowFunc = time.Now

// compileDateFormat compiles a date pattern in the common CLDR/SimpleDateFormat
// notation (for example "yyyy-MM-dd HH:mm" or "M/d/yy h:mm a") into a reusable
// formatter. Pattern letters are matched case-insensitively except for M
// (month) and m (minute), which keep their distinct meanings. Letters without
// a meaning in the notation are rendered as literal text. It returns nil when
// the pattern contains no date or time fields at all or an unterminated single
// quote; callers silently fall back to the default notation.
func compileDateFormat(pattern string) *compiledDateFormat {
	parts, ok := parseDatePattern(pattern)
	if !ok {
		return nil
	}
	compiled := &compiledDateFormat{parts: parts}
	tokens := 0
	for _, part := range parts {
		if !part.isToken {
			continue
		}
		tokens++
		if part.token.letter == 'a' {
			compiled.hasAMPM = true
		}
	}
	if tokens == 0 {
		return nil
	}
	return compiled
}

// format renders a time using the compiled pattern.
func (f *compiledDateFormat) format(date time.Time) string {
	var builder strings.Builder
	for _, part := range f.parts {
		if part.isToken {
			builder.WriteString(formatDateToken(part.token, date, f.hasAMPM))
		} else {
			builder.WriteString(part.literal)
		}
	}
	return builder.String()
}

func parseDatePattern(pattern string) ([]datePatternPart, bool) {
	runes := []rune(pattern)
	parts := make([]datePatternPart, 0, len(runes))
	for i := 0; i < len(runes); {
		char := runes[i]
		if char == '\'' {
			// Quoted literal text; '' inside quotes escapes a single quote.
			var literal strings.Builder
			j := i + 1
			closed := false
			for j < len(runes) {
				if runes[j] == '\'' {
					if j+1 < len(runes) && runes[j+1] == '\'' {
						literal.WriteRune('\'')
						j += 2
						continue
					}
					closed = true
					break
				}
				literal.WriteRune(runes[j])
				j++
			}
			if !closed {
				return nil, false
			}
			parts = append(parts, datePatternPart{literal: literal.String()})
			i = j + 1
			continue
		}
		if !unicode.IsLetter(char) {
			j := i
			for j < len(runes) && runes[j] != '\'' && !unicode.IsLetter(runes[j]) {
				j++
			}
			parts = append(parts, datePatternPart{literal: string(runes[i:j])})
			i = j
			continue
		}
		letter := datePatternLetter(char)
		j := i
		for j < len(runes) && unicode.IsLetter(runes[j]) && datePatternLetter(runes[j]) == letter {
			j++
		}
		if isDatePatternField(letter) {
			parts = append(parts, datePatternPart{isToken: true, token: dateToken{letter: letter, count: j - i}})
		} else {
			parts = append(parts, datePatternPart{literal: string(runes[i:j])})
		}
		i = j
	}
	return parts, true
}

// datePatternLetter normalizes pattern letters. M (month) and m (minute) as
// well as S (fraction of second) and s (second) keep their distinct meanings
// per case, like in the notation; every other letter is matched
// case-insensitively.
func datePatternLetter(char rune) rune {
	if char == 'M' || char == 'm' || char == 'S' {
		return char
	}
	return unicode.ToLower(char)
}

func isDatePatternField(letter rune) bool {
	switch letter {
	case 'y', 'M', 'm', 'd', 'e', 'h', 's', 'a', 'S', 'z', 'x':
		return true
	}
	return false
}

func formatDateToken(token dateToken, date time.Time, hasAMPM bool) string {
	switch token.letter {
	case 'y':
		year := date.Year()
		if token.count == 2 {
			return fmt.Sprintf("%02d", (year%100+100)%100)
		}
		return fmt.Sprintf("%0*d", max(4, token.count), year)
	case 'M':
		switch {
		case token.count == 1:
			return fmt.Sprintf("%d", int(date.Month()))
		case token.count == 2:
			return fmt.Sprintf("%02d", int(date.Month()))
		case token.count == 3:
			return date.Format("Jan")
		default:
			return date.Format("January")
		}
	case 'm':
		if token.count == 1 {
			return fmt.Sprintf("%d", date.Minute())
		}
		return fmt.Sprintf("%02d", date.Minute())
	case 'd':
		if token.count == 1 {
			return fmt.Sprintf("%d", date.Day())
		}
		return fmt.Sprintf("%02d", date.Day())
	case 'e':
		if token.count >= 4 {
			return date.Format("Monday")
		}
		return date.Format("Mon")
	case 'h':
		hour := date.Hour()
		if hasAMPM {
			hour %= 12
			if hour == 0 {
				hour = 12
			}
		}
		if token.count == 1 {
			return fmt.Sprintf("%d", hour)
		}
		return fmt.Sprintf("%02d", hour)
	case 's':
		if token.count == 1 {
			return fmt.Sprintf("%d", date.Second())
		}
		return fmt.Sprintf("%02d", date.Second())
	case 'a':
		if date.Hour() < 12 {
			return "AM"
		}
		return "PM"
	case 'S':
		digits := min(token.count, 9)
		fraction := date.Nanosecond()
		for i := digits; i < 9; i++ {
			fraction /= 10
		}
		return fmt.Sprintf("%0*d", digits, fraction)
	case 'z':
		return date.Format("MST")
	case 'x':
		switch token.count {
		case 1:
			return date.Format("-07")
		case 2:
			return date.Format("-0700")
		default:
			return date.Format("-07:00")
		}
	default:
		return ""
	}
}

// relativeTimeFormatter picks the clock for "Today, 05:06" style labels: a
// 12-hour clock with AM/PM when the configured pattern contains an "a" field,
// otherwise the 24-hour clock.
func relativeTimeFormatter(pattern *compiledDateFormat) *compiledDateFormat {
	if pattern != nil && pattern.hasAMPM {
		return mustCompileDatePattern("h:mm a")
	}
	return mustCompileDatePattern("HH:mm")
}

func mustCompileDatePattern(pattern string) *compiledDateFormat {
	compiled := compileDateFormat(pattern)
	if compiled == nil {
		panic("lx: invalid built-in date pattern " + pattern)
	}
	return compiled
}

// relativeDateLabel renders "Today, 05:06" or "Yesterday, 05:06" for dates on
// today or yesterday (local calendar days); ok is false for any other date.
func relativeDateLabel(date time.Time, timeFormat *compiledDateFormat) (string, bool) {
	now := nowFunc()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	day := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	var prefix string
	switch {
	case day.Equal(today):
		prefix = "Today"
	case day.Equal(today.AddDate(0, 0, -1)):
		prefix = "Yesterday"
	default:
		return "", false
	}
	return prefix + ", " + timeFormat.format(date), true
}

// dateSampleTime returns a sample time containing the longest month and
// weekday names, used to estimate the width of configured date columns.
func dateSampleTime() time.Time {
	day := time.Date(2026, time.September, 1, 23, 6, 7, 0, time.UTC)
	for day.Weekday() != time.Wednesday {
		day = day.AddDate(0, 0, 1)
	}
	return day
}
