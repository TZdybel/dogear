package otherapps

import (
	"archive/zip"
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
)

const (
	tandoor       = "tandoor"
	tandoorRecipe = "recipe.json"
)

// Limits for Tandoor, which has a ZIP for each recipe in a ZIP. They are variables
// so that tests are quick.
var (
	maxTandoorZIP       int64 = 30 << 20 // of one recipe, with its picture
	maxTandoorZIPs      int64 = 2 << 30
	maxTandoorDirectory int64 = 1 << 20 // the list of files in it, which Go reads whole
	maxTandoorRecipe    int64 = 2 << 20
	maxTandoorText      int64 = 64 << 20
)

// readTandoor reads an export with a ZIP for each recipe, or one of these ZIPs by
// itself: Safari unpacks the outer one.
func readTandoor(ctx context.Context, files []entry) (*Export, error) {
	var recipes []entry
	for _, f := range files {
		dir, name := f.folder()
		if f.name == tandoorRecipe || strings.Count(dir, "/") <= 1 && strings.HasSuffix(strings.ToLower(name), ".zip") {
			recipes = append(recipes, f)
		}
	}
	zips, text := maxTandoorZIPs, maxTandoorText
	return newExport(tandoor).each(ctx, recipes, func(f entry) (*reading, bool, error) {
		inner := files
		if f.name != tandoorRecipe {
			data, tooLarge, err := f.unpack(maxTandoorZIP)
			if zips -= int64(len(data)); zips < 0 {
				return nil, false, fmt.Errorf("%w: more than %d bytes of recipe files", ErrTooMuch, maxTandoorZIPs)
			}
			if tooLarge {
				err = errTooLarge
			}
			if err == nil {
				inner, err = openTandoor(data)
			}
			if err != nil {
				return nil, false, err
			}
		}
		at := slices.IndexFunc(inner, func(f entry) bool { return f.name == tandoorRecipe })
		if at < 0 {
			return nil, false, nil
		}
		data, tooLarge, err := inner[at].unpack(maxTandoorRecipe)
		if text -= int64(len(data)); text < 0 {
			return nil, false, fmt.Errorf("%w: more than %d bytes of recipes", ErrTooMuch, maxTandoorText)
		}
		if tooLarge {
			err = errTooLarge
		}
		if err != nil {
			return nil, false, err
		}
		o, err := decode(data)
		if err != nil {
			return nil, false, err
		}
		_, fits := o["steps"].([]any)
		m := tandoorReading{newReading(o, f.name)}
		err = m.read()
		if p := slices.IndexFunc(inner, isTandoorPicture); p >= 0 {
			// Not from inner: that would keep this ZIP in memory.
			m.recipe.Picture = func() (io.ReadCloser, error) { return openTandoorPicture(files, f) }
		}
		return &m.reading, fits, err
	})
}

func isTandoorPicture(f entry) bool { return strings.HasPrefix(f.name, "image.") }

// openTandoor lists the files in the ZIP of a recipe.
func openTandoor(data []byte) ([]entry, error) {
	r := &directory{bytes.NewReader(data), maxTandoorDirectory}
	z, err := zip.NewReader(r, int64(len(data)))
	if err != nil {
		return nil, err
	}
	r.left = math.MaxInt64
	return entries(z), nil
}

// directory limits what is read before anyone can count the files in a ZIP.
type directory struct {
	io.ReaderAt
	left int64
}

func (d *directory) ReadAt(p []byte, at int64) (int, error) {
	if d.left -= int64(len(p)); d.left < 0 {
		return 0, errTooLarge
	}
	return d.ReaderAt.ReadAt(p, at)
}

// openTandoorPicture unpacks the ZIP of a recipe once more.
func openTandoorPicture(files []entry, f entry) (io.ReadCloser, error) {
	if f.name != tandoorRecipe {
		data, _, err := f.unpack(maxTandoorZIP)
		if err != nil {
			return nil, err
		}
		if files, err = openTandoor(data); err != nil {
			return nil, err
		}
	}
	return files[slices.IndexFunc(files, isTandoorPicture)].open()
}

// ---- What makes the recipe ----

type tandoorReading struct{ reading }

// tandoorLine is an ingredient. Its parts are empty for a heading.
type tandoorLine struct {
	quantity, unit, food, note string
	heading                    string
	line                       Line
}

