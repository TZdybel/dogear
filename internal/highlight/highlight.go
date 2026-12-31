// Package highlight finds the times and temperatures in the steps of a recipe, so that
// the page can show them in colour. It never changes a step.
package highlight

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/temperature"
)

// Part is a piece of a step. All parts together are the step.
type Part struct {
	Text string
	Mark bool // a time or a temperature
}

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
	number := `(?:` + digits + `|` + oneOf(keys(words.Numbers)) + `)(?:` + space + `+` + joiners + space + `+` + oneOf(keys(words.FractionWords)) + `)?`
	between := `(?:` + space + `*[-–—]` + space + `*|` + space + `+` + oneOf(words.Ranges) + space + `+)`
	amount := number + `(?:` + between + number + `)?`
	return &Finder{
		time:    regexp.MustCompile(start + oneOf(keys(words.Times)) + `|` + amount + `(?:` + space + `*|-)` + oneOf(words.TimeUnits) + end),
		degrees: regexp.MustCompile(start + digits + `(?:` + between + digits + `)?` + space + `*(?:[°º]|` + oneOf(words.Degrees) + `)` + end),
		joiner:  regexp.MustCompile(`(?i)^` + space + `+(?:` + joiners + space + `+)?$`),
		heat:    heat,
	}
}

// Split cuts a step into its parts.
func (f *Finder) Split(step string) []Part {
	times := all(f.time, step)
	// Two times next to each other are one.
	times = merge(times, func(a, b [2]int) bool { return f.joiner.MatchString(step[a[1]:b[0]]) })
	found := slices.Concat(f.heat.Spans(step), all(f.degrees, step), times)
	slices.SortFunc(found, func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) })
	var out []Part
	done := 0
	for _, span := range merge(found, func(a, b [2]int) bool { return b[0] <= a[1] }) {
		if span[0] > done {
			out = append(out, Part{Text: step[done:span[0]]})
		}
		out = append(out, Part{Text: step[span[0]:span[1]], Mark: true})
		done = span[1]
	}
	if done < len(step) {
		out = append(out, Part{Text: step[done:]})
	}
	return out
}

// all returns where the first group matches. What ends one match can begin the next.
func all(re *regexp.Regexp, s string) (out [][2]int) {
	for at := 0; at < len(s); {
		m := re.FindStringSubmatchIndex(s[at:])
		if m == nil {
			break
		}
		out = append(out, [2]int{at + m[2], at + m[3]})
		at += m[3]
	}
	return out
}

// merge joins neighbours that belong together.
func merge(spans [][2]int, together func(a, b [2]int) bool) (out [][2]int) {
	for _, s := range spans {
		if n := len(out); n > 0 && together(out[n-1], s) {
			out[n-1][1] = max(out[n-1][1], s[1])
			continue
		}
		out = append(out, s)
	}
	return out
}
