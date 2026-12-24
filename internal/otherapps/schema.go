package otherapps

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// Schema is the App of recipes in the format of schema.org if nothing tells who
	// wrote them, or if it was Dogear.
	Schema     = "schema"
	nextcloud  = "nextcloud"
	recipeSage = "recipesage"

	schemaRecipe = "recipe.json"
	authorNotes  = "Author Notes" // what RecipeSage calls the notes of a person
)

// Limits for schema.org. They are variables so that tests are quick.
var (
	maxSchemaRecipe int64 = 2 << 20 // one recipe without pictures
	maxSchemaText   int64 = 64 << 20
)

// readSchemaZIP reads a folder of Nextcloud Cookbook, or what Dogear writes for other
// apps: a folder for each recipe with recipe.json and full.jpg.
func readSchemaZIP(ctx context.Context, files []entry) (*Export, error) {
	var recipes []entry
	pictures := map[string]entry{} // by the folder of the recipe
	for _, f := range files {
		dir, name := f.folder()
		if name == schemaRecipe {
			recipes = append(recipes, f)
		} else if _, seen := pictures[dir]; !seen && strings.HasPrefix(name, "full.") {
			pictures[dir] = f
		}
	}
	e := newExport("")
	text := maxSchemaText
	return e.each(ctx, recipes, func(f entry) (*reading, bool, error) {
		data, tooLarge, err := f.unpack(maxSchemaRecipe)
		if text -= int64(len(data)); text < 0 {
			return nil, false, fmt.Errorf("%w: more than %d bytes of recipes", ErrTooMuch, maxSchemaText)
		}
		if tooLarge {
			err = errTooLarge
		}
		if err != nil {
			return nil, false, err
		}
		o, err := decode(bytes.TrimPrefix(data, []byte(byteOrderMark)))
		if err != nil {
			return nil, false, err
		}
		if fits, err := isSchema(o); !fits {
			return nil, false, err
		}
		m := schemaReading{reading: newReading(o, f.name)}
		m.own = m.byDogear()
		if e.App == "" {
			e.App = nextcloud
			if m.own {
				e.App = Schema
			}
		}
		err = m.read()
		dir, _ := f.folder()
		if p, ok := pictures[dir]; ok {
			m.recipe.Picture = p.open
		}
		return &m.reading, true, err
	})
}

// readSchemaJSON reads a single JSON with one or many recipes, as RecipeSage writes
// it. Pictures can be inside.
func readSchemaJSON(ctx context.Context, file io.ReaderAt, size int64) (*Export, error) {
	e := newExport("")
	known, tries := false, 0
	err := newJSONItems(file, size).each(func(item []byte, list string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if tries++; tries > maxTries && !known {
			return errForeign
		}
		if item != nil && item[0] != '{' {
			return nil
		}
		n := len(e.Recipes) + len(e.Failed) + 1
		m := schemaReading{reading: newReading(nil, fmt.Sprint("recipe ", n))}
		fits, err := false, errTooLarge
		if item != nil {
			if m.object, err = decode(item); err == nil {
				if fits, err = isSchema(m.object); !fits && err == nil {
					return nil
				}
			}
		}
		if known = known || fits; known && n > maxRecipes {
			return fmt.Errorf("%w: more than %d recipes", ErrTooMuch, maxRecipes)
		}
		if fits {
			m.own = m.byDogear()
			if e.App == "" {
				e.App = m.app(list)
			}
			m.sage = e.App == recipeSage
			err = m.read()
			if at, ok := m.picture(); ok {
				m.recipe.Picture = func() (io.ReadCloser, error) { return openDataPicture(file, size, at) }
			}
		}
		return e.keep(&m.reading, err)
	})
	if err != nil && !errors.Is(err, errForeign) {
		return nil, err
	}
	return e.done(known && err == nil)
}

