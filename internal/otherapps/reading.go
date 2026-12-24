package otherapps

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// reading is one recipe while it is read. The fields that the readers have in
// common are read here.
type reading struct {
	object
	recipe *Recipe
	lost   map[string]bool
}

func newReading(o object, file string) reading {
	return reading{object: o, recipe: &Recipe{File: file}, lost: map[string]bool{}}
}

// object is a JSON object. Fields are looked up by hand, because some may be of
// any type without harm, and others may not.
type object = map[string]any

func decode(data []byte) (object, error) {
	var o object
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !utf8.Valid(data) || d.Decode(&o) != nil || o == nil {
		return nil, errors.New("not a JSON object")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON object")
	}
	return o, nil
}

// ---- What makes the recipe ----

func (m *reading) title() error {
	name, ok := m.object["name"].(string)
	if m.recipe.Title = strings.TrimSpace(name); !ok || m.recipe.Title == "" {
		return errors.New("no name")
	}
	return nil
}

func (m *reading) strictList(field string) ([]any, error) {
	v, ok := m.object[field]
	list, isList := v.([]any)
	if !ok || v != nil && !isList {
		return nil, fmt.Errorf("%s is missing or not a list", field)
	}
	return list, nil
}

// lineOf puts the parts of an ingredient together as a person would type them. The
// text is empty if there is nothing but a quantity.
func lineOf(quantity, unit, food, note string) Line {
	rest := food
	switch {
	case food == "":
		rest = note
	case strings.ContainsAny(note, "()"):
		rest += ", " + note
	case note != "":
		rest += " (" + note + ")" // so that it is not part of the food's name
	}
	switch {
	case rest == "" && unit == "":
		return Line{} // a number of nothing
	case quantity != "" && unit == "" && startsWithNumber(rest):
		quantity += " x" // "2 x 400 g tins", and not 2400 g
	}
	return Line{
		Text: oneLine(quantity + " " + unit + " " + rest),
		// "2 pounds" of "8 oz steaks" are not 2 pounds and 8 ounces.
		AsWritten: food != "" && quantity == "" || poundsOfOunces.MatchString(unit+" "+rest),
	}
}

// poundsOfOunces matches a unit and what follows it if both can be read as one
// weight, in English and Polish. No other units are put together like that.
var poundsOfOunces = regexp.MustCompile(`^(?i)(?:pounds?|lbs?|funt(?:y|a|ów)?)\.?,?\s+(?:` + numeral + `|\pL+)[\s-]*(?:oz|ozs|ounces?|uncj[aeię])(?:$|\PL)`)

// nameOf returns the name of a unit, a food or a linked recipe, or "" if there is
// none. Older versions wrote only the name.
func nameOf(v any, plain bool) (string, error) {
	if blank(v) {
		return "", nil
	}
	if o, ok := v.(object); ok {
		v = o["name"]
	} else if !plain {
		return "", errors.New("not an object")
	}
	name, _ := v.(string)
	if name = oneLine(name); name == "" {
		return "", errors.New("no name")
	}
	return name, nil
}

// plural is the plural of a unit or a food, or its name if it has none.
func (m *reading) plural(v any, name string) string {
	o, _ := v.(object)
	plural := m.text(o, "plural_name", "")
	if plural == "" {
		return name
	}
	return oneLine(plural)
}

// ---- What may be missing ----

func (m *reading) fact(kind Kind, text string) {
	if text != "" {
		m.recipe.Facts = append(m.recipe.Facts, Fact{kind, text})
	}
}

// lose notes a value that was there but can't be used. If its field has a kind,
// people find it in the original text.
func (m *reading) lose(field string, kind Kind, v any) {
	m.lost[field] = true
	text, _ := words(v)
	if b, ok := v.(bool); ok {
		text = strconv.FormatBool(b)
	}
	if kind != "" {
		m.fact(kind, text)
	}
}

func (m *reading) empty(field string) bool { return blank(m.object[field]) }

// text reads a field of o that should be a text. The name can begin with where o
// is, as in "step.title". It is "" for anything else.
func (m *reading) text(o object, name string, kind Kind) string {
	v := o[name[strings.LastIndex(name, ".")+1:]]
	text, ok := words(v)
	if !ok {
		m.lose(name, kind, v)
	}
	return text
}