func (m *tandoorReading) read() error {
	r := m.recipe
	if err := m.title(); err != nil {
		return err
	}
	if err := m.steps(); err != nil {
		return err
	}
	r.Description = m.text(m.object, "description", "")
	r.Prep = m.time("working_time", PrepTime)
	r.Cook = m.time("waiting_time", CookTime) // Tandoor puts cooking there itself
	m.servings()
	r.Labels = m.names("keywords", Labels)
	r.Source = m.text(m.object, "source_url", Source)
	m.nutrition()
	m.unknown(func(field string) bool { return slices.Contains(tandoorFields, field) })
	return nil
}

// tandoorFields are all fields that are read, or left out on purpose.
var tandoorFields = strings.Fields("name steps description working_time waiting_time servings servings_text keywords source_url nutrition internal")

func (m *tandoorReading) steps() error {
	list, err := m.strictList("steps")
	if err != nil {
		return err
	}
	type part struct { // a step that has ingredients
		name  string
		step  int // its number, or 0 if it has nothing to show
		lines []tandoorLine
	}
	var parts []part
	size := 0
	for n, v := range list {
		o, ok := v.(object)
		if !ok {
			return fmt.Errorf("step %d: not an object", n+1)
		}
		text, isText := o["instruction"].(string)
		if v, ok := o["instruction"]; !ok || v != nil && !isText {
			return fmt.Errorf("step %d: no text", n+1)
		}
		ingredients, isList := o["ingredients"].([]any)
		if !isList {
			return fmt.Errorf("step %d: no list of ingredients", n+1)
		}
		p := part{name: oneLine(m.text(o, "step.name", ""))}
		for i, v := range ingredients {
			line, err := m.ingredient(v)
			if err != nil {
				return fmt.Errorf("step %d, ingredient %d: %w", n+1, i+1, err)
			}
			p.lines = append(p.lines, line)
		}
		// A few names can fill the memory if templates repeat them.
		if text, err = fillTemplates(text, p.lines, maxText-size); err != nil {
			return fmt.Errorf("step %d: %w", n+1, err)
		}
		size += len(text)
		step := Step{p.name, strings.TrimSpace(text)}
		if time := m.minutes(o["time"]); time != "" && step.Title != "" {
			step.Title += " (" + time + ")"
		} else if time != "" {
			step.Title = time
		}
		if step != (Step{}) {
			m.recipe.Steps = append(m.recipe.Steps, step)
			p.step = len(m.recipe.Steps)
		}
		p.lines = slices.DeleteFunc(p.lines, func(l tandoorLine) bool { return l.heading == "" && l.line.Text == "" })
		if len(p.lines) > 0 {
			parts = append(parts, p)
		}
	}

	var sections []Section
	named := false // a line without a heading would seem to belong to the one above
	for _, p := range parts {
		switch {
		case len(parts) == 1:
		case p.name != "":
			sections, named = append(sections, Section{Name: p.name}), true
		case named && p.step > 0 && p.lines[0].heading == "":
			sections = append(sections, Section{Step: p.step})
		}
		for _, l := range p.lines {
			if l.heading != "" {
				sections, named = append(sections, Section{Name: l.heading}), true
				continue
			}
			if sections == nil {
				sections = []Section{{}}
			}
			last := &sections[len(sections)-1]
			last.Lines = append(last.Lines, l.line)
		}
	}
	m.recipe.Sections = sections
	return nil
}

func (m *tandoorReading) ingredient(v any) (l tandoorLine, err error) {
	o, ok := v.(object)
	if !ok {
		return l, errors.New("not an object")
	}
	known := false
	for _, field := range []string{"amount", "unit", "food", "note"} {
		_, has := o[field]
		known = known || has
	}
	if !known {
		return l, errors.New("no known field")
	}
	n := 0.0
	if !blank(o["amount"]) {
		if n, ok = number(o["amount"]); !ok || n >= 1e6 {
			return l, errors.New("the amount is not a number, or too large")
		}
	}
	unit, errUnit := nameOf(o["unit"], true)
	food, errFood := nameOf(o["food"], true)
	if errUnit != nil || errFood != nil {
		return l, errors.New("a unit or food without a name")
	}
	note, ok := o["note"].(string)
	if !ok && o["note"] != nil {
		return l, errors.New("the note is not a text")
	}
	note = oneLine(note)
	isHeader, ok := o["is_header"].(bool)
	noAmount, isBool := o["no_amount"].(bool)
	if !ok && o["is_header"] != nil || !isBool && o["no_amount"] != nil {
		return l, errors.New("is_header or no_amount is not true or false")
	}

	if isHeader {
		if l.heading = note; note == "" {
			l.heading = food
		}
		return l, nil
	}
	if !noAmount && math.Abs(n-1) >= 0.0001 { // as Tandoor shows it
		unit, food = m.plural(o["unit"], unit), m.plural(o["food"], food)
	}
	l = tandoorLine{quantity: amount(n), unit: unit, food: food, note: note}
	if noAmount || l.quantity == "" {
		l.quantity, l.unit = "", ""
	}
	l.line = lineOf(l.quantity, l.unit, l.food, l.note)
	// A person turned the amount off, so "2 eggs" in the note is none either.
	l.line.AsWritten = l.line.AsWritten || noAmount || l.food == "" && l.quantity == "" && misleading(l.note)
	return l, nil
}

