// Package highlight finds the times and temperatures in the steps of a recipe, so that
// the page can show them in colour and cooking mode can have timers. It never changes
// a step.
package highlight

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/temperature"
)

// Part is a piece of a step. All parts together are the step.
type Part struct {
	Text string
	Mark bool // a time or a temperature
	// Seconds is how long a timer for this time runs: the shorter one of "40-45
	// minutes", because looking into the oven too early does no harm. It is 0 for a
	// temperature, and for a time in which nobody leaves the phone on.
	Seconds int
}

// The times that a timer can have, in seconds.
const (
	shortest = 5
	longest  = 4 * 60 * 60
)

// Finder knows the words of one language.
type Finder struct {
	// time matches one time behind the start of a text or something that is no part of
	// a word or a number, with the time as its first group.
	time *regexp.Regexp
	// degrees matches a temperature that doesn't say its scale: "180 degrees".
	degrees *regexp.Regexp
	// joiner matches what stands between two times that are one: "1 hour and 20 minutes".
	joiner *regexp.Regexp
	heat   *temperature.Reader
	// measure takes a time with a number apart: the number, the fraction behind it, the
	// same again for the end of a range, and the unit.
	measure                            *regexp.Regexp
	times, units, numbers, afterNumber lang.Numbers
}

// New prepares the words of one language.
func New(words *lang.Pack, heat *temperature.Reader) *Finder {
	const (
		space  = `[\s\x{a0}]`
		digits = `(?:(?:\d+` + space + `+)?\d+` + space + `?/` + space + `?\d+|\d+(?:[.,]\d+)?(?:` + space + `?[¼½¾⅓⅔])?|[¼½¾⅓⅔])`
		start  = `(?i)(?:^|[^\pL\d.,/])(`
		end    = `)(?:\PL|$)`
	)
	oneOf := func(lists ...[]string) string {
		all := slices.Concat(lists...)
		if len(all) == 0 {
			return `[^\s\S]` // nothing
		}
		// The first that fits is taken, so "half an hour" comes before "half".
		slices.SortFunc(all, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
		for i, word := range all {
			word, open := strings.CutSuffix(word, "*")
			all[i] = strings.ReplaceAll(regexp.QuoteMeta(word), " ", space+`+`)
			if open {
				all[i] += `\pL*`
			}
		}
		return `(?:` + strings.Join(all, "|") + `)`
	}
	keys := func(n lang.Numbers) []string { return slices.Collect(maps.Keys(n)) }
	joiners := oneOf(words.FractionJoiners)
	numeral, fraction := digits+`|`+oneOf(keys(words.Numbers)), oneOf(keys(words.FractionWords))
	number := `(?:` + numeral + `)(?:` + space + `+` + joiners + space + `+` + fraction + `)?`
	taken := `(` + numeral + `)(?:` + space + `+` + joiners + space + `+(` + fraction + `))?`
	between := `(?:` + space + `*[-–—]` + space + `*|` + space + `+` + oneOf(words.Ranges) + space + `+)`
	amount := number + `(?:` + between + number + `)?`
	return &Finder{
		time:    regexp.MustCompile(start + oneOf(keys(words.Times)) + `|` + amount + `(?:` + space + `*|-)` + oneOf(keys(words.TimeUnits)) + end),
		degrees: regexp.MustCompile(start + digits + `(?:` + between + digits + `)?` + space + `*(?:[°º]|` + oneOf(words.Degrees) + `)` + end),
		joiner:  regexp.MustCompile(`(?i)^` + space + `+(?:` + joiners + space + `+)?$`),
		heat:    heat,
		measure: regexp.MustCompile(`(?i)^` + taken + `(?:` + between + taken + `)?(?:` + space + `*|-)(` + oneOf(keys(words.TimeUnits)) + `)$`),
		times:   words.Times, units: words.TimeUnits, numbers: words.Numbers, afterNumber: words.FractionWords,
	}
}

// span is a time or a temperature in a step.
type span struct {
	from, to int
	// seconds is how long a time takes, or 0, and unit the smallest unit in which it is
	// written. "An hour" and the like are their own unit.
	seconds, unit float64
}

// Split cuts a step into its parts.
func (f *Finder) Split(step string) []Part {
	times := all(f.time, step)
	for i, t := range times {
		times[i].seconds, times[i].unit = f.length(step[t.from:t.to])
	}
	// Two times next to each other are one if the second goes on with the first: "1 hour
	// 20 minutes", but not "20 minutes and 10 minutes".
	times = merge(times, func(a, b span) bool {
		return b.seconds < a.unit && f.joiner.MatchString(step[a.to:b.from])
	})
	found := slices.Concat(unmeasured(f.heat.Spans(step)), all(f.degrees, step), times)
	slices.SortFunc(found, func(a, b span) int { return cmp.Or(a.from-b.from, a.to-b.to) })
	var out []Part
	done := 0
	for _, s := range merge(found, func(a, b span) bool { return b.from <= a.to }) {
		if s.from > done {
			out = append(out, Part{Text: step[done:s.from]})
		}
		p := Part{Text: step[s.from:s.to], Mark: true}
		if s.seconds >= shortest && s.seconds <= longest {
			p.Seconds = int(math.Round(s.seconds))
		}
		out = append(out, p)
		done = s.to
	}
	if done < len(step) {
		out = append(out, Part{Text: step[done:]})
	}
	return out
}

// length reads how long a time takes, and its unit, in seconds.
func (f *Finder) length(time string) (seconds, unit float64) {
	if minutes, ok := lookUp(f.times, time); ok {
		return minutes * 60, minutes * 60
	}
	m := f.measure.FindStringSubmatch(time)
	if m == nil {
		return 0, 0
	}
	number := func(digits, fraction string) float64 {
		n, ok := lookUp(f.numbers, digits)
		if !ok {
			n = read(digits)
		}
		more, _ := lookUp(f.afterNumber, fraction)
		return n + more
	}
	n := number(m[1], m[2])
	if m[3] != "" {
		n = min(n, number(m[3], m[4]))
	}
	unit, _ = lookUp(f.units, m[5])
	return n * unit, unit
}

// lookUp finds a word, or the longest beginning of it that has a star.
func lookUp(words lang.Numbers, text string) (n float64, ok bool) {
	text = strings.ToLower(strings.Join(strings.Fields(text), " "))
	if n, ok = words[text]; ok {
		return n, true
	}
	most := 0
	for word, value := range words {
		if stem, open := strings.CutSuffix(word, "*"); open && len(stem) > most && strings.HasPrefix(text, stem) {
			n, ok, most = value, true, len(stem)
		}
	}
	return n, ok
}

var fractions = map[rune]float64{'¼': 0.25, '½': 0.5, '¾': 0.75, '⅓': 1.0 / 3, '⅔': 2.0 / 3}

// read reads a number in digits, such as "1,5", "1 1/2" or "1½".
func read(digits string) (n float64) {
	if before, after, ok := strings.Cut(digits, "/"); ok {
		parts := strings.Fields(before) // "1 1" of "1 1/2"
		if len(parts) == 0 {
			return 0
		}
		if below := read(after); below > 0 {
			n = read(parts[len(parts)-1]) / below
		}
		if len(parts) > 1 {
			n += read(parts[0])
		}
		return n
	}
	for sign, part := range fractions {
		if before, _, ok := strings.Cut(digits, string(sign)); ok {
			return read(before) + part
		}
	}
	n, _ = strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(digits), ",", "."), 64)
	return n
}

// all returns where the first group matches. What ends one match can begin the next.
func all(re *regexp.Regexp, s string) (out []span) {
	for at := 0; at < len(s); {
		m := re.FindStringSubmatchIndex(s[at:])
		if m == nil {
			break
		}
		out = append(out, span{from: at + m[2], to: at + m[3]})
		at += m[3]
	}
	return out
}

func unmeasured(places [][2]int) (out []span) {
	for _, p := range places {
		out = append(out, span{from: p[0], to: p[1]})
	}
	return out
}

// merge joins neighbours that belong together.
func merge(spans []span, together func(a, b span) bool) (out []span) {
	for _, s := range spans {
		if n := len(out); n > 0 && together(out[n-1], s) {
			a := &out[n-1]
			a.to, a.seconds, a.unit = max(a.to, s.to), a.seconds+s.seconds, s.unit
			continue
		}
		out = append(out, s)
	}
	return out
}
