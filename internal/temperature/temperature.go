// Package temperature finds temperatures in the steps of a recipe and rewrites
// them in °C or °F: once when a recipe is imported, and each time it is shown.
package temperature

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/lang"
)

// Reader finds temperatures in texts of one language.
type Reader struct {
	// one matches "350°F", "350–375 degrees F" and "180C": the lower number,
	// "degrees" after it, what stands before the higher one, that number, and the
	// sign for °F or for °C.
	one *regexp.Regexp
	// both matches what stands between the same temperature in °C and °F.
	both *regexp.Regexp
	// unsigned matches such a pair without the sign of the °C: "180 or 350°F",
	// "180 degrees (350°F)". There is no such thing for °F: the 180 in "180
	// degrees (80°C inside)" is the oven, though 180°F would be 82°C.
	unsigned *regexp.Regexp
	// oven matches words about the same heat in another oven, such as "fan".
	oven  *regexp.Regexp
	words hints
}

// hints find the words around a number that tell a difference, as in "reduce the
// heat by 20°C", from a temperature.
type hints struct {
	by        *regexp.Regexp // "by" right before the number
	changeBy  *regexp.Regexp // "reduce the heat by"
	lessBy    *regexp.Regexp // "lower by"
	less      *regexp.Regexp // "less" right after it
	lessEnds  *regexp.Regexp // "less" and nothing more
	between   *regexp.Regexp // "to" and the like right before it
	about     *regexp.Regexp // "more or less" right before it
	aboutThen *regexp.Regexp // the same after it
	near      []*regexp.Regexp
	nearAfter *regexp.Regexp
	minus     *regexp.Regexp // "minus" right before it
	joiners   lang.List
}

// New prepares the words of one language.
func New(words *lang.Pack) *Reader {
	oneOf := func(start string, list lang.List) string {
		for _, word := range list {
			start += `|(?i:` + phrase(word) + `)`
		}
		return start
	}
	const number, digits = `\d{1,3}(?:[.,]\d)?`, `\d{2,3}`
	f, c := oneOf(`[°º]\s*F|F`, words.Fahrenheit), oneOf(`[°º]\s*C|C`, words.Celsius)
	degrees := oneOf(`[°º]`, words.Degrees)
	between := `\s*[-–/]\s*`
	for _, word := range words.TemperatureRanges {
		between += `|\s+` + phrase(word) + `\s+`
	}
	or := `/`
	for _, word := range words.Or {
		or += `|\s(?i:` + phrase(word) + `)\s`
	}
	span := digits + `(?:(?:` + between + `)` + digits + `)?`
	const start, end = `(?i)(?:^|\PL)(?:`, `)(?:\PL|$)`
	by, change, less := anyOf(words.By), anyOf(words.Changes), anyOf(words.Less)
	aboutWords := `(?:` + less + `)\s+(?:(?:` + anyOf(words.Or) + `)\s+)?(?:` + less + `)`
	// A few words between "reduce" and "by", and none that begins something
	// else, as in "raise the heat and add water".
	apart := func(most string) string { return `(?:\s+\pL+){0,` + most + `}?\s+` }
	return &Reader{
		one:  regexp.MustCompile(`(` + number + `)(?:\s*(` + degrees + `)?(` + between + `)([-−]?` + number + `))?\s*(?:(℉|(?:` + f + `)\b)|(℃|(?:` + c + `)\b))`),
		both: regexp.MustCompile(`^\s*(?:\(|` + or + `)\s*$`),
		// "180 to 350°F" is a range.
		unsigned: regexp.MustCompile(`(` + span + `)(?:\s*(?:` + degrees + `))?(\s*(?:\(|` + or + `)\s*` + span + `\s*(?:℉|(?:` + f + `)\b))`),
		oven:     regexp.MustCompile(start + anyOf(words.Ovens) + end),
		words: hints{
			by:        regexp.MustCompile(start + by + `)\s*$`),
			changeBy:  regexp.MustCompile(start + change + `)(` + apart("6") + `)(?:` + by + `)\s*$`),
			lessBy:    regexp.MustCompile(start + less + `)\s+(?:` + by + `)\s*$`),
			less:      regexp.MustCompile(`(?i)^\s*(?:` + less + end),
			lessEnds:  regexp.MustCompile(`(?i)^\s*(?:` + less + `)\s*(?:[.,;:!?)]|$)`),
			between:   regexp.MustCompile(start + anyOf(words.TemperatureRanges) + `)\s*$`),
			about:     regexp.MustCompile(start + aboutWords + `)\s*$`),
			aboutThen: regexp.MustCompile(`(?i)^\s*(?:` + aboutWords + end),
			near: []*regexp.Regexp{
				regexp.MustCompile(start + change + end),
				regexp.MustCompile(start + less + `)` + apart("2") + `$`),
				regexp.MustCompile(start + anyOf(words.Adds) + `)(?:\s+(?:` + by + `))?\s*$`),
			},
			nearAfter: regexp.MustCompile(`(?i)^` + apart("3") + `(?:` + change + end),
			minus:     regexp.MustCompile(start + anyOf(words.Minus) + `)\s+$`),
			joiners:   words.Joiners,
		},
	}
}

