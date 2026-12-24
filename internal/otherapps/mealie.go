package otherapps

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const mealie = "mealie"

// Limits for Mealie. Its recipes usually have 5 to 30 KB, and pictures are never
// in them. They are variables so that tests are quick.
var (
	maxMealieRecipe int64 = 2 << 20
	maxMealieText   int64 = 64 << 20
)

// mealieBackup recognises a backup by its names alone. It holds password hashes
// and secrets, so nothing in it is read.
func mealieBackup(files []entry) bool {
	database, data := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		outer, name, inFolder := strings.Cut(f.name, "/")
		if !inFolder {
			outer, name = "", outer
		}
		switch {
		case name == "database.json":
			database[outer] = true
		case strings.HasPrefix(name, "data/"):
			data[outer] = true
		case outer == "data": // at the top level
			data[""] = true
		}
	}
	for outer := range database {
		if data[outer] {
			return true
		}
	}
	return false
}

// readMealie reads an export of many recipes, with recipes/<slug>/<slug>.json, or
// the download of one, with <slug>.json at the top level.
func readMealie(ctx context.Context, files []entry) (*Export, error) {
	var recipes []entry
	pictures := map[string]*zip.File{} // by the folder of the recipe
	many, single := 0, 0
	for _, f := range files {
		dir, name := f.folder()
		parent := path.Dir(strings.TrimSuffix(dir, "/")) // of the recipe's own folder
		switch {
		case dir != "" && path.Base(parent) == "recipes" && name == path.Base(dir)+".json":
			recipes = append(recipes, f)
			many++
		case dir == "" && strings.HasSuffix(name, ".json"):
			recipes = append(recipes, f)
			single++
		case strings.HasPrefix(name, "original."): // the others are small cuts of it
			if at := strings.TrimSuffix(dir, "images/"); pictures[at] == nil && (dir == "" || at != dir) {
				pictures[at] = f.file
			}
		}
	}
	if many > maxRecipes {
		return nil, fmt.Errorf("%w: %d recipes", ErrTooMuch, many)
	}
	if single > 1 {
		delete(pictures, "") // whose is it?
	}

	e := &Export{App: mealie, Lost: map[string]int{}}
	var unpacked int64
	known := false
	for _, f := range recipes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(e.Recipes)+len(e.Failed) >= maxRecipes {
			return nil, fmt.Errorf("%w: more than %d recipes", ErrTooMuch, maxRecipes)
		}
		data, tooLarge, err := f.unpack(maxMealieRecipe)
		if unpacked += int64(len(data)); unpacked > maxMealieText {
			return nil, fmt.Errorf("%w: more than %d bytes of recipes", ErrTooMuch, maxMealieText)
		}
		var o object
		switch {
		case tooLarge:
			err = errors.New("too large")
		case err == nil:
			o, err = decode(data)
		}
		dir, name := f.folder()
		slug, hasSlug := o["slug"].(string)
		if dir == "" && slug+".json" != name {
			continue // some other file
		}
		if _, ok := o["recipe_ingredient"]; ok && hasSlug {
			known = true
		}
		m := reading{object: o, recipe: &Recipe{File: f.name}, lost: map[string]bool{}}
		if err == nil {
			err = m.read()
		}
		if err != nil {
			e.Failed = append(e.Failed, Failure{f.name, err})
			continue
		}
		if p := pictures[dir]; p != nil {
			m.recipe.Picture = func() (io.ReadCloser, error) { return p.Open() }
		}
		kept, err := e.add(m.recipe)
		if err != nil {
			return nil, err
		}
		if !kept {
			continue
		}
		for field := range m.lost {
			e.Lost[field]++
		}
	}
	switch {
	case !known:
		return nil, ErrUnknown
	case len(e.Recipes) == 0:
		return nil, fmt.Errorf("%w: none of %d recipes can be read, %.100q: %w", ErrUnknown, len(e.Failed), e.Failed[0].File, e.Failed[0].Err)
	}
	return e, nil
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

// reading is one recipe of Mealie while it is read.
type reading struct {
	object
	recipe *Recipe
	lost   map[string]bool
}

func (m *reading) read() error {
	r := m.recipe
	name, ok := m.object["name"].(string)
	if r.Title = strings.TrimSpace(name); !ok || r.Title == "" {
		return errors.New("no name")
	}
	if err := m.ingredients(); err != nil {
		return err
	}
	if err := m.steps(); err != nil {
		return err
	}
	r.Description = m.text(m.object, "description", "")
	r.Source = m.text(m.object, "org_url", Source)
	r.Created = m.created()
	m.servings()
	r.Prep = m.time("prep_time", PrepTime, true)
	if m.empty("perform_time") && m.empty("perform_time_seconds") && !m.empty("cook_time") {
		r.Cook = m.time("cook_time", CookTime, true) // some old recipes have only this one
	} else {
		r.Cook = m.time("perform_time", CookTime, true)
	}
	m.time("total_time", TotalTime, false)
	r.Labels = append(m.names("recipe_category", Labels), m.names("tags", Labels)...)
	m.rating()
	m.fact(Tools, strings.Join(m.names("tools", Tools), ", "))
	m.nutrition()
	for _, v := range m.list(m.object, "comments", Comments) {
		m.fact(Comments, m.text(object{"text": part(v, "text")}, "comments.text", Comments))
	}
	m.notes()
	return nil
}