// isSchema reports whether an object is a recipe. Without an error, it is something
// else that websites put next to one.
func isSchema(o object) (bool, error) {
	kinds := itemsOf(o["@type"])
	if len(kinds) > 0 {
		return slices.Contains(kinds, any("Recipe")), nil
	}
	_, hasName := o["name"]
	_, hasLines := o["recipeIngredient"]
	_, hasSteps := o["recipeInstructions"]
	if hasName && (hasLines || hasSteps) {
		return true, nil
	}
	return false, errors.New("not a recipe of schema.org")
}

type schemaReading struct {
	reading
	own  bool // written by Dogear
	sage bool // written by RecipeSage
}

// byDogear recognises a recipe by the field that only Dogear writes.
func (m *schemaReading) byDogear() bool {
	mark, _ := m.object["dogear"].(object)
	_, ok := mark["made_by"]
	return ok
}

// app tells who wrote a JSON by its first recipe. list is the field that has the
// recipes, if any.
func (m *schemaReading) app(list string) string {
	notes := slices.ContainsFunc(itemsOf(m.object["comment"]), isAuthorNotes)
	if list == "recipes" || !m.own && (notes || !m.empty("creditText")) {
		return recipeSage
	}
	return Schema
}

func isAuthorNotes(v any) bool {
	o, _ := v.(object)
	return o["name"] == authorNotes
}

func (m *schemaReading) read() error {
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
	if m.own {
		if err := m.mark(); err != nil {
			return err
		}
	}
	m.comments()
	if r.Description = m.text(m.object, "description", ""); oneLine(r.Description) == oneLine(r.Notes) {
		r.Description = ""
	}
	m.servings()
	r.Prep = m.time("prepTime", PrepTime)
	r.Cook = m.time("cookTime", CookTime)
	m.time("totalTime", TotalTime)
	m.source()
	for _, field := range []string{"recipeCategory", "keywords", "recipeCuisine"} {
		for _, text := range m.texts(field, Labels, "name") {
			for label := range strings.SplitSeq(text, ",") {
				if label = strings.TrimSpace(label); label != "" {
					r.Labels = append(r.Labels, label)
				}
			}
		}
	}
	m.stars()
	m.nutrition()
	m.fact(Tools, strings.Join(m.texts("tool", Tools, "name"), ", "))
	m.created()
	if languages := m.texts("inLanguage", ""); len(languages) > 0 {
		r.Language = languages[0]
	}
	m.unknown(func(field string) bool { return slices.Contains(schemaFields, field) })
	return nil
}

// schemaFields are all fields that are read, or left out on purpose.
var schemaFields = strings.Fields(`@context @type @id name alternateName description comment recipeIngredient recipeInstructions recipeYield prepTime cookTime totalTime
	url isBasedOn mainEntityOfPage creditText author recipeCategory keywords recipeCuisine aggregateRating nutrition tool dateCreated datePublished inLanguage image dogear
	id identifier dateModified printImage imageUrl images thumbnailUrl review reviews video publisher isPartOf cookingMethod sdPublisher suitableForDiet`)

// ---- What makes the recipe ----

func (m *schemaReading) ingredients() error {
	var lines []textLine
	switch v := m.object["recipeIngredient"].(type) {
	case nil:
	case string:
		lines = linesOf(v)
	case []any:
		for n, v := range v {
			if o, ok := v.(object); ok {
				_, hasText := o["text"]
				_, hasName := o["name"]
				if !hasText && !hasName {
					return fmt.Errorf("ingredient %d: no text", n+1)
				}
				if v = o["text"]; blank(v) {
					v = o["name"]
				}
			}
			text, ok := v.(string)
			if !ok && v != nil {
				return fmt.Errorf("ingredient %d: not a text", n+1)
			}
			lines = append(lines, textLine{text: oneLine(text)})
		}
	default:
		return errors.New("recipeIngredient is neither a list nor a text")
	}
	if !m.own {
		m.recipe.Sections = sectionsBy(schemaHeading, lines)
		return nil
	}
	for _, l := range lines {
		s, text := &m.recipe.Sections, oneLine(l.text) // as mark compares it
		if name, ok := strings.CutPrefix(text, "## "); ok {
			*s = append(*s, Section{Name: name})
		} else if text != "" {
			if *s == nil {
				*s = []Section{{}}
			}
			last := &(*s)[len(*s)-1]
			last.Lines = append(last.Lines, Line{Text: text})
		}
	}
	return nil
}