// anyOf matches each word of a list. A star stands for any ending. An empty list
// matches nothing.
func anyOf(list lang.List) string {
	if len(list) == 0 {
		return `[^\s\S]`
	}
	words := make([]string, len(list))
	for i, word := range list {
		word, open := strings.CutSuffix(word, "*")
		if words[i] = phrase(word); open {
			words[i] += `\pL*`
		}
	}
	return strings.Join(words, "|")
}

// phrase matches words with any spaces between them, and "st. C" also as "st.C".
func phrase(words string) string {
	words = strings.ReplaceAll(regexp.QuoteMeta(words), `\. `, `\.\s*`)
	return strings.ReplaceAll(words, " ", `\s+`)
}

// scale is °C or °F.
type scale int

const (
	celsius scale = iota
	fahrenheit
)

func (s scale) sign() string {
	if s == fahrenheit {
		return "°F"
	}
	return "°C"
}

// found is a temperature in a text.
type found struct {
	start, end int
	scale      scale
	low, high  float64 // the same if it is no range
	between    string  // what stands between them, or ""
	kind       kind
	text       string // as it is written, but "180°C" for "180C"
}

// kind says what a number of degrees means. Lists of words never end. So where
// the words around it could mean a change, but don't clearly do, it is unclear
// and stays as it is written: that is right, and a wrong number ruins food.
type kind int

const (
	temperature kind = iota // "180°C", "woda o 40°C"
	difference              // "reduce the heat by 20°C", "o 20°C niższa"
	unclear                 // "when it reaches 40°C lower the heat"
)

// heat is the range in °C.
func (f found) heat() (low, high float64) {
	low, high = f.low, f.high
	if f.scale == fahrenheit {
		low, high = (low-32)*5/9, (high-32)*5/9
	}
	return min(low, high), max(low, high)
}

func (r *Reader) find(s string) []found {
	var out []found
	for _, at := range r.one.FindAllStringSubmatchIndex(s, -1) {
		m := func(n int) string {
			if at[2*n] < 0 {
				return ""
			}
			return s[at[2*n]:at[2*n+1]]
		}
		f := found{start: at[0], end: at[1], low: number(m(1)), between: m(3)}
		f.high = f.low
		sign := m(6)
		if m(5) != "" {
			f.scale, sign = fahrenheit, m(5)
		}
		if f.between != "" {
			f.high = number(m(4))
			if !f.oneScale(m(2)) {
				f.start, f.low, f.between = at[8], f.high, ""
			}
		}
		if !f.standsAlone(s) || !r.minus(&f, s) {
			continue
		}
		// "5 C" and "12 C flour" are cups.
		if (sign == "F" || sign == "C") && (f.high < 10 || sign == "C" && f.high < 40 && s[at[1]-2] == ' ' && beforeWord.MatchString(s[at[1]:])) {
			continue
		}
		f.text = s[f.start:f.end]
		if sign == "C" || sign == "F" {
			f.text = strings.TrimSpace(strings.TrimSuffix(f.text, sign)) + "°" + sign
		}
		f.kind = r.kindOf(f, s[:f.start], s[f.end:])
		out = append(out, f)
	}
	return out
}

