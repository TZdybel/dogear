package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/otherapps"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/share"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/textfold"
)

const (
	// loadTime limits reading and storing recipes from another app. The browser
	// and a proxy wait an hour.
	loadTime = 50 * time.Minute
	// maxOriginal limits the original text of a loaded recipe, in characters. It
	// is never cut.
	maxOriginal = 100_000
	// maxForm limits what the form of a loaded recipe sends, in bytes. The rest of
	// maxBody is for the other fields. A longer recipe could never be changed.
	maxForm = 60_000
	// rowRoom is what the form sends with each line besides its text.
	rowRoom = 60
	// maxNamed limits how many unreadable recipes the log names.
	maxNamed = 20
)

// loadRecipes adds the recipes from another app that are not here yet, or none of
// them if anything goes wrong.
func (s *server) loadRecipes(ctx context.Context, e *otherapps.Export) (done loaded, err error) {
	done.app = e.App
	unread := func(file string, why error) {
		if done.unread++; done.unread <= maxNamed {
			s.Logger.Warn("a recipe from another app cannot be read", "file", cleanText(file, 100), "err", why)
		}
	}
	for _, f := range e.Failed {
		unread(f.File, f.Err)
	}
	for _, field := range slices.Sorted(maps.Keys(e.Lost)) {
		s.Logger.Info("left out what cannot be read", "field", field, "recipes", e.Lost[field])
	}

	var found []*otherapps.Recipe
	var recipes []store.Recipe
	for i := range e.Recipes {
		r := &e.Recipes[i]
		tidy(r)
		if r.Title == "" {
			unread(r.File, errors.New("no name"))
			continue
		}
		_, link := share.FindURL(r.Source)
		link = address(share.Clean(link))
		if r.FromDogear && webAddress(r.Source) {
			link = r.Source // as someone typed it
		}
		found = append(found, r)
		recipes = append(recipes, store.Recipe{Title: cleanLine(r.Title, 200), SourceURL: link})
	}
	// First without the pictures, to store only those that are needed.
	known, err := s.Store.KnownRecipes(ctx, recipes)
	if err != nil {
		return done, err
	}
	var add []store.Recipe
	var pictures []func() (io.ReadCloser, error)
	for i, r := range found {
		if known[i] {
			done.known++
			continue
		}
		if err := ctx.Err(); err != nil {
			return done, err
		}
		if err := s.fill(&recipes[i], r); err != nil {
			unread(r.File, err)
			recipes[i], *r = store.Recipe{}, otherapps.Recipe{}
			continue
		}
		add, pictures = append(add, recipes[i]), append(pictures, r.Picture)
		*r = otherapps.Recipe{} // what is left of it would only take memory
	}
	if len(add) == 0 && done.known == 0 {
		return done, fmt.Errorf("%w: not one recipe can be read", errCopyFile)
	}
	for i, open := range pictures {
		if err := ctx.Err(); err != nil {
			return done, err
		}
		if open == nil {
			continue
		}
		if err := s.Videos.Room(0); err != nil {
			return done, err
		}
		if add[i].Cover, err = s.loadPicture(open); err != nil {
			return done, err
		}
		if add[i].Cover == "" {
			done.broken++
		}
	}
	// This takes seconds, so it doesn't stop halfway.
	done.recipes, err = s.Store.AddRecipes(context.WithoutCancel(ctx), add, s.Now())
	done.known += len(add) - done.recipes // came here in the meantime
	return done, err
}

// loadPicture stores a picture like an upload: decoded and written anew. The name
// is "" if it can't be read.
func (s *server) loadPicture(open func() (io.ReadCloser, error)) (string, error) {
	in, err := open()
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(in, maxUpload+1))
		_ = in.Close()
	}
	if err != nil {
		s.Logger.Warn("a picture from another app is damaged", "err", err)
		return "", nil
	}
	err = picture.ErrTooLarge
	var name string
	if len(data) <= maxUpload {
		name, err = s.Pictures.Save(data)
	}
	if errors.Is(err, picture.ErrFormat) || errors.Is(err, picture.ErrTooLarge) {
		s.Logger.Warn("a picture from another app cannot be read", "err", err)
		return "", nil
	}
	return name, err
}

// tidy takes out of all texts what can't be seen, and lines and steps that are
// empty then.
func tidy(r *otherapps.Recipe) {
	line := plainLine
	r.Title, r.Description, r.Source, r.Notes, r.Calories = line(r.Title), plainText(r.Description), line(r.Source), plainText(r.Notes), line(r.Calories)
	for i, label := range r.Labels {
		r.Labels[i] = line(label)
	}
	for i := range r.Facts {
		r.Facts[i].Text = plainText(r.Facts[i].Text)
	}
	var steps []otherapps.Step
	numbers := make([]int, len(r.Steps)) // what is left of the steps, from 1
	for i, step := range r.Steps {
		if step = (otherapps.Step{Title: line(step.Title), Text: plainText(step.Text)}); step != (otherapps.Step{}) {
			steps = append(steps, step)
			numbers[i] = len(steps)
		}
	}
	r.Steps = steps
	var sections []otherapps.Section
	for _, sec := range r.Sections {
		out := otherapps.Section{Name: line(sec.Name)}
		if out.Name == "" && sec.Step > 0 && sec.Step <= len(numbers) {
			out.Step = numbers[sec.Step-1]
		}
		for _, l := range sec.Lines {
			if l.Text = line(l.Text); l.Text != "" {
				out.Lines = append(out.Lines, l)
			}
		}
		if last := len(sections) - 1; out.Name == "" && out.Step == 0 && last >= 0 {
			// The form shows no section without a name below another one.
			sections[last].Lines = append(sections[last].Lines, out.Lines...)
			continue
		}
		if out.Name != "" || out.Lines != nil {
			sections = append(sections, out)
		}
	}
	r.Sections = sections
}