// template matches what people put into steps, so that amounts are shown there too.
var template = regexp.MustCompile(`\{\{\s*(?:ingredients\s*\[\s*(\d{1,9})\s*\]\s*(?:\.\s*(amount|unit|food|note)\s*)?|scale\s*\(\s*(\d+(?:\.\d+)?)\s*\)\s*)\}\}`)

// fillTemplates writes the ingredients into the text of their step, as Tandoor shows
// it. Nothing is run: what isn't one of the few known forms stays as it is. The error
// is errTooLarge as soon as there are more than limit bytes.
func fillTemplates(text string, lines []tandoorLine, limit int) (string, error) {
	var out strings.Builder
	for {
		at := template.FindStringSubmatchIndex(text)
		if at == nil {
			break
		}
		group := func(n int) string {
			if at[2*n] < 0 {
				return ""
			}
			return text[at[2*n]:at[2*n+1]]
		}
		value := group(3)
		if value == "" {
			value = text[at[0]:at[1]]
			if n, _ := strconv.Atoi(group(1)); n < len(lines) {
				l := lines[n]
				switch group(2) {
				case "":
					value = lineOf(l.quantity, l.unit, l.food, "").Text
				case "amount":
					value = l.quantity
				case "unit":
					value = l.unit
				case "food":
					value = l.food
				case "note":
					value = l.note
				}
			}
		}
		out.WriteString(text[:at[0]])
		out.WriteString(value)
		if text = text[at[1]:]; out.Len() > limit {
			return "", errTooLarge
		}
	}
	out.WriteString(text)
	if out.Len() > limit {
		return "", errTooLarge
	}
	return out.String(), nil
}

// ---- What may be missing ----

// minutes writes the time of a step.
func (m *tandoorReading) minutes(v any) string {
	n, ok := number(v)
	if !ok && !blank(v) {
		m.lost["step.time"] = true
	}
	if n = math.Round(n); n == 0 {
		return ""
	}
	return strconv.FormatFloat(n, 'f', 0, 64) + " min"
}

func (m *tandoorReading) time(field string, kind Kind) int {
	v := m.object[field]
	n, ok := number(v)
	if !ok && !blank(v) {
		m.lose(field, kind, v)
		return 0
	}
	out := m.timeOf(field, n, true)
	if out == 0 && n > 0 {
		m.lose(field, kind, v)
	}
	return out
}

// servings are a number and a text. The number counts people only if the text says
// so, or nothing.
func (m *tandoorReading) servings() {
	text := m.text(m.object, "servings_text", Yield)
	v := m.object["servings"]
	n, ok := number(v)
	switch {
	case !ok && !blank(v):
		m.lose("servings", Servings, v)
		m.fact(Yield, text)
	case text != "" && servings("1 "+text) == 0:
		m.fact(Yield, strings.TrimSpace(amount(n)+" "+text))
	default:
		if m.recipe.Servings = fewServings(n); m.recipe.Servings == 0 && n != 0 {
			m.lose("servings", Servings, v)
		}
	}
}

func (m *tandoorReading) nutrition() {
	v := m.object["nutrition"]
	o, ok := v.(object)
	if !ok && !blank(v) {
		m.lose("nutrition", Nutrition, v)
	}
	value := func(field string) (n float64) {
		n, ok := number(o[field])
		if !ok && !blank(o[field]) {
			m.lose("nutrition."+field, Nutrition, o[field])
		}
		return n
	}
	write := func(n float64) string { return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64) }
	calories, protein, fat, carbohydrate := value("calories"), value("proteins"), value("fats"), value("carbohydrates")
	if calories > 0 {
		m.recipe.Calories = write(calories) + " kcal"
	}
	var all []string
	if protein+fat+carbohydrate > 0 {
		all = []string{"protein " + write(protein) + " g", "fat " + write(fat) + " g", "carbohydrate " + write(carbohydrate) + " g"}
	}
	source := m.text(o, "nutrition.source", Nutrition)
	if source != "" && calories+protein+fat+carbohydrate > 0 {
		all = append(all, "source: "+source)
	}
	m.fact(Nutrition, strings.Join(all, ", "))
}