var beforeWord = regexp.MustCompile(`^ \pL`)

// oneScale reports whether the sign after the second number counts for the first
// one too. degrees is what follows the first. In doubt it doesn't, and the first
// number stays as it is.
func (f found) oneScale(degrees string) bool {
	apart := math.Abs(f.high - f.low)
	switch {
	case strings.Contains(f.between, "/"): // "180/160°C", but not "a 24/350°F oven"
		return f.low >= 100 && f.high >= 100 && apart <= 50
	case f.low < 10 && f.high >= 40: // "step 1 - 180°C"
		return false
	case f.scale == celsius && f.low >= 300 && f.high < 300: // "325° or 160°C"
		return false
	case strings.Trim(degrees, "°º") != "": // "180 degrees to 350°F"
		return apart <= 60
	}
	return true
}

// sentenceEnd is where the words before no longer matter. The dot of "ok. 20°C"
// is none.
var sentenceEnd = regexp.MustCompile(`[;!?\n]|\.\s+\p{Lu}`)

// kindOf reads the words before and after a number of degrees.
func (r *Reader) kindOf(f found, before, after string) kind {
	if f.low <= 0 {
		return temperature
	}
	if ends := sentenceEnd.FindAllStringIndex(before, -1); len(ends) > 0 {
		before = before[ends[len(ends)-1][0]+1:]
	}
	w := r.words
	less := w.less.MatchString(after) && !w.aboutThen.MatchString(after)
	by := w.by.MatchString(before)
	clear := by && (less || w.lessBy.MatchString(before) || w.changes(before)) ||
		less && w.lessEnds.MatchString(after) && !w.between.MatchString(before)
	most := 60.0 // nobody changes the heat by more
	if f.scale == fahrenheit {
		most = 110
	}
	switch small := f.high <= most; {
	case clear && small:
		return difference
	case clear:
		return unclear
	case !small:
		return temperature
	}
	if at := w.about.FindStringIndex(before); at != nil {
		before = before[:at[0]] // "mniej więcej 40°C"
	}
	if less || w.nearAfter.MatchString(after) || slices.ContainsFunc(w.near, func(near *regexp.Regexp) bool { return near.MatchString(before) }) {
		return unclear
	}
	return temperature
}

// changes reports whether a text ends in "reduce the heat by".
func (w hints) changes(before string) bool {
	m := w.changeBy.FindStringSubmatch(before)
	return m != nil && !slices.ContainsFunc(strings.Fields(strings.ToLower(m[1])), func(word string) bool { return slices.Contains(w.joiners, word) })
}

// minus reads a sign that is written as a word: "w minus 18°C". ok is false if
// it could be something else, as in "the usual temperature minus 20°C": only a
// short word or nothing stands before a sign.
func (r *Reader) minus(f *found, s string) (ok bool) {
	at := r.words.minus.FindStringIndex(s[:f.start])
	if at == nil || f.low <= 0 {
		return true
	}
	start := at[0]
	if first, size := utf8.DecodeRuneInString(s[start:]); !unicode.IsLetter(first) {
		start += size
	}
	before := strings.TrimRight(s[:start], " ")
	word := before[strings.LastIndexAny(before, " \n(")+1:]
	if utf8.RuneCountInString(word) > 3 && !strings.ContainsAny(word[len(word)-1:], ".,:;") || strings.ContainsFunc(word, unicode.IsNumber) ||
		f.between != "" || f.low > 60 || precededByNumber.MatchString(before) {
		return false
	}
	f.start, f.low, f.high = start, -f.low, -f.low
	return true
}

// precededByNumber matches the end of "18 do", as in "minus 18 do minus 20°C".
var precededByNumber = regexp.MustCompile(`\d\S*\s+\pL+$`)

