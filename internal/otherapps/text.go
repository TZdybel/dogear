package otherapps

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var fractions = []struct {
	sign  string
	value float64
}{
	{"¼", 1.0 / 4}, {"½", 1.0 / 2}, {"¾", 3.0 / 4}, {"⅓", 1.0 / 3}, {"⅔", 2.0 / 3},
	{"⅛", 1.0 / 8}, {"⅜", 3.0 / 8}, {"⅝", 5.0 / 8}, {"⅞", 7.0 / 8},
}

// amount writes a number as people type it: "1½" for 1.5, and "⅓" for the 0.333
// that apps store. It is "" for one that rounds to nothing.
func amount(n float64) string {
	whole, part := math.Modf(n)
	for _, f := range fractions {
		if math.Abs(part-f.value) < 0.005 {
			if whole == 0 {
				return f.sign
			}
			return strconv.FormatFloat(whole, 'f', 0, 64) + f.sign
		}
	}
	places := 1000.0
	if whole > 0 {
		// In Polish, "28.349 g" is 28 kilograms.
		places = 100
	}
	if n = math.Round(n*places) / places; n == 0 {
		return ""
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// startsWithNumber reports whether a number before s would run into it.
func startsWithNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, f := range fractions {
		if strings.HasPrefix(s, f.sign) {
			return true
		}
	}
	return s[0] >= '0' && s[0] <= '9'
}

// Minutes in each unit of time, in English, Polish and German.
var minutesIn = func() map[string]float64 {
	out := map[string]float64{}
	for words, minutes := range map[string]float64{
		"d day days dzień dni doba doby tag tage tagen":                                 24 * 60,
		"h hr hrs hour hours g godz godzina godzinę godziny godzin std stunde stunden":  60,
		"m min mins minute minutes minuta minutę minuty minut minuten":                  1,
		"s sec secs second seconds sek sekunda sekundę sekundy sekund sekunde sekunden": 1.0 / 60,
	} {
		for word := range strings.FieldsSeq(words) {
			out[word] = minutes
		}
	}
	return out
}()

const (
	fraction = `[¼½¾⅓⅔⅛⅜⅝⅞]`
	numeral  = `(?:\d+\s+\d+/\d+|\d+/\d+|\d+[.,]\d+|\d+\s?` + fraction + `|` + fraction + `|\d+)`
)

var (
	isoTime = regexp.MustCompile(`^(?i)P(?:(\d+(?:[.,]\d+)?)D)?(?:T(?:(\d+(?:[.,]\d+)?)H)?(?:(\d+(?:[.,]\d+)?)M)?(?:(\d+(?:[.,]\d+)?)S)?)?$`)
	// A number or a range with its unit, and what can stand before the next one.
	timePart = regexp.MustCompile(`^(?:(` + numeral + `)\s*[-–—]\s*)?(` + numeral + `)\s*(\pL+)\.?`)
	timeAnd  = regexp.MustCompile(`^[\s,]*(?:(?i:and|i|und)\s+)?`)
)

// minutes reads a time such as "PT1H30M", "1 hour 20 minutes" or "1 godz. 5 min".
// Of a range it takes the higher number. Nothing is guessed: ok is false if there
// is any other word in it, as in "about 20 minutes", or a number without a unit.
func minutes(text string) (n float64, ok bool) {
	text = strings.TrimSpace(text)
	if m := isoTime.FindStringSubmatch(text); m != nil {
		for i, unit := range []float64{24 * 60, 60, 1, 1.0 / 60} {
			if m[i+1] != "" {
				n, ok = n+unit*value(m[i+1]), true
			}
		}
		return n, ok
	}
	for {
		m := timePart.FindStringSubmatch(text)
		if m == nil {
			return 0, false
		}
		unit, known := minutesIn[strings.ToLower(m[3])]
		if !known {
			return 0, false
		}
		n += unit * max(value(m[1]), value(m[2]))
		if text = text[len(m[0]):]; text == "" {
			return n, true
		}
		text = text[len(timeAnd.FindString(text)):]
	}
}

// value is the number that a text matched by numeral stands for, or 0.
func value(s string) float64 {
	n := 0.0
	for _, f := range fractions {
		if head, ok := strings.CutSuffix(s, f.sign); ok {
			s, n = head, f.value
		}
	}
	for part := range strings.FieldsSeq(strings.ReplaceAll(s, ",", ".")) {
		above, below, _ := strings.Cut(part, "/")
		a, _ := strconv.ParseFloat(above, 64)
		if b, _ := strconv.ParseFloat(below, 64); b > 0 {
			a /= b
		}
		n += a
	}
	return n
}

const persons = `(?:serving\(s\)|servings?|portions?|persons?|people|porcj[aei]|osob[ay]|osób|portionen|personen)`

var people = regexp.MustCompile(`^(?i)(?:(\d+)\s*` + persons + `|serves\s+(\d+)|(?:serves|` + persons + `)\s*:\s*(\d+)(?:\s*` + persons + `)?)\.?$`)

// servings reads "4 servings", "serves 4" or "Servings: 4", but not "12 pancakes" and
// no ranges. It is 0 if the text says nothing about people or portions.
func servings(text string) int {
	m := people.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0
	}
	return fewServings(value(m[1] + m[2] + m[3]))
}

// fewServings is n if that is a number of servings that Dogear can have, or 0.
func fewServings(n float64) int {
	if n < 1 || n > 999 || n != math.Trunc(n) {
		return 0
	}
	return int(n)
}
