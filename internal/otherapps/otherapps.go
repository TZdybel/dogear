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
//   - It hands over each recipe with Export.add as soon as it is read. That refuses
//     one that is too large, and too much in the whole file, because all recipes are
//     in memory at the same time. It counts items too: a ZIP of a few kilobytes can
//     hold a million tiny lines or tags, and each takes far more memory than its text.
//   - It stops between two recipes when the context ends, and as soon as it knows
//     that there are more than maxRecipes.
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
)

// Names has the names of the apps, by the code in Export.
var Names = map[string]string{mealie: "Mealie"}

// Export is what a file holds.
type Export struct {
	App     string // a key of Names
	Recipes []Recipe
	Failed  []Failure
	// Lost says in how many recipes a field had something that can't be read.
	// These recipes are among Recipes, without it.
	Lost map[string]int

	items, text int // the size of all Recipes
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
		return nil, fmt.Errorf("%w: %w", ErrUnknown, err)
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
	return readMealie(ctx, files)
}

// entry is a file in a ZIP. Its name has only forward slashes.
type entry struct {
	name string
	file *zip.File
}

// entries lists the files in a ZIP without folders and what macOS adds. Of two
// with the same name, the first one counts.
func entries(z *zip.Reader) []entry {
	var out []entry
	seen := map[string]bool{}
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasSuffix(name, "/") || seen[name] || junk(name) {
			continue
		}
		seen[name] = true
		out = append(out, entry{name, f})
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
	in, err := e.file.Open()
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = in.Close() }()
	data, err = io.ReadAll(io.LimitReader(in, limit+1))
	return data, int64(len(data)) > limit, err
}

// folder splits a name into the folder, with its slash, and the file.
func (e entry) folder() (dir, file string) { return path.Split(e.name) }