// standsAlone reports whether the number is a whole one, and reads the sign
// before it: "-18°C", but not the dash in "oven -180°C" or "20 -18°C".
func (f *found) standsAlone(s string) bool {
	before, size := utf8.DecodeLastRuneInString(s[:f.start])
	first, _ := utf8.DecodeLastRuneInString(s[:f.start-size])
	switch before {
	case '-', '−', '–':
		if f.low <= 40 && !unicode.IsNumber(first) && !unicode.IsLetter(first) && !strings.ContainsRune("°º℃℉", first) {
			f.start -= size
			f.low = -f.low
			if f.between == "" {
				f.high = f.low
			}
		}
		return true
	case '.', ',':
		return !unicode.IsNumber(first)
	}
	return !unicode.IsNumber(before)
}

// Spans tells where the temperatures in a text begin and end.
func (r *Reader) Spans(s string) [][2]int {
	var out [][2]int
	for _, f := range r.find(s) {
		out = append(out, [2]int{f.start, f.end})
	}
	return out
}

// in writes a temperature in the other scale.
func (f found) in(to scale) string {
	steps := []func(float64) float64{func(n float64) float64 { return usual(n, to) }, func(n float64) float64 { return nearest(n, 5) }, math.Round}
	convert := func(n float64) float64 {
		switch {
		case f.kind == difference && to == fahrenheit:
			return n * 9 / 5
		case f.kind == difference:
			return n * 5 / 9
		case to == fahrenheit:
			return n*9/5 + 32
		}
		return (n - 32) * 5 / 9
	}
	if f.kind == difference {
		steps = steps[1:]
	}
	low, high := convert(f.low), convert(f.high)
	for _, round := range steps {
		a, b := round(low), round(high)
		// Two temperatures must not become one: "175–180°C".
		if a == b && low != high || a == 0 && f.kind == difference {
			continue
		}
		return f.written(a, b) + to.sign()
	}
	return f.written(math.Round(low), math.Round(high)) + to.sign()
}

// written puts two numbers together as the author did.
func (f found) written(low, high float64) string {
	text := func(n float64) string { return strconv.Itoa(int(n)) }
	word := strings.ReplaceAll(strings.TrimSpace(f.between), "-", "–")
	switch sign := strings.Contains("–/", word); { //nolint:gocritic // one of these signs, or none
	case word == "", sign && low == high:
		return text(low)
	case sign:
		return text(low) + word + text(high)
	}
	return text(low) + " " + word + " " + text(high) // "from 425 to 350°F"
}

// usual rounds to what is on an oven and in recipes: "350°F" for 180°C, which
// is 356. Below that, a thermometer in the food or in the fridge needs more
// exact numbers: 63°C is 145°F and not 150.
func usual(n float64, to scale) float64 {
	if to == celsius {
		if n >= 100 {
			return nearest(n, 5)
		}
		return math.Round(n)
	}
	if oven := nearest(n, 25); n >= 212 && math.Abs(oven-n) <= 8 {
		return oven
	}
	if n < 50 {
		return math.Round(n)
	}
	return nearest(n, 5)
}

func nearest(n, step float64) float64 { return math.Round(n/step) * step }

func number(s string) float64 {
	n, _ := strconv.ParseFloat(strings.NewReplacer("−", "-", ",", ".").Replace(s), 64)
	return n
}

// sameHeat is how far apart °C and °F can be, in °C, if both are the same
// temperature. Authors round: 350°F is 177°C, and is called 170 or 180.
const sameHeat = 10

func same(a, b found) bool {
	if a.scale == b.scale || strings.Contains(a.between, "/") != strings.Contains(b.between, "/") {
		return false
	}
	low, high := a.heat()
	from, to := b.heat()
	if low == high || from == to {
		// "350–375°F (180°C)", but not "350°F/325 or 160°C".
		return low <= to+sameHeat && from <= high+sameHeat && max(high-low, to-from) <= 3*sameHeat
	}
	return math.Abs(low-from) <= sameHeat && math.Abs(high-to) <= sameHeat
}