func (m *reading) list(o object, field string, kind Kind) []any {
	list, ok := o[field].([]any)
	if !ok && !blank(o[field]) {
		m.lose(field, kind, o[field])
	}
	return list
}

// names reads a list of things that have a name.
func (m *reading) names(field string, kind Kind) (out []string) {
	for _, v := range m.list(m.object, field, kind) {
		v = part(v, "name")
		if name, ok := words(v); !ok {
			m.lose(field, kind, v)
		} else if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// date reads the first of the fields that has a date. Without a time zone it is
// taken as UTC. The result is always in UTC: Go would use the computer's own zone if
// that fits.
func (m *reading) date(fields ...string) time.Time {
	for _, field := range fields {
		if m.empty(field) {
			continue
		}
		text, _ := words(m.object[field])
		for _, day := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
			for _, zone := range []string{"", "Z07:00", "Z0700", "Z07"} {
				if at, err := time.Parse(day+zone, text); err == nil {
					return at.UTC()
				}
			}
		}
		if at, err := time.Parse(time.DateOnly, text); err == nil {
			return at
		}
		m.lost[field] = true
	}
	return time.Time{}
}

// timeOf returns the minutes of a field as Dogear can have them, or 0. known says
// whether they could be read.
func (m *reading) timeOf(field string, n float64, known bool) int {
	if known && n == 0 {
		return 0
	}
	if n = max(1, math.Round(n)); !known || n > 9999 {
		m.lost[field] = true
		return 0
	}
	return int(n)
}

func (m *reading) rating(field string) {
	v := m.object[field]
	n, ok := number(v)
	switch {
	case blank(v) || ok && n == 0:
	case ok && n <= 5:
		m.recipe.Stars = n
	default:
		m.lose(field, Rating, v)
	}
}

// yield reads servings that are a text. The text goes into the original text too,
// unless it is only a number.
func (m *reading) yield(field string) {
	text := m.text(m.object, field, Yield)
	n, isNumber := number(text)
	if !isNumber {
		m.fact(Yield, text)
		m.recipe.Servings = servings(text)
	} else if m.recipe.Servings = fewServings(n); m.recipe.Servings == 0 && n != 0 {
		m.lose(field, Yield, text)
	}
}

// unknown notes that there are fields with something in them that the reader
// doesn't know. Their names stay out of the log, because they come from the file.
func (m *reading) unknown(known func(field string) bool) {
	for field, v := range m.object {
		if !known(field) && something(v) {
			m.lost["unknown"] = true
		}
	}
}

// ---- Values ----

// part is the field of an item that is an object. Older versions wrote only the
// text of it. An object without the field stays one, which is no text.
func part(v any, field string) any {
	if o, ok := v.(object); ok {
		if inner, ok := o[field]; ok {
			return inner
		}
	}
	return v
}

// blank reports whether there is nothing in a field.
func blank(v any) bool {
	text, ok := v.(string)
	return v == nil || ok && strings.TrimSpace(text) == ""
}

// something reports whether a value says more than that there is nothing.
func something(v any) bool {
	switch v := v.(type) {
	case bool:
		return v
	case []any:
		return len(v) > 0
	case object:
		return len(v) > 0
	}
	n, isNumber := number(v)
	return !blank(v) && (!isNumber || n != 0)
}

// words is the text in a value. A number is as good as a text. ok is false for
// anything else but null.
func words(v any) (text string, ok bool) {
	switch v := v.(type) {
	case nil:
		return "", true
	case string:
		return strings.TrimSpace(v), true
	case json.Number:
		if n, err := v.Float64(); err == nil && math.Abs(n) < 1e15 {
			return strconv.FormatFloat(n, 'f', -1, 64), true // "4" and not "4.0"
		}
		return v.String(), true
	}
	return "", false
}

var plainNumber = regexp.MustCompile(`^\d+(?:\.\d+)?$`)

// number reads a number that isn't negative, also one that is written as a text.
func number(v any) (n float64, ok bool) {
	text, _ := words(v)
	if !plainNumber.MatchString(text) {
		return 0, false
	}
	n, err := strconv.ParseFloat(text, 64)
	return n, err == nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
