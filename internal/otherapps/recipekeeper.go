package otherapps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

const (
	recipeKeeper     = "recipekeeper"
	recipeKeeperPage = "recipes.html"
)

// Limits for Recipe Keeper, which has all recipes in one page. The largest recipe
// that was seen has 15 KB. They are variables so that tests are quick.
var (
	maxKeeperPage   int64 = 64 << 20
	maxKeeperRecipe       = 2 << 20
	maxKeeperToken        = 1 << 20 // one tag or text, which has to be in memory
)

// readRecipeKeeper reads an export: recipes.html with the pictures in a folder next
// to it. The page is read tag by tag, because its tree takes many times its size.
func readRecipeKeeper(ctx context.Context, files []entry) (*Export, error) {
	e := newExport(recipeKeeper)
	page := slices.IndexFunc(files, func(f entry) bool { return f.name == recipeKeeperPage })
	if page < 0 { // people compress an unpacked folder again
		page = slices.IndexFunc(files, func(f entry) bool {
			dir, name := f.folder()
			return name == recipeKeeperPage && strings.Count(dir, "/") == 1
		})
	}
	if page < 0 {
		return e.done(false)
	}
	pictures := map[string]entry{} // by what the page calls them
	dir, _ := files[page].folder()
	for _, f := range files {
		if name, ok := strings.CutPrefix(f.name, dir); ok {
			pictures[name] = f
		}
	}

	in, err := files[page].open()
	if err != nil {
		e.Failed = append(e.Failed, Failure{recipeKeeperPage, err})
		return e.done(false)
	}
	defer func() { _ = in.Close() }()
	left := maxKeeperPage
	z := html.NewTokenizer(limited{in, &left, fmt.Errorf("%w: more than %d bytes of recipes", ErrTooMuch, maxKeeperPage)})
	z.SetMaxBuf(maxKeeperToken)

	known := false
	var r *keeperReading // the recipe that is read
	finish := func() error {
		if r == nil {
			return nil
		}
		n := len(e.Recipes) + len(e.Failed) + 1
		if n > maxRecipes {
			return fmt.Errorf("%w: more than %d recipes", ErrTooMuch, maxRecipes)
		}
		why := r.read(pictures)
		// Nobody finds a number in one long page, so the log gets the title too.
		r.recipe.File = fmt.Sprintf("%s, recipe %d: %.100s", recipeKeeperPage, n, r.recipe.Title)
		return e.keep(&r.reading, why)
	}
	for err == nil {
		kind := z.Next()
		if kind == html.ErrorToken {
			err = z.Err()
			break
		}
		t := tokenOf(z, kind)
		if kind == html.StartTagToken && t.name == "div" && t.hasClass("recipe-details") {
			if err = finish(); err == nil {
				err = ctx.Err()
			}
			r = &keeperReading{reading: newReading(object{}, "")}
		}
		if r != nil {
			r.token(t)
			known = known || r.hasLines
		}
	}
	if errors.Is(err, io.EOF) {
		err = finish()
	}
	switch {
	case err == nil:
		return e.done(known)
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case !known:
		e.Failed = append(e.Failed, Failure{recipeKeeperPage, err})
		return e.done(false)
	case errors.Is(err, html.ErrBufferExceeded):
		return nil, fmt.Errorf("%w: a tag or text of more than %d bytes", ErrTooMuch, maxKeeperToken)
	case errors.Is(err, ErrTooMuch):
		return nil, err
	}
	return nil, fmt.Errorf("%w: %s: %w", ErrUnknown, recipeKeeperPage, err)
}

// ---- The page ----

// token is what matters of a tag or a text.
type token struct {
	kind                                      html.TokenType
	size                                      int // in the page
	text                                      string
	name, class, itemprop, content, src, href string
}

func (t *token) hasClass(name string) bool { return slices.Contains(strings.Fields(t.class), name) }

func tokenOf(z *html.Tokenizer, kind html.TokenType) token {
	t := token{kind: kind, size: len(z.Raw())}
	switch kind {
	case html.TextToken:
		t.text = string(z.Text())
	case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
		name, more := z.TagName()
		t.name = string(name)
		// An open <textarea> would take all that follows as its text.
		z.NextIsNotRawText()
		for more {
			var key, value []byte
			key, value, more = z.TagAttr()
			switch string(key) {
			case "class":
				t.class = string(value)
			case "itemprop":
				t.itemprop = string(value)
			case "content":
				t.content = string(value)
			case "src":
				t.src = string(value)
			case "href":
				t.href = string(value)
			}
		}
	}
	return t
}