// sameChange is same for differences: 20°C and 35°F.
func sameChange(a, b found) bool {
	if a.scale == fahrenheit {
		a, b = b, a
	}
	return a.scale != b.scale && math.Abs(a.low*9/5-b.low) <= 5 && math.Abs(a.high*9/5-b.high) <= 5
}

// pair reports whether a and b are the same one in °C and °F, as in "reduce by
// 20°C (35°F)", and what they are. The words before the first and after the
// second count for both.
func (r *Reader) pair(s string, a, b found) (is bool, kind kind) {
	between, rest := s[a.end:b.start], s[b.end:]
	if a.scale == b.scale || !r.both.MatchString(between) {
		return false, temperature
	}
	after := rest
	if strings.Contains(between, "(") {
		after = strings.TrimPrefix(rest, ")")
	}
	kind = max(a.kind, b.kind)
	if joint := r.kindOf(a, s[:a.start], after); joint != temperature {
		kind = joint
	}
	is = (kind != difference && same(a, b) || kind != temperature && sameChange(a, b)) && r.onlyHeat(between, rest)
	if kind == difference && !is {
		kind = unclear // "reduce by 20°C (90°F)"
	}
	return is, kind
}

// Celsius rewrites temperatures such as "350°F" in a step. If the author gives
// the same one in °C as well, that stays and the °F goes.
func (r *Reader) Celsius(s string) string { return r.rewrite(s, celsius) }

// Fahrenheit is the same the other way round.
func (r *Reader) Fahrenheit(s string) string { return r.rewrite(s, fahrenheit) }

func (r *Reader) rewrite(s string, to scale) string {
	s = r.signed(s)
	var out strings.Builder
	all, done := r.find(s), 0
	for i := 0; i < len(all); i++ {
		a := all[i]
		if i+1 < len(all) {
			b := all[i+1]
			between := s[a.end:b.start]
			is, kind := r.pair(s, a, b)
			if kind != temperature {
				a.kind, all[i+1].kind = kind, kind
			}
			if kept, rest := a, s[b.end:]; is {
				if a.scale != to {
					kept = b
				}
				out.WriteString(s[done:a.start] + kept.text)
				if strings.Contains(between, "(") {
					inside := strings.TrimLeft(rest, " /,;")
					if after, closed := strings.CutPrefix(inside, ")"); closed {
						rest = after
					} else {
						out.WriteString(" (") // "180°C (350°F, fan)"
						rest = inside
					}
				}
				done = len(s) - len(rest)
				i++
				continue
			}
		}
		if a.scale != to && a.kind != unclear {
			out.WriteString(s[done:a.start] + a.in(to))
			done = a.end
		}
	}
	return out.String() + s[done:]
}

// onlyHeat reports whether brackets that end in rest say the temperature once
// more and nothing else. What comes after a comma is something else, and words
// about the oven don't change it: "180°C (350°F, middle rack)", "180°C (350°F
// fan)". Other words can make another temperature of it: "80°C inside".
func (r *Reader) onlyHeat(between, rest string) bool {
	if !strings.Contains(between, "(") {
		return true
	}
	inside, _, closed := strings.Cut(rest, ")")
	inside = strings.TrimSpace(inside)
	return closed && (inside == "" || inside[0] == ',' || inside[0] == ';' || r.oven.MatchString(inside))
}

// signed adds the sign of °C to a number that is the same temperature as the °F
// next to it: "180 degrees (350°F)" becomes "180°C (350°F)".
func (r *Reader) signed(s string) string {
	var out strings.Builder
	done := 0
	for _, at := range r.unsigned.FindAllStringSubmatchIndex(s, -1) {
		text := s[at[2]:at[3]] + "°C" + s[at[4]:at[5]]
		all := r.find(text)
		if len(all) == 2 && same(all[0], all[1]) && r.onlyHeat(s[at[4]:at[5]], s[at[1]:]) {
			out.WriteString(s[done:at[0]] + text)
			done = at[1]
		}
	}
	return out.String() + s[done:]
}