// schemaHeading also knows "## 2 sauces", as Nextcloud Cookbook writes it, and
// "[Sauce]", as RecipeSage does. This format shows nothing bold, so sure is for names
// that have a field of their own.
func schemaHeading(text string, sure bool) (name string, ok bool) {
	if sure {
		return text, true
	}
	if name, ok = heading(text, false); ok || strings.Contains(text, "\n") {
		return name, ok
	}
	if inner, found := strings.CutPrefix(text, "["); found && strings.HasSuffix(inner, "]") {
		name = strings.TrimSpace(inner[:len(inner)-1])
		return name, name != "" && !strings.ContainsAny(name, "[]")
	}
	if rest, found := strings.CutPrefix(text, "## "); found {
		name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), ":"))
		return name, name != ""
	}
	return "", false
}

func (m *schemaReading) steps() error {
	v := m.object["recipeInstructions"]
	var lines []textLine
	if text, ok := v.(string); ok && !m.own {
		lines = linesOf(text)
	} else {
		for n, v := range itemsOf(v) {
			var err error
			if lines, err = m.step(lines, v, 1); err != nil {
				return fmt.Errorf("step %d: %w", n+1, err)
			}
		}
	}
	if !m.own {
		m.recipe.Steps = stepsBy(schemaHeading, lines)
		return nil
	}
	var titles []string // as in stepsBy, none may get lost
	for _, l := range lines {
		if l.bold {
			titles = append(titles, l.text)
			continue
		}
		m.recipe.Steps = append(m.recipe.Steps, Step{strings.Join(titles, ": "), l.text})
		titles = nil
	}
	if titles != nil {
		m.recipe.Steps = append(m.recipe.Steps, Step{Title: strings.Join(titles, ": ")})
	}
	return nil
}

// maxStepLevels is for a section, its steps and what a step is made of.
const maxStepLevels = 3

// step adds a step, or all of a section. A title is bold.
func (m *schemaReading) step(lines []textLine, v any, level int) ([]textLine, error) {
	if text, ok := v.(string); ok {
		return m.addStep(lines, "", text), nil
	}
	if v == nil {
		return lines, nil
	}
	if level > maxStepLevels {
		return nil, errors.New("too many levels")
	}
	o, ok := v.(object)
	if !ok {
		return nil, errors.New("neither an object nor a text")
	}
	inner, hasInner := o["itemListElement"]
	_, hasName := o["name"]
	text, isText := o["text"].(string)
	if v, hasText := o["text"]; v != nil && !isText || !hasText && !hasName && !hasInner {
		return nil, errors.New("no text")
	}
	name := oneLine(m.text(o, "step.name", ""))
	var parts []textLine
	for _, v := range itemsOf(inner) {
		var err error
		if parts, err = m.step(parts, v, level+1); err != nil {
			return nil, err
		}
	}
	if slices.Contains(itemsOf(o["@type"]), any("HowToStep")) {
		// Directions and tips are one step together. Some websites repeat them all in
		// the text of the step. There can be very many, so nothing is searched for.
		all, rest := []string{text}, oneLine(text)
		for _, p := range parts {
			after, repeated := strings.CutPrefix(rest, oneLine(p.text))
			if repeated = repeated && (after == "" || after[0] == ' '); repeated {
				rest = strings.TrimSpace(after)
			} else {
				all = append(all, p.text)
			}
		}
		text, parts = strings.Join(all, "\n"), nil
	}
	if strings.TrimSpace(text) == "" && len(parts) == 0 && !slices.Contains(itemsOf(o["@type"]), any("HowToSection")) {
		name, text = "", name
	}
	return append(m.addStep(lines, name, text), parts...), nil
}

