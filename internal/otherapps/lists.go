package otherapps

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Some apps have all ingredients in one text, and all steps in another. Every line
// is an item then. People and websites wrote bullets, numbers and headings into
// these lines, each in a way of their own.

// textLine is a line of such a text. bold says that the app shows it bold as a
// whole.
type textLine struct {
	text string
	bold bool
}

var (
	newline = strings.NewReplacer("\r\n", "\n", "\r", "\n")
	// Some texts have breaks of another kind inside a step.
	innerBreak = strings.NewReplacer("\u2028", "\n", "\u2029", "\n")
)

func linesOf(text string) (out []textLine) {
	for line := range strings.SplitSeq(newline.Replace(text), "\n") {
		out = append(out, textLine{text: line})
	}
	return out
}

const space = `[\s\p{Z}]`

var (
	bullet = regexp.MustCompile(`^[-–—*•·◦▪●○▢☐□]` + space + `+`)
	// "1. " and "2) ", but not "1.5 l".
	listNumber = regexp.MustCompile(`^(\d{1,3})[.)](?:` + space + `+|$)`)
	sentence   = regexp.MustCompile(`[.!?…]$`)
	hashes     = regexp.MustCompile(`^#{1,6}` + space + `+`)
	// Paprika shows it as a link to another recipe. Here the brackets would become
	// part of the name of a food.
	recipeLink = regexp.MustCompile(`\[recipe:([^\[\]]+)\]`)
	// "1.000 g" is a kilogram in German and Polish, and a gram in English. The Swiss
	// write 1'000.
	thousand = regexp.MustCompile(`(?:^|[^\d.,'’])[1-9]\d{0,2}[.,'’]\d{3}(?:\D|$)`)
	// "2 bis 3 EL", if these are the first numbers in the line.
	germanRange = regexp.MustCompile(`^(?i)[^\d¼½¾⅓⅔⅛⅜⅝⅞]*` + numeral + `\s*(?:bis|oder|und)\s*` + numeral)
)

// clean takes the bullet and the links out of a line.
func clean(text string) string {
	text = strings.TrimSpace(text)
	text = text[len(bullet.FindString(text)):]
	if strings.Contains(text, "[recipe:") {
		text = recipeLink.ReplaceAllString(text, "$1")
	}
	return text
}

// misleading reports whether an amount read out of a line could be wrong by a
// thousand, or be only the first half of a range: twice "2 bis 3" is not "4 bis 3".
// The ranges of the languages that Dogear knows are left to the ingredient package.
func misleading(line string) bool {
	return thousand.MatchString(line) || germanRange.MatchString(line)
}

// numbered splits a line into its number in the list and the rest. n is -1 if there
// is no number.
func numbered(text string) (n int, rest string) {
	m := listNumber.FindStringSubmatch(text)
	if m == nil {
		return -1, text
	}
	n, _ = strconv.Atoi(m[1])
	return n, text[len(m[0]):]
}

// heading returns the name in a line that is a heading for those below it: "Sauce:",
// "# Sauce" or one that is bold. ok is false for all others, also for "2 eggs:" and
// for a bold sentence: "**Mix all.**" is a step.
func heading(text string, bold bool) (name string, ok bool) {
	if utf8.RuneCountInString(text) > 100 || strings.Contains(text, "\n") {
		return "", false
	}
	name = text[len(hashes.FindString(text)):]
	marked := name != text // by more than being bold
	for {
		inner, colon := strings.CutSuffix(name, ":")
		inner, marked = strings.TrimSpace(inner), marked || colon
		for _, mark := range []string{"**", "__"} {
			if in, found := strings.CutPrefix(inner, mark); found && strings.HasSuffix(in, mark) {
				if in = in[:len(in)-len(mark)]; !strings.Contains(in, mark) {
					inner, bold = strings.Trim(in, "*_ "), true
				}
			}
		}
		if inner == name {
			break
		}
		name = inner
	}
	ok = marked || bold && !sentence.MatchString(name)
	return name, ok && name != "" && !startsWithNumber(name)
}

// headingRule finds the name in a line that is a heading, as the function heading.
type headingRule func(text string, bold bool) (name string, ok bool)

// sectionsOf makes ingredients of lines.
func sectionsOf(lines []textLine) []Section { return sectionsBy(heading, lines) }

func sectionsBy(heading headingRule, lines []textLine) []Section {
	all := make([]textLine, 0, len(lines))
	for _, l := range lines {
		if l.text = oneLine(clean(l.text)); l.text != "" {
			all = append(all, l)
		}
	}
	isList := allNumbered(heading, all)
	sections := []Section{{}}
	for _, l := range all {
		n, rest := numbered(l.text)
		if name, ok := heading(rest, l.bold); ok {
			sections = append(sections, Section{Name: name})
			continue
		}
		if isList {
			l.text = rest
		}
		if l.text == "" {
			continue
		}
		last := &sections[len(sections)-1]
		last.Lines = append(last.Lines, Line{Text: l.text, AsWritten: !isList && n >= 0 || misleading(l.text)})
	}
	if len(sections[0].Lines) == 0 {
		sections = sections[1:]
	}
	return sections
}

// allNumbered reports whether the ingredients count 1, 2, 3, again from 1 below a
// heading if they like. Only then is it sure that "2. 100 g flour" is not 2 of
// something.
func allNumbered(heading headingRule, lines []textLine) bool {
	count, last, first := 0, 0, true
	for _, l := range lines {
		n, rest := numbered(l.text)
		next := n == last+1 || first && n == 1
		if _, ok := heading(rest, l.bold); ok {
			if first = true; next {
				last = n
			}
			continue
		}
		if !next {
			return false
		}
		count, last, first = count+1, n, false
	}
	return count >= 2
}

// stepsOf makes steps of lines. Their numbers go, because the page gives them new
// ones. People forget some or use one twice, but "350. Bake" is no number of a step.
func stepsOf(lines []textLine) []Step { return stepsBy(heading, lines) }

func stepsBy(heading headingRule, lines []textLine) (steps []Step) {
	last := 0
	var titles []string
	for _, l := range lines {
		text := strings.TrimSpace(innerBreak.Replace(clean(l.text)))
		if n, rest := numbered(text); n == 1 || last > 0 && n > 0 && max(n-last, last-n) <= 10 {
			last, text = n, rest
		}
		if text == "" {
			continue
		}
		if name, ok := heading(text, l.bold); ok {
			titles = append(titles, name)
			continue
		}
		steps = append(steps, Step{strings.Join(titles, ": "), text})
		titles = nil
	}
	if titles != nil {
		steps = append(steps, Step{Title: strings.Join(titles, ": ")})
	}
	return steps
}
