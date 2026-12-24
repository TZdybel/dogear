// Package otherapps reads the files that other recipe apps export. Each app has
// a reader, and all readers give recipes in one form. What Dogear makes of them,
// such as the language, amounts and links, is up to the caller.
//
// The files are untrusted, and Dogear may run on a small computer. So every
// reader keeps these rules:
//
//   - It has limits of its own for all that it unpacks: for one recipe and for the
//     whole file. It counts what really comes out, at every level of packing, and
//     not what the file says.
//   - It keeps no pictures while it reads: a recipe only has a way to open its own.
//   - It never has more than one recipe file and one picture unpacked in memory.
//     Pictures inside a recipe file don't get there while recipes are read.
//   - It hands over each recipe with Export.add as soon as it is read. That refuses
//     one that is too large, and too much in the whole file, because all recipes are
//     in memory at the same time. It counts items too: a ZIP of a few kilobytes can
//     hold a million tiny lines or tags, and each takes far more memory than its text.
//   - It stops between two recipes when the context ends, and as soon as it knows
//     that there are more than maxRecipes.
//   - It finds out itself whether the file is from its app, with the same limits. If
//     it isn't, the error is errForeign, and the next reader tries.
//   - Names in a file are only compared, and never used as a path.
//   - What makes a recipe, such as an amount or a step, is read strictly: if it
//     can't be, this recipe is one that failed. Anything else that can't be read is
//     left out and noted in Lost.
package otherapps

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// Limits for all apps.
const (
	maxEntries = 100_000
	maxRecipes = 2000
	// maxTries is how many files with the right name a reader looks into before it
	// says that they are from another app. The first ones may only be damaged.
	maxTries = 20
	// For one recipe. Its text and its form in Dogear have lower limits, so nothing
	// is refused here that could be kept there.
	maxItems = 2000 // sections, lines, steps, labels and facts
	maxText  = 500_000
	// For all recipes together: 100 items and 10 KB for each of 2,000.
	maxAllItems = 200_000
	maxAllText  = 20 << 20
)

var (
	// ErrDogear means that the file is a copy made by Dogear itself.
	ErrDogear = errors.New("a copy made by Dogear")
	// ErrUnknown means that no reader knows the file, or that not one recipe in
	// it can be read.
	ErrUnknown = errors.New("not a file of an app that is known")
	// ErrMealieBackup means that the file is a backup of a whole Mealie.
	ErrMealieBackup = errors.New("a full backup of Mealie")
	// ErrTooMuch means that the file has more in it than can be read in one go.
	ErrTooMuch = errors.New("too much in one file")

	errForeign  = errors.New("not from this app")
	errTooLarge = errors.New("too large")
)

// Names has the names of the apps, by the code in Export.
var Names = map[string]string{
	mealie: "Mealie", paprika: "Paprika", recipeKeeper: "Recipe Keeper", tandoor: "Tandoor", nextcloud: "Nextcloud Cookbook", recipeSage: "RecipeSage",
}

// Export is what a file holds.
type Export struct {
	App     string // a key of Names, or Schema
	Recipes []Recipe
	Failed  []Failure
	// Lost says in how many recipes a field had something that can't be read.
	// These recipes are among Recipes, without it.
	Lost map[string]int

	items, text int // the size of all Recipes
}

func newExport(app string) *Export { return &Export{App: app, Lost: map[string]int{}} }

// each reads recipes that have a file of their own, all with a name that only this
// app gives. fits says whether a file is what the name promises, also if the recipe
// can't be read. Without a recipe and an error, it is none and doesn't count.
func (e *Export) each(ctx context.Context, files []entry, read func(entry) (m *reading, fits bool, err error)) (*Export, error) {
	known := false
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if i == maxTries && !known {
			break
		}
		m, fits, err := read(f)
		if errors.Is(err, ErrTooMuch) {
			return nil, err
		}
		if fits && len(files) > maxRecipes {
			return nil, fmt.Errorf("%w: %d recipes", ErrTooMuch, len(files))
		}
		known = known || fits
		if m == nil {
			if err == nil {
				continue
			}
			m = &reading{recipe: &Recipe{File: f.name}}
		}
		if err := e.keep(m, err); err != nil {
			return nil, err
		}
	}
	return e.done(known)
}