func (m *schemaReading) addStep(lines []textLine, title, text string) []textLine {
	if m.own {
		text = strings.TrimSpace(text)
	} else {
		// Real files have long runs of spaces and empty lines in a step.
		var all []string
		for line := range strings.SplitSeq(innerBreak.Replace(newline.Replace(text)), "\n") {
			if line = oneLine(line); line != "" {
				all = append(all, line)
			}
		}
		text = strings.Join(all, "\n")
	}
	// Websites repeat the beginning of a step as its name.
	if title != "" && !strings.HasPrefix(oneLine(text), title) {
		lines = append(lines, textLine{title, true})
	}
	if text != "" {
		lines = append(lines, textLine{text: text})
	}
	return lines
}

var nameNumber = regexp.MustCompile(` \(\d+\)$`)

// mark reads what only Dogear writes, because schema.org has no place for it.
func (m *schemaReading) mark() error {
	r := m.recipe
	r.FromDogear = true
	// The name can be cut and have a number at its end. If it is another one, someone
	// has changed it in the other app.
	if title := m.text(m.object, "alternateName", ""); strings.HasPrefix(title, nameNumber.ReplaceAllString(r.Title, "")) {
		r.Title = title
	}
	mark, _ := m.object["dogear"].(object)
	list, ok := mark["no_amount"].([]any)
	if !ok && mark["no_amount"] != nil {
		return errors.New("no_amount is not a list")
	}
	without := map[string]bool{}
	for _, v := range list {
		text, ok := v.(string)
		if !ok {
			return errors.New("no_amount has something else than texts")
		}
		without[oneLine(text)] = true
	}
	for _, sec := range r.Sections {
		for i := range sec.Lines {
			sec.Lines[i].AsWritten = without[sec.Lines[i].Text]
		}
	}
	return nil
}

// ---- What may be missing ----

// itemsOf is a list, or a single value as one. Nothing is an empty list.
func itemsOf(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	if blank(v) {
		return nil
	}
	return []any{v}
}

// texts reads a field that is a text, an object with the text in one of the inner
// fields, or a list of these.
func (m *schemaReading) texts(field string, kind Kind, inner ...string) (out []string) {
	for _, v := range itemsOf(m.object[field]) {
		if o, ok := v.(object); ok {
			for _, name := range inner {
				if text, ok := o[name]; ok {
					if v = text; !blank(text) {
						break
					}
				}
			}
		}
		if text, ok := words(v); !ok {
			m.lose(field, kind, v)
		} else if text != "" {
			out = append(out, text)
		}
	}
	return out
}

func (m *schemaReading) comments() {
	var notes []string
	for _, v := range itemsOf(m.object["comment"]) {
		text := m.text(object{"text": part(v, "text")}, "comment.text", Comments)
		if !isAuthorNotes(v) {
			m.fact(Comments, text)
		} else if text != "" {
			notes = append(notes, text)
		}
	}
	m.recipe.Notes = strings.Join(notes, "\n\n")
}

func (m *schemaReading) servings() {
	found := 0
	for _, text := range m.texts("recipeYield", Yield, "value") {
		one := reading{object: object{"recipeYield": text}, recipe: m.recipe, lost: m.lost}
		if one.yield("recipeYield"); found == 0 {
			found = m.recipe.Servings
		}
	}
	mark, _ := m.object["dogear"].(object)
	if none, ok := mark["no_servings"].(bool); m.own && none && found == 1 {
		found = 0 // Tandoor needs a number
	} else if !ok && mark["no_servings"] != nil {
		m.lost["dogear.no_servings"] = true
	}
	m.recipe.Servings = found
}

// time reads "PT1H30M" or words. Such a code goes into the original text only if
// Dogear has no other place for it.
func (m *schemaReading) time(field string, kind Kind) int {
	texts := m.texts(field, kind)
	if len(texts) == 0 {
		return 0
	}
	text := texts[0]
	n, known := minutes(text)
	isCode := known && isoTime.MatchString(text)
	if isCode && n == 0 {
		return 0
	}
	if kind == TotalTime {
		if isCode {
			text = strconv.FormatFloat(max(1, math.Round(n)), 'f', 0, 64) + " min"
		}
		m.fact(kind, text)
		return 0
	}
	out := m.timeOf(field, n, known)
	if !isCode || out == 0 {
		m.fact(kind, text)
	}
	return out
}

