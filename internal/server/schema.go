package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/textfold"
)

// This export is for other apps: a ZIP as Nextcloud Cookbook has it, with a folder for
// each recipe that holds recipe.json, in the format of schema.org, and full.jpg.
// Mealie and Tandoor load such a file, and each needs some fields in a form of its own.
// Whoever changes the form tries it in both. The copy in export.go is the one that has
// everything.
type (
	schemaRecipe struct {
		Context     string          `json:"@context"`
		Type        string          `json:"@type"`
		Name        string          `json:"name"`                    // in this ZIP only once: Mealie drops equal ones without a word
		Alternate   string          `json:"alternateName,omitempty"` // the title, if Name is another
		Description string          `json:"description"`             // Tandoor needs it, also if it is empty
		Comment     []schemaComment `json:"comment,omitempty"`       // the notes once more, as RecipeSage has them
		Language    string          `json:"inLanguage"`
		Yield       int             `json:"recipeYield"` // Tandoor refuses a recipe without a number
		// Tandoor takes both times or none.
		PrepTime     string           `json:"prepTime,omitempty"`
		CookTime     string           `json:"cookTime,omitempty"`
		URL          string           `json:"url,omitempty"`
		Category     string           `json:"recipeCategory,omitempty"` // Nextcloud and Tandoor know only one
		Keywords     string           `json:"keywords,omitempty"`       // the others, with commas and no spaces
		Ingredients  []string         `json:"recipeIngredient"`         // "## Sauce" begins a section
		Instructions []schemaStep     `json:"recipeInstructions"`
		Nutrition    *schemaNutrition `json:"nutrition,omitempty"`
		Image        string           `json:"image,omitempty"` // without it, Nextcloud deletes the picture later
		Created      string           `json:"dateCreated"`
		Dogear       schemaMark       `json:"dogear"`
	}
	schemaComment struct {
		Type string `json:"@type"`
		Name string `json:"name"`
		Text string `json:"text"`
	}
	schemaStep struct {
		Type string `json:"@type"`
		Name string `json:"name"` // Tandoor needs it next to the text
		Text string `json:"text"`
	}
	schemaNutrition struct {
		Type     string `json:"@type"`
		Calories string `json:"calories"`
	}
	// schemaMark is not from schema.org. By it, Dogear knows its own file and reads
	// what the format can't say.
	schemaMark struct {
		MadeBy     string   `json:"made_by"`
		NoAmount   []string `json:"no_amount,omitempty"`   // lines in which no amount may be read
		NoServings bool     `json:"no_servings,omitempty"` // recipeYield is only there for Tandoor
	}
)

const schemaPicture = "full.jpg"

// handleExportRecipes sends all recipes outside the trash for another app.
func (s *server) handleExportRecipes(w http.ResponseWriter, r *http.Request) {
	if s.refuseCrossSite(w, r) {
		return
	}
	if !s.exporting.TryLock() {
		http.Error(w, s.tr().T("error_export_busy"), http.StatusServiceUnavailable)
		return
	}
	defer s.exporting.Unlock()
	cards, err := s.Store.ListCards(r.Context())
	if err != nil {
		s.fail(w, "exporting recipes", err)
		return
	}
	if len(cards) == 0 {
		s.notFound(w, r)
		return
	}
	slices.Reverse(cards) // the oldest first: apps that know no dates keep the order
	s.sendZIP(w, "recipes-for-other-apps-"+s.Now().In(s.zone()).Format(time.DateOnly)+".zip", func(w io.Writer) error {
		z, names := zip.NewWriter(w), newSchemaNames()
		for _, c := range cards {
			recipe, err := s.Store.GetRecipe(r.Context(), c.ID)
			if errors.Is(err, store.ErrNotFound) {
				continue // deleted a moment ago
			}
			if err != nil {
				return err
			}
			if err := s.addSchema(r.Context(), z, recipe, names); err != nil {
				return err
			}
		}
		return z.Close()
	})
	s.Logger.Info("recipes exported for another app", "recipes", len(cards))
}

// handleExportRecipe sends one recipe in the same form.
func (s *server) handleExportRecipe(w http.ResponseWriter, r *http.Request) {
	if s.refuseCrossSite(w, r) {
		return
	}
	recipe := s.getRecipe(w, r)
	if recipe == nil {
		return
	}
	_, folder := newSchemaNames().next(recipe.Title)
	s.sendZIP(w, folder+".zip", func(w io.Writer) error {
		z := zip.NewWriter(w)
		if err := s.addSchema(r.Context(), z, recipe, newSchemaNames()); err != nil {
			return err
		}
		return z.Close()
	})
	s.Logger.Info("recipe exported for another app", "id", recipe.ID)
}