// keeperBlocks are the tags around a line. Only p was seen in real files.
var keeperBlocks = strings.Fields("p div li tr td th h1 h2 h3 h4 h5 h6")

// keeperReading is one recipe. Its object has the values by their itemprop, never by
// the labels that people see, because those are translated.
type keeperReading struct {
	reading
	size               int
	hasLines, hasSteps bool
	lines, steps, note []textLine
	square             string // the picture that the page shows first, cut
	link               string // of the source

	// The element that is read, if its value is its text.
	itemprop, tag string
	open          int    // how many tags of this name are open in it
	hidden        string // the script or style that is read
	all           []textLine
	line          strings.Builder
	bold          int  // how many tags make it bold
	thick, thin   bool // the line has bold text, and other text
}

func (k *keeperReading) token(t token) {
	if k.size += t.size; k.size > maxKeeperRecipe {
		if k.object != nil {
			_ = k.title() // for the log
		}
		k.lines, k.steps, k.note, k.all, k.itemprop, k.object = nil, nil, nil, nil, "", nil
		k.line.Reset()
		return
	}
	isBlock := slices.Contains(keeperBlocks, t.name)
	isBold := t.name == "b" || t.name == "strong"
	switch t.kind {
	case html.TextToken:
		if k.itemprop == "" || k.hidden != "" {
			return
		}
		k.line.WriteString(t.text)
		if strings.TrimSpace(t.text) != "" {
			k.thick, k.thin = k.thick || k.bold > 0, k.thin || k.bold == 0
		}
	case html.StartTagToken, html.SelfClosingTagToken:
		if t.name == "script" || t.name == "style" {
			k.hidden = t.name
		}
		if t.name == "img" && k.square == "" && t.hasClass("recipe-photo") {
			k.square = t.src
		}
		if t.itemprop != "" {
			k.begin(t)
			return
		}
		switch {
		case k.itemprop == "":
			return
		case isBlock:
			k.endLine()
			k.bold = 0 // one that was left open
		case t.name == "br":
			k.endLine()
		case isBold:
			k.bold++
		case t.name == "a" && k.itemprop == "recipeSource" && k.link == "":
			k.link = t.href
		}
		if t.name == k.tag {
			k.open++
		}
	case html.EndTagToken:
		if t.name == k.hidden {
			k.hidden = ""
		}
		if k.itemprop == "" {
			return
		}
		if t.name == k.tag {
			if k.open--; k.open == 0 {
				k.end()
				return
			}
		}
		switch {
		case isBlock:
			k.endLine()
			k.bold = 0
		case isBold:
			k.bold = max(0, k.bold-1)
		}
	}
}

// begin starts a value. One that is still open ends, because none is inside another.
func (k *keeperReading) begin(t token) {
	k.end()
	k.hasLines = k.hasLines || t.itemprop == "recipeIngredients"
	k.hasSteps = k.hasSteps || t.itemprop == "recipeDirections"
	k.itemprop, k.tag, k.open = t.itemprop, t.name, 1
	switch t.name {
	case "meta":
		k.line.WriteString(t.content)
		k.end()
	case "img":
		k.line.WriteString(t.src)
		k.end()
	}
}

func (k *keeperReading) endLine() {
	// A break in the page is a space, but not the one that people typed.
	text := strings.Join(strings.FieldsFunc(k.line.String(), func(r rune) bool {
		return unicode.IsSpace(r) && r != '\u2028' && r != '\u2029'
	}), " ")
	if text != "" {
		k.all = append(k.all, textLine{text, k.thick && !k.thin})
	}
	k.line.Reset()
	k.thick, k.thin = false, false
}

// end keeps the value that was read.
func (k *keeperReading) end() {
	if k.itemprop == "" {
		return
	}
	k.endLine()
	switch k.itemprop {
	case "recipeIngredients":
		k.lines = append(k.lines, k.all...)
	case "recipeDirections":
		k.steps = append(k.steps, k.all...)
	case "recipeNotes":
		k.note = append(k.note, k.all...)
	default:
		var parts []string
		for _, l := range k.all {
			parts = append(parts, l.text)
		}
		value := oneLine(strings.Join(parts, " "))
		if slices.Contains(keeperLabels, k.itemprop) {
			list, _ := k.object[k.itemprop].([]any)
			k.object[k.itemprop] = append(list, value)
		} else if k.empty(k.itemprop) {
			k.object[k.itemprop] = value
		}
	}
	k.itemprop, k.all, k.bold = "", nil, 0
}

