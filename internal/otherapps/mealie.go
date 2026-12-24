package otherapps

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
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
	pictures := map[string]entry{} // by the folder of the recipe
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
			at := strings.TrimSuffix(dir, "images/")
			if _, seen := pictures[at]; !seen && (dir == "" || at != dir) {
				pictures[at] = f
			}
		}
	}
	if many > maxRecipes {
		return nil, fmt.Errorf("%w: %d recipes", ErrTooMuch, many)
	}
	if single > 1 {
		delete(pictures, "") // whose is it?
	}

	e := newExport(mealie)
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
			err = errTooLarge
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
		m := mealieReading{newReading(o, f.name)}
		if err == nil {
			err = m.read()
		}
		if p, ok := pictures[dir]; ok {
			m.recipe.Picture = p.open
		}
		if err := e.keep(&m.reading, err); err != nil {
			return nil, err
		}
	}
	return e.done(known)
}

type mealieReading struct{ reading }

func (m *mealieReading) read() error {
	r := m.recipe
	if err := m.title(); err != nil {
		return err
	}
	if err := m.ingredients(); err != nil {
		return err
	}
	if err := m.steps(); err != nil {
		return err
	}
	r.Description = m.text(m.object, "description", "")
	r.Source = m.text(m.object, "org_url", Source)
	r.Created = m.date("created_at", "date_added")
	m.servings()
	r.Prep = m.time("prep_time", PrepTime, true)
	if m.empty("perform_time") && m.empty("perform_time_seconds") && !m.empty("cook_time") {
		r.Cook = m.time("cook_time", CookTime, true) // some old recipes have only this one
	} else {
		r.Cook = m.time("perform_time", CookTime, true)
	}
	m.time("total_time", TotalTime, false)
	r.Labels = append(m.names("recipe_category", Labels), m.names("tags", Labels)...)
	m.rating("rating")
	m.fact(Tools, strings.Join(m.names("tools", Tools), ", "))
	m.nutrition()
	for _, v := range m.list(m.object, "comments", Comments) {
		m.fact(Comments, m.text(object{"text": part(v, "text")}, "comments.text", Comments))
	}
	m.notes()
	return nil
}

// ---- What makes the recipe ----

func (m *mealieReading) ingredients() error {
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
func (m *mealieReading) ingredient(v any) (title string, line Line, err error) {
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

	if food == "" {
		off, isBool := o["disable_amount"].(bool)
		if !isBool && !blank(o["disable_amount"]) {
			m.lost["disable_amount"] = true
		}
		// Exports of older versions have a quantity of 1 next to whole lines such
		// as "240 g flour".
		if n == 1 && unit == "" && (off || startsWithNumber(note)) {
			quantity = ""
		}
	}
	return title, lineOf(quantity, unit, food, note), nil
}

func (m *mealieReading) steps() error {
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

// ---- What may be missing ----

func (m *mealieReading) servings() {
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
func (m *mealieReading) time(field string, kind Kind, wanted bool) int {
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
	return m.timeOf(field, n, known)
}

func (m *mealieReading) nutrition() {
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

func (m *mealieReading) notes() {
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
func (m *mealieReading) substitutes(o object, food, note string) {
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
