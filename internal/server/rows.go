package server

import (
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

// maxStep is how many characters a step can have.
const maxStep = 3000

// formRow is a line of the form as it was sent, but without the spaces around it.
type formRow struct{ kind, id, text string }

// ingredientRows returns the ingredients and the names of sections, in order. An
// emptied line is a removed line.
func ingredientRows(f url.Values) (rows []formRow) {
	kinds, ids, texts := f["row_kind"], f["row_id"], f["row_text"]
	for n := range min(len(kinds), len(ids), len(texts)) {
		if text := strings.Join(strings.Fields(texts[n]), " "); text != "" {
			rows = append(rows, formRow{kinds[n], ids[n], text})
		}
	}
	return rows
}

func stepRows(f url.Values) (rows []formRow) {
	ids := f["step_id"]
	for n, text := range f["step"] {
		if text = trimText(text); text != "" {
			row := formRow{text: text}
			if n < len(ids) {
				row.id = ids[n]
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// storedLines are the ingredients or the steps of the recipe that a form is
// about, by all the texts that the form can have for them.
type storedLines[T any] struct {
	lines []T
	ids   []string
	texts [][]string
	// outdated is set if the recipe was saved since the form was opened. Lines
	// get new numbers then, and an old number can be that of another line.
	outdated bool
}

func (s *storedLines[T]) add(line T, id int64, texts []string) {
	s.lines, s.ids, s.texts = append(s.lines, line), append(s.ids, strconv.FormatInt(id, 10)), append(s.texts, texts)
}

// unchanged finds the stored line that each row still says, or -1. Two equal
// lines are told apart by their numbers.
func (s *storedLines[T]) unchanged(rows []formRow) []int {
	out := make([]int, len(rows))
	for n, row := range rows {
		says := func(at int) bool { return !slices.Contains(out[:n], at) && slices.Contains(s.texts[at], row.text) }
		out[n] = -1
		if at := slices.Index(s.ids, row.id); at >= 0 && says(at) {
			out[n] = at
			continue
		}
		for at := range s.lines {
			if s.outdated && row.id != "" && says(at) {
				out[n] = at
				break
			}
		}
	}
	return out
}

// cut limits a changed line. It may stay as long as it was shown: the units of
// the setting can make a line longer than people can type.
func (s *storedLines[T]) cut(row formRow, limit int) string {
	if at := slices.Index(s.ids, row.id); at >= 0 {
		for _, text := range s.texts[at] {
			limit = max(limit, utf8.RuneCountInString(text))
		}
	}
	return cleanText(row.text, limit)
}

// shownIn returns the languages in which the form can show a recipe. For one
// without a folder, it depends on the language of the installation.
func (s *server) shownIn(lang string) []string {
	if s.ingredients[lang] != nil {
		return []string{lang}
	}
	return slices.Sorted(maps.Keys(s.ingredients))
}

func (s *server) storedIngredients(current *store.Recipe, outdated bool) *storedLines[store.Ingredient] {
	out := &storedLines[store.Ingredient]{outdated: outdated}
	if current == nil {
		return out
	}
	for _, sec := range current.Sections {
		for _, i := range sec.Ingredients {
			var texts []string
			for _, lang := range s.shownIn(current.Language) {
				texts = append(texts, s.lines(lang).Wordings(i.Parts)...)
			}
			out.add(i, i.ID, texts)
		}
	}
	return out
}

func (s *server) storedSteps(current *store.Recipe, outdated bool) *storedLines[store.Step] {
	out := &storedLines[store.Step]{outdated: outdated}
	if current == nil {
		return out
	}
	for _, step := range current.Steps {
		texts := []string{trimText(step.Text)} // as version 1.3.0 showed it
		for _, lang := range s.shownIn(current.Language) {
			r := s.temperatures[lang]
			texts = append(texts, trimText(r.Celsius(step.Text)), trimText(r.Fahrenheit(step.Text)))
		}
		out.add(step, step.ID, texts)
	}
	return out
}

// readIngredients reads the lines in order: section names, and the ingredients
// below them. same is what unchanged says about the rows.
func (s *server) readIngredients(rows []formRow, same []int, stored *storedLines[store.Ingredient], lang string, agreed []string) []store.Section {
	var out []store.Section
	for n, row := range rows {
		if row.kind == "section" {
			out = append(out, store.Section{Name: cleanText(row.text, ingredient.MaxLine)})
			continue
		}
		if len(out) == 0 {
			out = append(out, store.Section{})
		}
		var ing store.Ingredient
		if at := same[n]; at >= 0 {
			// Exactly what is stored, whatever the units on the screen were.
			ing = stored.lines[at]
			if ing.Source.Unchecked() && slices.Contains(agreed, row.id) {
				ing.Source = store.Confirmed
			}
		} else {
			ing = s.changedLine(row, stored, lang)
		}
		last := &out[len(out)-1]
		last.Ingredients = append(last.Ingredients, ing)
	}
	return out
}

// changedLine reads a line that was typed or changed.
func (s *server) changedLine(row formRow, stored *storedLines[store.Ingredient], lang string) store.Ingredient {
	text := stored.cut(row, ingredient.MaxLine)
	if at := slices.Index(stored.ids, row.id); at >= 0 {
		old := stored.lines[at]
		p := s.lines(lang).Edit(text, old.Parts)
		if !stored.outdated || p.Name == old.Name && p.NameAfterAmount == old.NameAfterAmount {
			return store.Ingredient{ID: old.ID, Parts: p}
		}
	}
	return store.Ingredient{Parts: s.lines(lang).Parse(text)}
}

// readSteps reads the steps. One that was not touched keeps its mark until
// someone confirms it.
func readSteps(rows []formRow, stored *storedLines[store.Step], agreed []string) []store.Step {
	var out []store.Step
	for n, at := range stored.unchanged(rows) {
		row := rows[n]
		step := store.Step{Text: stored.cut(row, maxStep)}
		switch {
		case at >= 0:
			step = stored.lines[at]
			if slices.Contains(agreed, row.id) {
				step.Guessed, step.FromVideo = false, false
			}
		case !stored.outdated:
			if at := slices.Index(stored.ids, row.id); at >= 0 {
				step.ID = stored.lines[at].ID // the line can be changed back after an error
			}
		}
		out = append(out, step)
	}
	return out
}

// typed puts the texts of a form that was sent back into the page: nothing is
// converted while someone is still writing. agreed are the marks that were
// confirmed, and the result has them by the numbers of the page.
func typed(views []rowView, rows []formRow, agreed []string) (still []string) {
	if len(views) != len(rows) {
		return nil
	}
	for n, row := range rows {
		views[n].Text = row.text
		if id := views[n].ID; id != "" && slices.Contains(agreed, row.id) {
			still = append(still, id)
		}
	}
	return still
}