// addSchema writes the folder of a recipe.
func (s *server) addSchema(ctx context.Context, z *zip.Writer, r *store.Recipe, names *schemaNames) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, folder := names.next(r.Title)
	e := s.schemaRecipe(r)
	if e.Name = name; name != r.Title {
		e.Alternate = r.Title
	}
	var cover io.ReadCloser
	if r.Cover != "" {
		var err error
		cover, err = s.Pictures.Read(r.Cover)
		switch {
		case err == nil:
			defer func() { _ = cover.Close() }()
			e.Image = schemaPicture
		case errors.Is(err, fs.ErrNotExist):
			s.Logger.Warn("a picture is missing in the export", "recipe", r.ID, "picture", picture.Large(r.Cover))
		default:
			return err
		}
	}
	var text bytes.Buffer
	j := json.NewEncoder(&text)
	j.SetEscapeHTML(false)
	j.SetIndent("", "  ")
	if err := j.Encode(e); err != nil {
		return err
	}
	create := func(file string, method uint16) (io.Writer, error) {
		h := &zip.FileHeader{Name: folder + "/" + file, Method: method, Modified: s.Now().In(s.zone())}
		h.SetMode(0o644) // without it, unzip on a Mac garbles names such as "Żurek"
		return z.CreateHeader(h)
	}
	out, err := create("recipe.json", zip.Deflate)
	if err != nil {
		return err
	}
	if _, err := out.Write(text.Bytes()); err != nil || e.Image == "" {
		return err
	}
	if out, err = create(schemaPicture, zip.Store); err != nil { // a JPEG doesn't get smaller
		return err
	}
	_, err = io.Copy(out, cover)
	return err
}

// schemaRecipe is all of a recipe but its name and picture.
func (s *server) schemaRecipe(r *store.Recipe) *schemaRecipe {
	e := &schemaRecipe{
		Context: "https://schema.org", Type: "Recipe", Description: r.Notes, Language: r.Language, Yield: 1, URL: r.SourceURL,
		Ingredients: []string{}, Instructions: []schemaStep{}, Created: r.CreatedAt.UTC().Format("2006-01-02T15:04:05.000-07:00"),
		Dogear: schemaMark{MadeBy: "Dogear " + s.Version, NoServings: r.Servings == nil},
	}
	if s.ingredients[r.Language] == nil {
		e.Language = s.newLanguage() // in which the lines are read
	}
	if r.Servings != nil {
		e.Yield = *r.Servings
	}
	if r.PrepMinutes != nil || r.CookMinutes != nil {
		e.PrepTime, e.CookTime = schemaTime(r.PrepMinutes), schemaTime(r.CookMinutes)
	}
	if r.Notes != "" {
		e.Comment = []schemaComment{{"Comment", "Author Notes", r.Notes}}
	}
	if r.Calories != "" {
		e.Nutrition = &schemaNutrition{"NutritionInformation", r.Calories}
	}
	var categories []string
	for _, c := range r.Categories {
		categories = append(categories, s.tr().T("category_"+c))
	}
	if len(categories) > 0 {
		e.Category, e.Keywords = categories[0], strings.Join(categories[1:], ",")
	}
	lines := s.lines(r.Language)
	for _, sec := range r.Sections {
		if sec.Name != "" {
			e.Ingredients = append(e.Ingredients, "## "+sec.Name)
		}
		for _, i := range sec.Ingredients {
			text, sure := schemaLine(lines, i.Parts)
			if text == "" {
				continue
			}
			if e.Ingredients = append(e.Ingredients, text); !sure && !slices.Contains(e.Dogear.NoAmount, text) {
				e.Dogear.NoAmount = append(e.Dogear.NoAmount, text)
			}
		}
	}
	for _, step := range r.Steps {
		if step.Text != "" {
			e.Instructions = append(e.Instructions, schemaStep{Type: "HowToStep", Text: step.Text})
		}
	}
	if len(e.Instructions) == 0 && len(e.Ingredients) > 0 {
		// Tandoor attaches the ingredients to the first step.
		e.Instructions = append(e.Instructions, schemaStep{Type: "HowToStep"})
	}
	return e
}