// ---- What makes the recipe ----

func (m *reading) ingredients() error {
	list, err := m.strictList("recipe_ingredient")
	if err != nil {
		return err
	}
	sections := []Section{{}}
	for n, v := range list {
		title, line, err := m.ingredient(v)
		if err != nil {
			return fmt.Errorf("ingredient %d: %w", n+1, err)
		}
		if title != "" {
			sections = append(sections, Section{Name: title})
		}
		if line.Text != "" {
			last := &sections[len(sections)-1]
			last.Lines = append(last.Lines, line)
		}
	}
	if len(sections[0].Lines) == 0 {
		sections = sections[1:]
	}
	m.recipe.Sections = sections
	return nil
}

// ingredient returns the line, and the title if a section begins with it.
func (m *reading) ingredient(v any) (title string, line Line, err error) {
	if text, ok := v.(string); ok {
		return "", Line{Text: oneLine(text)}, nil
	}
	o, ok := v.(object)
	if !ok {
		return "", line, errors.New("neither an object nor a text")
	}
	known := false
	for _, field := range []string{"quantity", "unit", "food", "referenced_recipe", "note"} {
		_, has := o[field]
		known = known || has
	}
	if !known {
		return "", line, errors.New("no known field")
	}
	n := 0.0
	if !blank(o["quantity"]) {
		if n, ok = number(o["quantity"]); !ok || n >= 1e6 {
			return "", line, errors.New("the quantity is not a number, or too large")
		}
	}
	unit, errUnit := nameOf(o["unit"], true)
	food, errFood := nameOf(o["food"], true)
	linked, errLinked := nameOf(o["referenced_recipe"], false)
	if errUnit != nil || errFood != nil || errLinked != nil {
		return "", line, errors.New("a unit, food or linked recipe without a name")
	}
	note, ok := o["note"].(string)
	if !ok && o["note"] != nil {
		return "", line, errors.New("the note is not a text")
	}
	note = oneLine(note)

	title = m.text(o, "ingredient.title", "")
	quantity := amount(n)
	if quantity == "" {
		unit = "" // as Mealie shows it
	} else if n > 1 {
		unit = m.plural(o["unit"], unit)
	}
	if quantity == "" || n > 1 && unit == "" {
		food = m.plural(o["food"], food)
	}
	if food == "" {
		food = linked
	}
	m.substitutes(o, food, note)

	rest := food
	switch {
	case food == "":
		rest = note
		off, isBool := o["disable_amount"].(bool)
		if !isBool && !blank(o["disable_amount"]) {
			m.lost["disable_amount"] = true
		}
		// Exports of older versions have a quantity of 1 next to whole lines such
		// as "240 g flour".
		if n == 1 && unit == "" && (off || startsWithNumber(note)) {
			quantity = ""
		}
	case strings.ContainsAny(note, "()"):
		rest += ", " + note
	case note != "":
		rest += " (" + note + ")" // so that it is not part of the food's name
	}
	switch {
	case rest == "" && unit == "":
		return title, Line{}, nil // a number of nothing
	case quantity != "" && unit == "" && startsWithNumber(rest):
		quantity += " x" // "2 x 400 g tins", and not 2400 g
	}
	line.Text = oneLine(quantity + " " + unit + " " + rest)
	// "2 pounds" of "8 oz steaks" are not 2 pounds and 8 ounces.
	line.AsWritten = food != "" && quantity == "" || poundsOfOunces.MatchString(unit+" "+rest)
	return title, line, nil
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

func (m *reading) steps() error {
	list, err := m.strictList("recipe_instructions")
	if err != nil {
		return err
	}
	for n, v := range list {
		o, isObject := v.(object)
		if isObject {
			v = o["text"]
		}
		text, ok := v.(string)
		if !ok {
			return fmt.Errorf("step %d: no text", n+1)
		}
		step := Step{Text: strings.TrimSpace(text)}
		// One is the heading above some steps, the other the name of this one.
		heading := m.text(o, "step.title", "")
		summary := m.text(o, "step.summary", "")
		step.Title = heading
		if heading != "" && summary != "" {
			step.Title += ": "
		}
		step.Title += summary
		if step != (Step{}) {
			m.recipe.Steps = append(m.recipe.Steps, step)
		}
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

func (m *reading) created() time.Time {
	for _, field := range []string{"created_at", "date_added"} {
		if m.empty(field) {
			continue
		}
		text, _ := words(m.object[field])
		for _, day := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
			for _, zone := range []string{"", "Z07:00", "Z0700", "Z07"} {
				if at, err := time.Parse(day+zone, text); err == nil {
					return at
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

func (m *reading) servings() {
	r, v := m.recipe, m.object["recipe_servings"]
	n, ok := number(v)
	if r.Servings = fewServings(n); r.Servings == 0 && !blank(v) && (!ok || n != 0) {
		m.lose("recipe_servings", Servings, v)
	}

	yield := m.text(m.object, "recipe_yield", Yield)
	v = m.object["recipe_yield_quantity"]
	n, ok = number(v)
	if !ok && !blank(v) {
		m.lose("recipe_yield_quantity", Yield, v)
	}
	portions := servings(yield)
	if quantity := amount(n); quantity != "" {
		yield = strings.TrimSpace(quantity + " " + yield)
		portions = servings(yield)
	} else if n, ok := number(yield); ok { // older versions had only the text
		portions = fewServings(n)
	}
	m.fact(Yield, yield)
	if r.Servings == 0 {
		r.Servings = portions
	}
}

// time reads a time that Mealie has as a text and in newer versions also in
// seconds. The text always goes into the original text, because it can be a range.
// The result is in minutes, or 0. wanted is false if only the text matters.
func (m *reading) time(field string, kind Kind, wanted bool) int {
	text := m.text(m.object, field, kind)
	if strings.EqualFold(text, "none") { // what old versions wrote for no time
		text = ""
	}
	v := m.object[field+"_seconds"]
	seconds, ok := number(v)
	if !ok && !blank(v) {
		m.lose(field+"_seconds", kind, v)
	}
	n, known := seconds/60, seconds > 0
	if known && text == "" {
		text = strconv.FormatFloat(max(1, math.Round(n)), 'f', 0, 64) + " min"
	}
	m.fact(kind, text)
	if !wanted || !known && text == "" {
		return 0
	}
	if !known {
		n, known = minutes(text)
	}
	if known && n == 0 {
		return 0
	}
	if n = max(1, math.Round(n)); !known || n > 9999 {
		m.lost[field] = true
		return 0
	}
	return int(n)
}

func (m *reading) rating() {
	v := m.object["rating"]
	n, ok := number(v)
	switch {
	case blank(v) || ok && n == 0:
	case ok && n <= 5:
		m.recipe.Stars = n
	default:
		m.lose("rating", Rating, v)
	}
}

func (m *reading) nutrition() {
	v := m.object["nutrition"]
	o, ok := v.(object)
	if !ok && !blank(v) {
		m.lose("nutrition", Nutrition, v)
	}
	calories := m.text(o, "nutrition.calories", Nutrition)
	if _, ok := number(calories); ok {
		calories += " kcal"
	}
	m.recipe.Calories = calories
	var all []string
	for _, name := range []string{"protein", "fat", "saturated fat", "unsaturated fat", "trans fat", "carbohydrate", "sugar", "fiber", "cholesterol", "sodium"} {
		if text := m.text(o, "nutrition."+strings.ReplaceAll(name, " ", "_")+"_content", Nutrition); text != "" {
			all = append(all, name+" "+text)
		}
	}
	m.fact(Nutrition, strings.Join(all, ", "))
}

func (m *reading) notes() {
	var all []string
	for _, v := range m.list(m.object, "notes", Notes) {
		o, _ := v.(object)
		if _, titled := o["title"]; !titled {
			o = object{"text": part(v, "text")}
		}
		if note := strings.TrimSpace(m.text(o, "notes.title", Notes) + "\n" + m.text(o, "notes.text", Notes)); note != "" {
			all = append(all, note)
		}
	}
	m.recipe.Notes = strings.Join(all, "\n\n")
}

// substitutes writes what can stand in for an ingredient: "butter: margarine".
func (m *reading) substitutes(o object, food, note string) {
	var all []string
	for _, v := range m.list(o, "substitutions", Substitutes) {
		s, ok := v.(object)
		if !ok {
			s = object{"note": v}
		}
		name, err := nameOf(s["substitute_food"], true)
		if err != nil {
			m.lose("substitutions", Substitutes, s["substitute_food"])
		}
		remark := m.text(s, "substitutions.note", Substitutes)
		if name != "" && remark != "" {
			name += ", "
		}
		if name += remark; name != "" {
			all = append(all, name)
		}
	}
	if len(all) == 0 {
		return
	}
	if food == "" {
		food = note
	}
	text := strings.Join(all, "; ")
	if food != "" {
		text = food + ": " + text
	}
	m.fact(Substitutes, text)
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
