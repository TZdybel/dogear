package server

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
)

// maxUpload limits an uploaded picture. Everything else stays at maxBody.
const maxUpload = 25 << 20

func (s *server) handleNew(w http.ResponseWriter, r *http.Request) {
	s.renderBlank(w, s.formPage(r, &store.Recipe{}))
}

// renderBlank shows a form with a few empty lines to start with.
func (s *server) renderBlank(w http.ResponseWriter, p formPage) {
	for len(p.Ingredients) < 3 {
		p.Ingredients = append(p.Ingredients, rowView{Kind: "ingredient"})
	}
	if len(p.StepRows) == 0 {
		p.StepRows = []rowView{{}}
	}
	s.render(w, http.StatusOK, "form", p)
}

func (s *server) handleEdit(w http.ResponseWriter, r *http.Request) {
	if recipe := s.getRecipe(w, r); recipe != nil {
		s.render(w, http.StatusOK, "form", s.formPage(r, recipe))
	}
}

// formPage shows a recipe in the form. A recipe without a number is new.
func (s *server) formPage(r *http.Request, recipe *store.Recipe) formPage {
	t := s.tr()
	p := formPage{
		page:        s.page(r, "", t.T("form_new")),
		Action:      "/recipes",
		Cancel:      "/",
		Revision:    recipe.Revision,
		RecipeTitle: recipe.Title,
		Cover:       recipe.Cover,
		CoverURL:    cover(recipe.Cover),
		Servings:    numberText(recipe.Servings),
		Prep:        numberText(recipe.PrepMinutes),
		Cook:        numberText(recipe.CookMinutes),
		SourceURL:   recipe.SourceURL,
		Original:    recipe.Original,
		Language:    recipe.Language,
	}
	if recipe.ID != 0 {
		p.PageTitle = t.T("form_edit")
		p.Action = recipeAddress(recipe.ID)
		p.Cancel = p.Action
	}
	for _, c := range store.Categories {
		on := slices.Contains(recipe.Categories, c)
		// Some languages have one word for two categories. A recipe that has
		// the category keeps it.
		if !on && slices.Contains(strings.Fields(t.T("categories_not_offered")), c) {
			continue
		}
		p.Categories = append(p.Categories, option{c, t.T("category_" + c), on})
	}
	for i, sec := range recipe.Sections {
		if i > 0 || sec.Name != "" {
			p.Ingredients = append(p.Ingredients, rowView{Kind: "section", Text: sec.Name})
		}
		for _, ing := range sec.Ingredients {
			row := rowView{Kind: "ingredient", Text: s.lineText(recipe.Language, ing)}
			if ing.ID != 0 {
				row.ID, row.Mark, row.Quote = strconv.FormatInt(ing.ID, 10), amountMark(ing.Source), ing.Quote
			}
			p.count(row)
			p.Ingredients = append(p.Ingredients, row)
		}
	}
	for _, step := range recipe.Steps {
		row := rowView{Text: step.Text}
		if step.ID != 0 {
			row.ID, row.Mark = strconv.FormatInt(step.ID, 10), stepMark(step)
		}
		p.count(row)
		p.StepRows = append(p.StepRows, row)
	}
	return p
}

// count notes which kinds of marks the form shows, to explain them.
func (p *formPage) count(row rowView) {
	p.Guesses = p.Guesses || row.Mark == markGuessed
	p.Heard = p.Heard || row.Mark == markVideo
}

// lineText is an ingredient as one line for the form.
func (s *server) lineText(lang string, i store.Ingredient) string {
	return strings.ReplaceAll(s.lines(lang).String(i.Parts), "\u00a0", " ")
}

