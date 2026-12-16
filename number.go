package arxmlReader

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// isTrue reads a truth value: true and 1 are true.
func isTrue(text string) bool {
	text = strings.TrimSpace(text)
	return text == "true" || text == "1"
}

// parseNumber reads a number the way ARXML files write it: decimal,
// with 0x in hexadecimal, with 0b in binary, with a leading 0 in octal,
// as a float with an exponent, INF and -INF, and true and false for 1
// and 0.
func parseNumber(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	if n, ok := parseInt(text); ok {
		return float64(n), true
	}
	switch text {
	case "INF", "+INF":
		return math.Inf(1), true
	case "-INF":
		return math.Inf(-1), true
	case "":
		return 0, false
	}
	// what Go reads beyond the numbers of the files: its names for
	// infinity and for no number, hexadecimal floats, digits with _
	if strings.ContainsAny(text, "xXpP_iInN") {
		return 0, false
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil && !math.IsInf(f, 0) { // a number too large is infinite
		return 0, false
	}
	return f, true
}

// parseInt reads a whole number in the ways parseNumber says.
func parseInt(text string) (int64, bool) {
	text = strings.TrimSpace(text)
	switch text {
	case "true":
		return 1, true
	case "false":
		return 0, true
	case "":
		return 0, false
	}
	negative := false
	digits := text
	if digits[0] == '-' || digits[0] == '+' {
		negative, digits = digits[0] == '-', digits[1:]
	}
	base := 10
	switch {
	case strings.HasPrefix(digits, "0x") || strings.HasPrefix(digits, "0X"):
		base, digits = 16, digits[2:]
	case strings.HasPrefix(digits, "0b") || strings.HasPrefix(digits, "0B"):
		base, digits = 2, digits[2:]
	case len(digits) > 1 && digits[0] == '0' && !strings.ContainsAny(digits, ".eE89"):
		base, digits = 8, digits[1:]
	}
	if digits == "" || strings.ContainsAny(digits, "+-_") {
		return 0, false
	}
	n, err := strconv.ParseUint(digits, base, 64)
	if err != nil || (n > math.MaxInt64 && !(negative && n == 1<<63)) {
		return 0, false
	}
	if negative {
		return -int64(n), true
	}
	return int64(n), true
}

// number reads the number an element holds; ok is false for no element
// and for a text that is no number.
func number(e *Element) (float64, bool) {
	if e == nil {
		return 0, false
	}
	return parseNumber(e.Text)
}

// integer reads the whole number an element holds.
func integer(e *Element) (int, bool) {
	if e == nil {
		return 0, false
	}
	n, ok := parseInt(e.Text)
	if !ok || n < math.MinInt32 || n > math.MaxInt32 {
		return 0, false
	}
	return int(n), true
}

// duration reads the number of seconds an element holds as a duration,
// rounded to the nanosecond; ok is false for no element, for a text that
// is no number and for a time longer than a duration holds.
func duration(e *Element) (time.Duration, bool) {
	const most = 1 << 63 // the first number of nanoseconds beyond a duration
	x, ok := number(e)
	ns := math.Round(x * 1e9)
	if !ok || !(ns >= -most && ns < most) { // NaN fails both
		return 0, false
	}
	return time.Duration(ns), true
}

// limit is one end of an interval.
type limit struct {
	given bool
	open  bool // the limit itself is outside
	value float64
	text  string // the limit as the file writes it, for limits that are texts
}

// readLimit reads LOWER-LIMIT or UPPER-LIMIT. An end that the file
// calls INFINITE, or leaves out, is none.
func readLimit(e *Element) limit {
	if e == nil || e.Attr("INTERVAL-TYPE") == "INFINITE" {
		return limit{}
	}
	l := limit{given: true, open: e.Attr("INTERVAL-TYPE") == "OPEN", text: e.Text}
	v, ok := parseNumber(e.Text)
	if !ok {
		v = math.NaN() // no number is in no interval
	}
	l.value = v
	return l
}

// between reports whether x is between two limits.
func between(lower, upper limit, x float64) bool {
	if lower.given && !(x > lower.value || (x == lower.value && !lower.open)) {
		return false
	}
	if upper.given && !(x < upper.value || (x == upper.value && !upper.open)) {
		return false
	}
	return !math.IsNaN(x)
}