func (m *schemaReading) source() {
	r := m.recipe
	for _, field := range []string{"url", "isBasedOn", "mainEntityOfPage", "@id"} {
		for _, text := range m.texts(field, "", "url", "@id") {
			start := strings.ToLower(text[:min(len(text), len("https://"))])
			switch {
			case !strings.HasPrefix(start, "http://") && start != "https://":
				if field == "url" || field == "isBasedOn" {
					m.fact(Source, text)
				}
			case r.Source == "":
				r.Source = text
			}
		}
	}
	names := m.texts("creditText", Source)
	if len(names) == 0 {
		names = m.texts("author", Source, "name")
	}
	if name := strings.Join(names, ", "); r.Source == "" {
		r.Source = name
	} else if name != r.Source {
		m.fact(Source, name)
	}
}

// stars reads the rating of a person. One with a number of votes is the average of a
// website, and goes into the original text.
func (m *schemaReading) stars() {
	list := itemsOf(m.object["aggregateRating"])
	if len(list) == 0 {
		return
	}
	o, ok := list[0].(object)
	if !ok {
		m.lose("aggregateRating", Rating, list[0])
		return
	}
	value := o["ratingValue"]
	n, ok := number(value)
	best := 5.0
	if !blank(o["bestRating"]) {
		best, _ = number(o["bestRating"])
	}
	votes := o["ratingCount"]
	if !something(votes) {
		votes = o["reviewCount"]
	}
	switch {
	case blank(value) || ok && n == 0:
	case ok && something(votes):
		count, _ := words(votes)
		m.fact(Rating, strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64)+" ("+count+")")
	case ok && n <= best:
		m.recipe.Stars = n / best * 5
	default:
		m.lose("aggregateRating", Rating, value)
	}
}

func (m *schemaReading) nutrition() {
	list := itemsOf(m.object["nutrition"])
	if len(list) == 0 {
		return
	}
	o, ok := list[0].(object)
	if !ok {
		m.lose("nutrition", Nutrition, list[0])
		return
	}
	calories := m.text(o, "nutrition.calories", Nutrition)
	if _, ok := number(calories); ok && !m.own {
		calories += " kcal"
	}
	m.recipe.Calories = calories
	var all []string
	for _, f := range [][2]string{
		{"servingSize", "serving size"}, {"proteinContent", "protein"}, {"fatContent", "fat"}, {"saturatedFatContent", "saturated fat"}, {"unsaturatedFatContent", "unsaturated fat"},
		{"transFatContent", "trans fat"}, {"carbohydrateContent", "carbohydrate"}, {"sugarContent", "sugar"}, {"fiberContent", "fiber"}, {"cholesterolContent", "cholesterol"}, {"sodiumContent", "sodium"},
	} {
		if text := m.text(o, "nutrition."+f[0], Nutrition); text != "" {
			all = append(all, f[1]+" "+text)
		}
	}
	if text := m.text(o, "nutrition.description", Nutrition); text != "" {
		all = append(all, text)
	}
	m.fact(Nutrition, strings.Join(all, ", "))
}

// created reads the date on which the recipe was added. In files of Nextcloud
// Cookbook, datePublished is the day of the website.
func (m *schemaReading) created() {
	n, isNumber := number(m.object["dateCreated"]) // seconds, in old files
	switch {
	case isNumber && n > 0 && n < 1e11:
		m.recipe.Created = time.Unix(int64(n), 0).UTC()
	case isNumber && n > 0:
		m.lost["dateCreated"] = true
	case !isNumber:
		m.recipe.Created = m.date("dateCreated")
	}
	if m.sage && m.recipe.Created.IsZero() {
		m.recipe.Created = m.date("datePublished")
	}
}