func numberText(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

func (s *server) handleCreate(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	recipe, message := s.readRecipe(r.PostForm, nil)
	if message != "" {
		s.formError(w, r, recipe, message)
		return
	}
	id, err := s.Store.CreateRecipe(r.Context(), recipe, s.Now())
	if err != nil {
		s.fail(w, "saving recipe", err)
		return
	}
	s.Logger.Info("recipe saved", "id", id)
	s.wake()
	toRecipe(w, r, id, "saved")
}

func (s *server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	current := s.getRecipe(w, r)
	if current == nil {
		return
	}
	recipe, message := s.readRecipe(r.PostForm, current)
	recipe.ID = current.ID
	recipe.Revision, _ = strconv.ParseInt(r.PostForm.Get("revision"), 10, 64)
	if message != "" {
		s.formError(w, r, recipe, message)
		return
	}
	err := s.Store.UpdateRecipe(r.Context(), recipe, s.Now())
	switch {
	case errors.Is(err, store.ErrChanged):
		// Nothing is lost: the form comes back as it was sent, and saving
		// it again replaces the other version.
		recipe.Revision = current.Revision
		s.formError(w, r, recipe, "error_changed_meanwhile")
	case err != nil:
		s.failRecipe(w, r, "saving recipe", err)
	default:
		s.Logger.Info("recipe saved", "id", recipe.ID)
		s.wake()
		toRecipe(w, r, recipe.ID, "saved")
	}
}

// formError shows the form again with everything that was typed.
func (s *server) formError(w http.ResponseWriter, r *http.Request, recipe *store.Recipe, message string) {
	s.renderError(w, r, s.formPage(r, recipe), message)
}

func (s *server) renderError(w http.ResponseWriter, r *http.Request, p formPage, message string) {
	p.Error = s.tr().T(message)
	p.Agreed, p.AgreedSteps = r.PostForm["agreed"], r.PostForm["agreed_step"]
	// Show numbers as typed, also when they are the problem.
	p.Servings, p.Prep, p.Cook = r.PostForm.Get("servings"), r.PostForm.Get("prep"), r.PostForm.Get("cook")
	s.render(w, http.StatusUnprocessableEntity, "form", p)
}

// readRecipe reads the form. current is the stored recipe when editing:
// lines that were not touched keep their stored parts and marks. message
// is the translation of what is wrong, or "".
func (s *server) readRecipe(f url.Values, current *store.Recipe) (recipe *store.Recipe, message string) {
	recipe = &store.Recipe{
		Title:     cleanLine(f.Get("title"), 200),
		SourceURL: strings.TrimSpace(f.Get("source_url")),
		Cover:     f.Get("cover"),
	}
	for _, c := range store.Categories {
		if slices.Contains(f["category"], c) {
			recipe.Categories = append(recipe.Categories, c)
		}
	}
	// The language that the lines of the form are in. It is another one than
	// the recipe's if the form came back with an error and lines in another
	// language had been typed.
	shown := f.Get("language")
	if current != nil { // what the form does not show
		recipe.Author, recipe.Original, recipe.Calories = current.Author, current.Original, current.Calories
		if s.ingredients[shown] == nil {
			shown = current.Language
		}
	}
	recipe.Steps = readSteps(f, current)
	stored := s.untouched(f, shown, current)
	if current != nil && current.Language != "" && !stored.changed {
		recipe.Language = current.Language
	} else {
		recipe.Language = s.recipeLanguage(f["row_text"], shown)
	}
	recipe.Sections = s.readIngredients(f, recipe.Language, stored)

	var ok [3]bool
	recipe.Servings, ok[0] = readNumber(f.Get("servings"), 999)
	recipe.PrepMinutes, ok[1] = readNumber(f.Get("prep"), 9999)
	recipe.CookMinutes, ok[2] = readNumber(f.Get("cook"), 9999)
	switch {
	case recipe.Title == "":
		return recipe, "error_title_required"
	case ok != [3]bool{true, true, true}:
		return recipe, "error_number"
	case recipe.SourceURL != "" && !webAddress(recipe.SourceURL):
		return recipe, "error_source_url"
	case recipe.Cover == "":
		return recipe, ""
	}
	if err := s.Pictures.Prepare(recipe.Cover); err != nil {
		s.Logger.Warn("picture cannot be used", "err", err)
		recipe.Cover = ""
		return recipe, "error_cover_gone"
	}
	return recipe, ""
}

// storedLines are the ingredients of the recipe that a form is about.
type storedLines struct {
	byID    map[string]store.Ingredient
	same    map[int]bool // the rows of the form that still say what is stored
	changed bool         // a line was changed or added
}

// untouched compares the lines of a form with what is stored. They were shown
// in the recipe's language or, after an error, perhaps in the language shown.
func (s *server) untouched(f url.Values, shown string, current *store.Recipe) storedLines {
	out := storedLines{byID: map[string]store.Ingredient{}, same: map[int]bool{}}
	languages := []string{shown}
	if current != nil {
		languages = append(languages, current.Language)
		for _, sec := range current.Sections {
			for _, i := range sec.Ingredients {
				out.byID[strconv.FormatInt(i.ID, 10)] = i
			}
		}
	}
	kinds, ids, texts := f["row_kind"], f["row_id"], f["row_text"]
	for n := range min(len(kinds), len(ids), len(texts)) {
		line := cleanLine(texts[n], ingredient.MaxLine)
		if line == "" || kinds[n] == "section" {
			continue
		}
		i, known := out.byID[ids[n]]
		for _, lang := range languages {
			out.same[n] = out.same[n] || known && cleanLine(s.lineText(lang, i), ingredient.MaxLine) == line
		}
		out.changed = out.changed || !out.same[n]
	}
	return out
}

// readIngredients reads the lines in order: section names, and the
// ingredients below them.
func (s *server) readIngredients(f url.Values, lang string, stored storedLines) []store.Section {
	kinds, ids, texts := f["row_kind"], f["row_id"], f["row_text"]
	var out []store.Section
	for n := range min(len(kinds), len(ids), len(texts)) {
		line := cleanLine(texts[n], ingredient.MaxLine)
		switch {
		case line == "": // an emptied line is a removed line
		case kinds[n] == "section":
			out = append(out, store.Section{Name: line})
		default:
			if len(out) == 0 {
				out = append(out, store.Section{})
			}
			ing, known := stored.byID[ids[n]]
			switch {
			case !known:
				ing = store.Ingredient{Parts: s.lines(lang).Parse(line)}
			case !stored.same[n]:
				old := ing
				ing = store.Ingredient{ID: old.ID, Parts: s.lines(lang).Parse(line)}
				// Another amount of the same thing: its basic name is known.
				if ing.Name == "" && ing.NameAfterAmount == old.NameAfterAmount {
					ing.Name = old.Name
				}
			case ing.Source.Unchecked() && slices.Contains(f["agreed"], ids[n]):
				ing.Source = store.Confirmed
			}
			last := &out[len(out)-1]
			last.Ingredients = append(last.Ingredients, ing)
		}
	}
	return out
}

// readSteps reads the steps. One that was not touched keeps its mark until
// someone confirms it.
func readSteps(f url.Values, current *store.Recipe) []store.Step {
	marked := map[string]store.Step{}
	if current != nil {
		for _, st := range current.Steps {
			if st.Unchecked() {
				marked[strconv.FormatInt(st.ID, 10)] = st
			}
		}
	}
	var out []store.Step
	ids := f["step_id"]
	for n, text := range f["step"] {
		if text = cleanText(text, 3000); text == "" {
			continue
		}
		step := store.Step{Text: text}
		if n < len(ids) {
			if old, ok := marked[ids[n]]; ok && cleanText(old.Text, 3000) == text && !slices.Contains(f["agreed_step"], ids[n]) {
				step = old
			}
		}
		out = append(out, step)
	}
	return out
}

// recipeLanguage is the language that knows the most units in the lines. If
// it makes no difference, it is the preferred one, or that of new recipes.
func (s *server) recipeLanguage(lines []string, preferred string) string {
	best := preferred
	if s.ingredients[best] == nil {
		best = s.newLanguage()
	}
	most := s.ingredients[best].Reads(lines)
	for _, code := range slices.Sorted(maps.Keys(s.ingredients)) {
		if n := s.ingredients[code].Reads(lines); n > most {
			best, most = code, n
		}
	}
	return best
}

func cleanLine(s string, limit int) string {
	return cleanText(strings.Join(strings.Fields(s), " "), limit)
}

// readNumber reads a whole number from 1 to limit. Empty means not given.
func readNumber(s string, limit int) (*int, bool) {
	if s = strings.TrimSpace(s); s == "" {
		return nil, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > limit {
		return nil, false
	}
	return &n, true
}

func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && len(s) <= 2000 && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// handleUpload stores a picture before the recipe is saved and answers with
// its name. Pictures that no recipe ends up using are deleted later.
func (s *server) handleUpload(w http.ResponseWriter, r *http.Request) {
	// A large photo over weak Wi-Fi needs longer than a page.
	deadline := time.Now().Add(2 * time.Minute)
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline.Add(time.Minute))

	data, err := readUpload(http.MaxBytesReader(w, r.Body, maxUpload), r)
	var name string
	if err == nil {
		name, err = s.Pictures.Save(data)
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig), errors.Is(err, picture.ErrTooLarge):
		http.Error(w, s.tr().T("error_picture_size"), http.StatusRequestEntityTooLarge)
		return
	case errors.Is(err, picture.ErrFormat):
		s.Logger.Info("rejected a picture", "bytes", len(data), "looks_like", http.DetectContentType(data))
		http.Error(w, s.tr().T("error_picture_type"), http.StatusUnsupportedMediaType)
		return
	case errors.Is(err, errNoFile):
		http.Error(w, s.tr().T("cover_failed"), http.StatusBadRequest)
		return
	case err != nil:
		s.fail(w, "storing picture", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"name": name, "url": cover(name)}); err != nil {
		s.Logger.Error("answering upload", "err", err)
	}
}

var errNoFile = errors.New("no picture in the request")

// readUpload reads the part called "picture" into memory, without writing
// anything to disk.
func readUpload(body io.ReadCloser, r *http.Request) ([]byte, error) {
	r.Body = body
	parts, err := r.MultipartReader()
	if err != nil {
		return nil, errNoFile
	}
	for {
		part, err := parts.NextPart()
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, err
		}
		if err != nil {
			return nil, errNoFile
		}
		if part.FormName() != "picture" {
			continue
		}
		data, err := io.ReadAll(part)
		if err != nil && !errors.As(err, &tooBig) {
			return nil, errNoFile // the phone went away
		}
		return data, err
	}
}