// keep adds a recipe, or notes that it failed with why. The error is ErrTooMuch if
// the file has too much in it.
func (e *Export) keep(m *reading, why error) error {
	var kept bool
	var err error
	if why == nil {
		kept, err = e.add(m.recipe)
	} else {
		e.Failed = append(e.Failed, Failure{m.recipe.File, why})
	}
	if kept {
		for field := range m.lost {
			e.Lost[field]++
		}
	}
	return err
}

// done is the result of a reader. known says whether the file is from its app. If
// it isn't, the export is there only to say why.
func (e *Export) done(known bool) (*Export, error) {
	switch {
	case !known:
		return e, errForeign
	case len(e.Recipes) == 0:
		return nil, fmt.Errorf("%w: none of %d recipes can be read, %.100q: %w", ErrUnknown, len(e.Failed), e.Failed[0].File, e.Failed[0].Err)
	}
	return e, nil
}

// add keeps a recipe that was read, or notes that it failed if it is too large.
// The error is ErrTooMuch if the file has too much in it.
func (e *Export) add(r *Recipe) (kept bool, err error) {
	items, text := r.size()
	if items > maxItems || text > maxText {
		e.Failed = append(e.Failed, Failure{r.File, fmt.Errorf("too large: %d items and %d bytes of text", items, text)})
		return false, nil
	}
	e.items, e.text = e.items+items, e.text+text
	if e.items > maxAllItems || e.text > maxAllText {
		return false, fmt.Errorf("%w: more than %d items or %d bytes of text", ErrTooMuch, maxAllItems, maxAllText)
	}
	e.Recipes = append(e.Recipes, *r)
	return true, nil
}

// Failure is a recipe that can't be read.
type Failure struct {
	File string
	Err  error // what is wrong, without any text from the recipe
}

// Recipe is a recipe as the other app had it. Texts can be of any length and hold
// any characters. An empty value means that the app has none.
type Recipe struct {
	File        string // its name in the export
	Title       string // never empty
	Description string
	Source      string // a link, or something else such as the name of a book
	Created     time.Time
	Servings    int
	Prep, Cook  int      // minutes
	Stars       float64  // above 0 and up to 5
	Labels      []string // categories and tags
	Sections    []Section
	Steps       []Step
	Notes       string
	Calories    string // as the author wrote them
	Facts       []Fact
	// Picture opens the picture. It is nil if there is none.
	Picture func() (io.ReadCloser, error)
	// Language is a code such as "en-US" if the file has one. The lines can still tell
	// another one.
	Language string
	// FromDogear says that Dogear wrote the recipe for other apps. Its link and
	// language are right as they are, and the amounts depend on the language.
	FromDogear bool
}

// size counts everything that a file can have any number of, and the bytes of all
// texts.
func (r *Recipe) size() (items, text int) {
	text = len(r.Title) + len(r.Description) + len(r.Source) + len(r.Notes) + len(r.Calories)
	items = len(r.Labels) + len(r.Sections) + len(r.Steps) + len(r.Facts)
	for _, label := range r.Labels {
		text += len(label)
	}
	for _, sec := range r.Sections {
		items += len(sec.Lines)
		text += len(sec.Name)
		for _, line := range sec.Lines {
			text += len(line.Text)
		}
	}
	for _, step := range r.Steps {
		text += len(step.Title) + len(step.Text)
	}
	for _, f := range r.Facts {
		text += len(f.Text)
	}
	return items, text
}

// Section is a group of ingredients.
type Section struct {
	Name  string
	Lines []Line
	// Step says that a section without a name has the ingredients of this step, from
	// 1 in Steps. Below another section they would seem to belong to that one. The
	// caller names it "Step 3", because it knows the language and the number that the
	// step gets on the page.
	Step int
}

// Line is an ingredient as a person would type it.
type Line struct {
	Text string
	// AsWritten says that no amount may be read out of the text. The app has none
	// for "00 flour" or "7 Up", or the amount would come out wrong.
	AsWritten bool
}

// Step is one step of the method. Most have no title.
type Step struct{ Title, Text string }

// Fact is something that has no place of its own in Dogear, or that couldn't be
// read. People find it in the original text.
type Fact struct {
	Kind Kind
	Text string
}

// Kind says what a Fact is about.
type Kind string