// ---- The fields ----

var (
	keeperLabels = []string{"recipeCourse", "recipeCategory", "recipeCollection"}
	// keeperFields are all other fields that are read, or left out on purpose.
	keeperFields = strings.Fields("name recipeSource recipeYield prepTime cookTime recipeRating recipeNutCalories recipeId recipeShareId recipeIsFavourite")
	keeperPhoto  = regexp.MustCompile(`^photo\d+$`)
	// The page has numbers only. These are the units that the app shows.
	keeperNutrition = []struct{ field, name, unit string }{
		{"recipeNutServingSize", "serving size", ""},
		{"recipeNutProtein", "protein", " g"},
		{"recipeNutTotalFat", "fat", " g"},
		{"recipeNutSaturatedFat", "saturated fat", " g"},
		{"recipeNutTotalCarbohydrate", "carbohydrate", " g"},
		{"recipeNutSugars", "sugar", " g"},
		{"recipeNutDietaryFiber", "fiber", " g"},
		{"recipeNutCholesterol", "cholesterol", " mg"},
		{"recipeNutSodium", "sodium", " mg"},
	}
)

func (k *keeperReading) read(pictures map[string]entry) error {
	if k.size > maxKeeperRecipe {
		return errTooLarge
	}
	k.end()
	if err := k.title(); err != nil {
		return err
	}
	if !k.hasLines || !k.hasSteps {
		return errors.New("no ingredients or no directions")
	}
	r := k.recipe
	r.Sections, r.Steps = sectionsOf(k.lines), stepsOf(k.steps)
	var notes []string
	for _, l := range k.note {
		notes = append(notes, l.text)
	}
	r.Notes = strings.Join(notes, "\n")
	k.yield("recipeYield")
	r.Prep = k.time("prepTime", PrepTime)
	r.Cook = k.time("cookTime", CookTime)
	k.rating("recipeRating")
	seen := map[string]bool{}
	for _, field := range keeperLabels {
		for _, name := range k.names(field, Labels) {
			if !seen[name] {
				seen[name] = true
				r.Labels = append(r.Labels, name)
			}
		}
	}
	k.source()
	k.nutrition()
	if src := k.text(k.object, "photo0", ""); src != "" || k.square != "" {
		if src == "" {
			src = k.square
		}
		if p, ok := pictures[src]; ok {
			r.Picture = p.open
		} else {
			k.lost["photo0"] = true
		}
	}
	k.unknown(func(field string) bool {
		return slices.Contains(keeperLabels, field) || slices.Contains(keeperFields, field) || keeperPhoto.MatchString(field) ||
			slices.ContainsFunc(keeperNutrition, func(n struct{ field, name, unit string }) bool { return n.field == field })
	})
	return nil
}

func (k *keeperReading) time(field string, kind Kind) int {
	text := k.text(k.object, field, kind)
	if text == "" {
		return 0
	}
	n, known := minutes(text)
	out := k.timeOf(field, n, known)
	if out == 0 && (!known || n > 0) {
		k.fact(kind, text)
	}
	return out
}

// source prefers the address of a link. Its text can be another one, or a name.
func (k *keeperReading) source() {
	text := k.text(k.object, "recipeSource", Source)
	k.recipe.Source = text
	if link := strings.TrimSpace(k.link); webLink.MatchString(link) {
		k.recipe.Source = link
		if text != link {
			k.fact(Source, text)
		}
	}
}

var webLink = regexp.MustCompile(`^(?i)https?://`)

func (k *keeperReading) nutrition() {
	calories := k.text(k.object, "recipeNutCalories", Nutrition)
	if _, ok := number(calories); ok {
		calories += " kcal"
	}
	k.recipe.Calories = calories
	var all []string
	for _, n := range keeperNutrition {
		text := k.text(k.object, n.field, Nutrition)
		if text == "" {
			continue
		}
		if _, ok := number(text); ok {
			text += n.unit
		}
		all = append(all, n.name+" "+text)
	}
	k.fact(Nutrition, strings.Join(all, ", "))
}