// sectionName is the name of a section as people see it. numbers has the number that
// each step got on the page if long ones were divided, or is nil if none was.
func (s *server) sectionName(sec *otherapps.Section, numbers []int) string {
	n := sec.Step
	if n == 0 {
		return sec.Name
	}
	if numbers != nil {
		n = numbers[n-1]
	}
	return s.tr().T("step") + " " + strconv.Itoa(n)
}

func plainLine(s string) string { return strings.Join(strings.Fields(plainText(s)), " ") }

// plainText leaves out control characters and invisible ones, but keeps line
// breaks.
func plainText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s))
}

// fill turns a recipe that tidy has seen into one of Dogear. Its title and link are
// there already. The lines are read like typed ones.
func (s *server) fill(out *store.Recipe, r *otherapps.Recipe) error {
	out.CreatedAt = r.Created
	servings, prep, cook := r.Servings, r.Prep, r.Cook
	out.Servings, out.PrepMinutes, out.CookMinutes = within(&servings, 1, 999), within(&prep, 1, 9999), within(&cook, 1, 9999)
	if r.Stars > 0 && r.Stars <= 5 {
		rating := max(1, int(math.Floor(2*r.Stars+0.5)))
		out.Rating = &rating
	}
	out.Categories = categoriesOf(r.Labels)
	out.Notes = cleanText(r.Notes, maxNotes)
	out.Calories = cleanLine(r.Calories, 200)
	out.Original = s.originalOf(r, out)
	if n := utf8.RuneCountInString(out.Original); n > maxOriginal {
		return fmt.Errorf("too long: %d characters", n)
	}

	var lines []string
	for _, sec := range r.Sections {
		for _, line := range sec.Lines {
			lines = append(lines, line.Text)
		}
	}
	language := s.languageCode(r.Language)
	asWritten := r.FromDogear && language == "" // "1,500 g" could be read wrong
	if out.Language = language; !r.FromDogear || asWritten {
		out.Language = s.recipeLanguage(lines, language)
	}
	var numbers []int
	for _, step := range r.Steps {
		numbers = append(numbers, len(out.Steps)+1)
		for _, text := range splitStep(trimText(step.Title + "\n" + step.Text)) {
			out.Steps = append(out.Steps, store.Step{Text: text})
		}
	}
	for _, sec := range r.Sections {
		section := store.Section{Name: cleanLine(s.sectionName(&sec, numbers), ingredient.MaxLine)}
		for _, line := range sec.Lines {
			p := readLine(s.lines(out.Language), line.Text)
			if (line.AsWritten || asWritten) && p.Amount != nil {
				p = ingredient.Parts{Name: p.Original, Original: p.Original}
			}
			section.Ingredients = append(section.Ingredients, store.Ingredient{Parts: p})
		}
		out.Sections = append(out.Sections, section)
	}
	if n := s.formSize(out); n > maxForm {
		return fmt.Errorf("too long for the form: %d bytes", n)
	}
	return nil
}

// readLine reads an ingredient from a file. The export for other apps does the same
// to find out what would come back.
func readLine(l *ingredient.Language, text string) ingredient.Parts {
	return l.Parse(cleanLine(text, ingredient.MaxLine))
}

// languageCode finds the recipe language for a code such as "en-US", or "".
func (s *server) languageCode(tag string) string {
	tag = strings.ToLower(tag)
	short, _, _ := strings.Cut(tag, "-")
	for _, code := range []string{tag, short} {
		if s.ingredients[code] != nil {
			return code
		}
	}
	return ""
}

// splitStep divides a text that is too long for one step, where a line or at least
// a word ends.
func splitStep(text string) (parts []string) {
	left := []rune(text)
	for len(left) > maxStep {
		at := maxStep
		for _, end := range []rune{'\n', ' '} {
			// The first character after a full step can be the break too.
			if last := lastIndex(left[:maxStep+1], end); last > 0 {
				at = last
				break
			}
		}
		parts = append(parts, strings.TrimSpace(string(left[:at])))
		left = []rune(strings.TrimSpace(string(left[at:])))
	}
	return append(parts, string(left))
}

func lastIndex(text []rune, r rune) int {
	for i, c := range slices.Backward(text) {
		if c == r {
			return i
		}
	}
	return -1
}