// The kinds of facts.
const (
	Servings    Kind = "servings"
	Yield       Kind = "yield" // what comes out, such as "12 pancakes"
	PrepTime    Kind = "prep_time"
	CookTime    Kind = "cook_time"
	TotalTime   Kind = "total_time"
	Source      Kind = "source"
	Labels      Kind = "labels"
	Rating      Kind = "rating"
	Difficulty  Kind = "difficulty"
	Tools       Kind = "tools"
	Nutrition   Kind = "nutrition"
	Substitutes Kind = "substitutes"
	Comments    Kind = "comments"
	Notes       Kind = "notes"
)

// Read finds out which app a file is from and reads its recipes. Only the content
// tells the app: phones and browsers change the names of files.
func Read(ctx context.Context, file io.ReaderAt, size int64) (*Export, error) {
	z, err := zip.NewReader(file, size)
	if err != nil {
		if isJSON(file, size) {
			return firstOf(ctx, nil, func(ctx context.Context, _ []entry) (*Export, error) { return readSchemaJSON(ctx, file, size) })
		}
		if !isGzip(file) {
			return nil, fmt.Errorf("%w: %w", ErrUnknown, err)
		}
		// Paprika shares a single recipe like this.
		single := entry{paprikaEnding, func() (io.ReadCloser, error) { return io.NopCloser(io.NewSectionReader(file, 0, size)), nil }}
		return firstOf(ctx, []entry{single}, readPaprika)
	}
	for _, f := range z.File {
		if f.Name == "dogear.json" {
			return nil, ErrDogear
		}
	}
	files := entries(z)
	if mealieBackup(files) {
		return nil, ErrMealieBackup
	}
	if len(z.File) > maxEntries {
		return nil, fmt.Errorf("%w: %d files", ErrTooMuch, len(z.File))
	}
	// Mealie is first: its export can have files of the others as attachments.
	return firstOf(ctx, files, readMealie, readPaprika, readRecipeKeeper, readTandoor, readSchemaZIP)
}

func isGzip(file io.ReaderAt) bool {
	var head [2]byte
	n, _ := file.ReadAt(head[:], 0)
	return n == 2 && head == [2]byte{0x1f, 0x8b}
}

// firstOf returns what the first reader makes of the files that knows them.
func firstOf(ctx context.Context, files []entry, readers ...func(context.Context, []entry) (*Export, error)) (*Export, error) {
	why, found := ErrUnknown, false
	for _, read := range readers {
		e, err := read(ctx, files)
		if !errors.Is(err, errForeign) {
			return e, err
		}
		// The first file whose name did fit says most.
		if len(e.Failed) > 0 && !found {
			found = true
			why = fmt.Errorf("%w: %.100q: %w", ErrUnknown, e.Failed[0].File, e.Failed[0].Err)
		}
	}
	return nil, why
}

// entry is a file in a ZIP. Its name has only forward slashes.
type entry struct {
	name string
	open func() (io.ReadCloser, error)
}

// entries lists the files in a ZIP without folders and what macOS adds. Of two
// with the same name, the first one counts, but not for Paprika: there it is the
// title, and two recipes can have the same.
func entries(z *zip.Reader) []entry {
	var out []entry
	seen := map[string]bool{}
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasSuffix(name, "/") || seen[name] && !isPaprika(name) || junk(name) {
			continue
		}
		seen[name] = true
		out = append(out, entry{name, f.Open})
	}
	return out
}

func junk(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if part == "__MACOSX" || part == ".DS_Store" || strings.HasPrefix(part, "._") {
			return true
		}
	}
	return false
}

// unpack reads a whole file from a ZIP, up to limit bytes. tooLarge is set if
// there is more.
func (e entry) unpack(limit int64) (data []byte, tooLarge bool, err error) {
	in, err := e.open()
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = in.Close() }()
	data, err = io.ReadAll(io.LimitReader(in, limit+1))
	return data, int64(len(data)) > limit, err
}

// limited reads from in until more than left bytes came out of it, and ends with
// the error over then.
type limited struct {
	in   io.Reader
	left *int64
	over error
}

func (l limited) Read(p []byte) (int, error) {
	n, err := l.in.Read(p)
	if *l.left -= int64(n); *l.left < 0 {
		return n, l.over
	}
	return n, err
}

// folder splits a name into the folder, with its slash, and the file.
func (e entry) folder() (dir, file string) { return path.Split(e.name) }