// schemaTime writes minutes as "PT1H30M".
func schemaTime(minutes *int) string {
	if minutes == nil || *minutes == 0 {
		return "PT0M"
	}
	text := "PT"
	if h := *minutes / 60; h > 0 {
		text += fmt.Sprintf("%dH", h)
	}
	if m := *minutes % 60; m > 0 {
		text += fmt.Sprintf("%dM", m)
	}
	return text
}

// schemaLine writes an ingredient as it is stored. When Dogear reads it again, it must
// get the stored amount or none, but never another one. sure is false if that takes a
// note that the line has no amount, as "7 Up".
func schemaLine(l *ingredient.Language, p ingredient.Parts) (text string, sure bool) {
	// Amounts are the same if Dogear writes them alike: 0.333 comes back as ⅓.
	readsAs := func(text string, p ingredient.Parts) bool {
		again := readLine(l, text)
		return again.Amount != nil && p.Amount != nil && again.Unit == p.Unit && l.Measure(again) == l.Measure(p)
	}
	text = plainLine(l.Typed(p))
	if readLine(l, text).Amount == nil || readsAs(text, p) {
		return text, true
	}
	// "1 cup" of version 1.3.0 had 250 ml and is a US cup now.
	shown := l.Show(p, ingredient.View{Factor: 1})
	if inGrams := plainLine(l.Typed(shown)); readsAs(inGrams, shown) {
		return inGrams, true
	}
	return text, false
}

// schemaNames gives each recipe in a ZIP a name and a folder that no other has.
type schemaNames struct {
	names, folders map[string]bool
	numbers        map[string]int // the last one for a name
}

func newSchemaNames() *schemaNames {
	return &schemaNames{map[string]bool{}, map[string]bool{}, map[string]int{}}
}

const (
	maxSchemaName   = 100 // characters. Tandoor refuses a recipe with more than 128
	maxSchemaFolder = 200 // bytes. Beyond 255, Mealie loads nothing at all
)

// next adds " (2)" to a title that is there already. The folder is named exactly like
// the recipe wherever possible, because Tandoor finds the picture only then.
func (n *schemaNames) next(title string) (name, folder string) {
	base := schemaKey(cutRunes(title, maxSchemaName))
	for number := max(1, n.numbers[base]); ; number++ {
		suffix := ""
		if number > 1 {
			suffix = fmt.Sprintf(" (%d)", number)
		}
		start := cutRunes(title, maxSchemaName-len(suffix))
		name, folder = start+suffix, folderName(start, suffix)
		// macOS and Windows take "Zupa" and "zupa" for one folder.
		key, folderKey := schemaKey(name), textfold.Fold(folder)
		if !n.names[key] && !n.folders[folderKey] {
			n.names[key], n.folders[folderKey], n.numbers[base] = true, true, number
			return name, folder
		}
	}
}

// schemaKey is the same for two names if Mealie could take them for one recipe: it
// compares only words of letters and digits. "Shepherd’s" is "shepherds" there, but
// "Shepherd's" is two words.
func schemaKey(name string) string {
	words := strings.FieldsFunc(textfold.Fold(curlyQuotes.Replace(name)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return name
	}
	return strings.Join(words, " ")
}

var curlyQuotes = strings.NewReplacer("’", "", "‘", "")

func cutRunes(s string, limit int) string { return strings.TrimSpace(cleanText(s, limit)) }

// folderName is a name for a folder on any computer. suffix is never cut.
func folderName(name, suffix string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	if strings.HasPrefix(name, ".") { // hidden on macOS and Linux
		name = "_" + name[1:]
	}
	if first, _, _ := strings.Cut(name+suffix, "."); reserved[strings.ToUpper(strings.TrimSpace(first))] {
		name = "_" + name
	}
	if limit := maxSchemaFolder - len(suffix); len(name) > limit {
		for !utf8.RuneStart(name[limit]) {
			limit--
		}
		name = strings.TrimSpace(name[:limit])
	}
	if name += suffix; strings.HasSuffix(name, ".") { // lost on Windows
		name = name[:len(name)-1] + "_"
	}
	return name
}

// reserved are names that no file or folder on Windows can have, with any ending.
var reserved = func() map[string]bool {
	out := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}
	for _, port := range []string{"COM", "LPT"} {
		for _, n := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
			out[port+n] = true
		}
	}
	return out
}()

// sendZIP sends a file while it is written.
func (s *server) sendZIP(w http.ResponseWriter, name string, write func(io.Writer) error) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(uploadTime))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	if err := write(w); err != nil {
		s.Logger.Error("exporting recipes", "err", err)
		panic(http.ErrAbortHandler) // the browser must not take half a file for a whole one
	}
}