// formSize is about how many bytes the form sends for a recipe. Lines count as
// long as any unit of the settings makes them.
func (s *server) formSize(r *store.Recipe) int {
	size := func(text string) int { return len(url.QueryEscape(strings.ReplaceAll(text, "\n", "\r\n"))) }
	n := size(r.Title) + size(r.SourceURL)
	for _, sec := range r.Sections {
		n += rowRoom + size(sec.Name)
		for _, i := range sec.Ingredients {
			longest := 0
			for _, text := range s.lines(r.Language).Wordings(i.Parts) {
				longest = max(longest, size(text))
			}
			n += rowRoom + longest
		}
	}
	for _, step := range r.Steps {
		n += rowRoom + size(step.Text)
	}
	return n
}

// The names of categories in other apps, in English and Polish.
var categoryNames = func() map[string]string {
	out := map[string]string{}
	for code, names := range map[string][]string{
		"breakfast": {"breakfast", "breakfasts", "śniadanie", "śniadania"},
		"lunch":     {"lunch", "lunches"},
		"dinner": {
			"dinner", "dinners", "main", "mains", "main dish", "main dishes", "main course", "main courses",
			"obiad", "obiady", "danie główne", "dania główne",
		},
		"soup":    {"soup", "soups", "zupa", "zupy"},
		"salad":   {"salad", "salads", "sałatka", "sałatki"},
		"snack":   {"snack", "snacks", "przekąska", "przekąski"},
		"dessert": {"dessert", "desserts", "deser", "desery"},
		"baking":  {"baking", "baked goods", "wypiek", "wypieki"},
		"drinks":  {"drink", "drinks", "beverage", "beverages", "napój", "napoje"},
	} {
		for _, name := range names {
			out[textfold.Fold(name)] = code
		}
	}
	return out
}()

// categoriesOf finds the categories that another app's labels name.
func categoriesOf(labels []string) (out []string) {
	named := map[string]bool{}
	for _, label := range labels {
		named[categoryNames[textfold.Fold(label)]] = true
	}
	for _, code := range store.Categories {
		if named[code] {
			out = append(out, code)
		}
	}
	return out
}

// The labels of facts in the original text, in the order in which they are there.
var factLabels = []struct {
	kind  otherapps.Kind
	label string
}{
	{otherapps.Servings, "servings"},
	{otherapps.Yield, "original_yield"},
	{otherapps.PrepTime, "prep_time"},
	{otherapps.CookTime, "cook_time"},
	{otherapps.TotalTime, "original_total_time"},
	{otherapps.Source, "original_source"},
	{otherapps.Labels, "original_labels"},
	{otherapps.Rating, "filter_rating"},
	{otherapps.Difficulty, "original_difficulty"},
	{otherapps.Tools, "original_tools"},
	{otherapps.Nutrition, "original_nutrition"},
	{otherapps.Substitutes, "original_substitutes"},
	{otherapps.Comments, "original_comments"},
	{otherapps.Notes, "notes"},
}

// originalOf writes down a recipe as the other app had it. out is what became of
// it: a title and notes that had to be cut there are here in full.
func (s *server) originalOf(r *otherapps.Recipe, out *store.Recipe) string {
	t := s.tr()
	var blocks []string
	if r.Title != out.Title {
		blocks = append(blocks, r.Title)
	}
	blocks = append(blocks, r.Description)
	if len(r.Sections) > 0 {
		var list strings.Builder // a recipe can have many lines
		list.WriteString(t.T("ingredients") + ":")
		for _, sec := range r.Sections {
			if name := s.sectionName(&sec, nil); name != "" {
				list.WriteString("\n" + name + ":")
			}
			for _, line := range sec.Lines {
				list.WriteString("\n- " + line.Text)
			}
		}
		blocks = append(blocks, list.String())
	}
	if len(r.Steps) > 0 {
		var list strings.Builder
		list.WriteString(t.T("steps") + ":")
		for n, step := range r.Steps {
			fmt.Fprintf(&list, "\n%d. %s", n+1, trimText(step.Title+"\n"+step.Text))
		}
		blocks = append(blocks, list.String())
	}

	facts := slices.Clone(r.Facts)
	// The link has a place of its own.
	if link, _ := share.FindURL(r.Source); out.SourceURL == "" || link != r.Source {
		facts = append(facts, otherapps.Fact{Kind: otherapps.Source, Text: r.Source})
	}
	labels := slices.DeleteFunc(slices.Clone(r.Labels), func(label string) bool { return label == "" })
	facts = append(facts, otherapps.Fact{Kind: otherapps.Labels, Text: strings.Join(labels, ", ")})
	if r.Notes != out.Notes {
		facts = append(facts, otherapps.Fact{Kind: otherapps.Notes, Text: r.Notes})
	}
	var rest []string
	for _, l := range factLabels {
		for _, f := range facts {
			if f.Kind == l.kind && f.Text != "" {
				rest = append(rest, t.T(l.label)+": "+f.Text)
			}
		}
	}
	blocks = append(blocks, strings.Join(rest, "\n"))
	return strings.Join(slices.DeleteFunc(blocks, func(b string) bool { return b == "" }), "\n\n")
}
