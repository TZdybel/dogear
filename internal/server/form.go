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
	"github.com/TZdybel/dogear/internal/settings"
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
		page:        s.page(r, "add", t.T("form_new")),
		Action:      "/recipes",
		Cancel:      "/add",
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
		p.PageTitle, p.Tab = t.T("form_edit"), "recipes"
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
	lines, view := s.lines(recipe.Language), ingredient.View{Factor: 1, Imperial: s.set.Units == settings.Imperial}
	for i, sec := range recipe.Sections {
		if i > 0 || sec.Name != "" {
			p.Ingredients = append(p.Ingredients, rowView{Kind: "section", Text: sec.Name})
		}
		for _, ing := range sec.Ingredients {
			row := rowView{Kind: "ingredient", Text: lines.String(lines.Show(ing.Parts, view))}
			if ing.ID != 0 {
				row.ID, row.Mark, row.Quote = strconv.FormatInt(ing.ID, 10), amountMark(ing.Source), ing.Quote
			}
			p.count(row)
			p.Ingredients = append(p.Ingredients, row)
		}
	}
	for _, step := range recipe.Steps {
		row := rowView{Text: s.heat(recipe.Language, step.Text)}
		if step.ID != 0 {
			row.ID, row.Mark = strconv.FormatInt(step.ID, 10), stepMark(step)
		}
		p.count(row)
		p.StepRows = append(p.StepRows, row)
	}
	return p
}

// count counts the marks that the form shows, to explain them.
func (p *formPage) count(row rowView) {
	switch row.Mark {
	case markGuessed:
		p.Guesses++
	case markVideo:
		p.Heard++
	}
}

// Checked reports whether nothing is left to look at in a draft.
func (p formPage) Checked() bool { return p.Whole && p.Guesses == 0 && p.Heard == 0 }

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
	p.Agreed = typed(p.Ingredients, ingredientRows(r.PostForm), r.PostForm["agreed"])
	p.AgreedSteps = typed(p.StepRows, stepRows(r.PostForm), r.PostForm["agreed_step"])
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
	// What a form says about its language decides if the lines don't.
	language, outdated := f.Get("language"), false
	if current != nil { // what the form does not show
		recipe.Author, recipe.Original, recipe.Calories = current.Author, current.Original, current.Calories
		if current.Language != "" {
			language = current.Language
		}
		outdated = f.Get("revision") != strconv.FormatInt(current.Revision, 10)
	}
	recipe.Steps = readSteps(stepRows(f), s.storedSteps(current, outdated), f["agreed_step"])
	rows, stored := ingredientRows(f), s.storedIngredients(current, outdated)
	same := stored.unchanged(rows)
	recipe.Language = s.languageOf(rows, same, language, current != nil && current.Language != "")
	recipe.Sections = s.readIngredients(rows, same, stored, recipe.Language, f["agreed"])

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

// languageOf is the language of a recipe's lines. A stored recipe keeps its own as
// long as one of its lines is still there, whatever is added. same is what
// unchanged says about the rows.
func (s *server) languageOf(rows []formRow, same []int, preferred string, stored bool) string {
	kept, changed := false, false
	var texts []string
	for n, row := range rows {
		texts = append(texts, row.text)
		if row.kind == "section" {
			continue
		}
		kept, changed = kept || same[n] >= 0, changed || same[n] < 0
		if !stored {
			continue
		}
		for _, code := range slices.Sorted(maps.Keys(s.ingredients)) {
			if text, ok := s.ingredients[code].CupLine(row.text); ok {
				texts[n] = text
				break
			}
		}
	}
	if stored && (kept || !changed) {
		return preferred
	}
	return s.recipeLanguage(texts, preferred)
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

	data, page, err := readUpload(http.MaxBytesReader(w, r.Body, maxUpload), r)
	var name string
	if err == nil {
		save := s.Pictures.Save
		if page {
			save = s.Pictures.SavePage
		}
		name, err = save(data)
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig), errors.Is(err, picture.ErrTooLarge):
		http.Error(w, s.tr().T("error_picture_size"), http.StatusRequestEntityTooLarge)
		return
	case errors.Is(err, picture.ErrFormat):
		s.Logger.Info("rejected a picture", "bytes", len(data), "looks_like", http.DetectContentType(data), "err", err)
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
	if err := json.NewEncoder(w).Encode(map[string]string{"name": name, "url": cover(name), "small": smallCover(name)}); err != nil {
		s.Logger.Error("answering upload", "err", err)
	}
}

var errNoFile = errors.New("no picture in the request")

// readUpload reads the part called "picture" into memory, without writing
// anything to disk. Called "page", it is a photo of a recipe's text.
func readUpload(body io.ReadCloser, r *http.Request) (data []byte, page bool, err error) {
	r.Body = body
	parts, err := r.MultipartReader()
	if err != nil {
		return nil, false, errNoFile
	}
	for {
		part, err := parts.NextPart()
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, false, err
		}
		if err != nil {
			return nil, false, errNoFile
		}
		if page = part.FormName() == "page"; !page && part.FormName() != "picture" {
			continue
		}
		data, err := io.ReadAll(part)
		if err != nil && !errors.As(err, &tooBig) {
			return nil, page, errNoFile // the phone went away
		}
		return data, page, err
	}
}
