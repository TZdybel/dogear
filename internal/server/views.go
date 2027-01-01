package server

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/TZdybel/dogear/internal/highlight"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/store"
)

// The types in this file are what the templates in web/templates show.

// topRating is the lowest rating that makes a recipe stand out.
const topRating = 8

// page is what every full page needs.
type page struct {
	Lang        string
	Version     string
	BrowserOnly bool   // no domain and no HTTPS: Android phones can't install or share
	Theme       string // "light", "dark" or "" to follow the device
	Look        string // the corgi drawn on pages: "tori" or "dango"
	PageTitle   string
	Tab         string // what the bar marks as current: "recipes", "add", "review" or ""
	Home        bool   // the cookbook itself, whose form also holds the categories
	Query       string // what the search field says
	ReviewCount int
	Flash       *flash
}

type flash struct {
	Kind string // "ok" or "warn"
	Text string
	Undo string // address that takes it back, or ""
}

// option is one choice of a filter, a category or a setting.
type option struct {
	Value string
	Text  string
	On    bool
}

type homePage struct {
	page
	resultsView
	Categories    []option
	RatingOptions []option
	Note          bool // about browser-only mode
}

type resultsView struct {
	Cards []cardView
	// InIngredients are those that the search found by their ingredients only.
	InIngredients []cardView
	Filtered      bool
	Corgi         string // like Look, which only whole pages have
}

type cardView struct {
	ID     int64
	Title  string
	Cover  string
	About  string // how long it takes or, if nobody knows, its categories
	Rating string // "" when not rated, which is not the same as "0"
	Top    bool
}

type recipePage struct {
	page
	ID          int64
	RecipeTitle string
	Cover       string
	CoverX      string // the part of the photo that matters, such as "42%"
	CoverY      string
	Glow        string // the small picture, blurred behind the top of the page
	Rating      ratingView
	Facts       []factView
	Swap        bool // sent to replace what changed with the scale
	Servings    servingsView
	Sections    []sectionView
	Shopping    string // the shopping list at the same scale, or "" if it is off
	Steps       []stepView
	StepsMetric bool // steps name metric amounts between imperial ones
	Nutrition   nutritionView
	Original    string // the text the recipe was read from
	Notes       notesView
	SourceURL   string
	SourceHost  string
}

type factView struct{ Icon, Name, Value string }

// nutritionView is the estimate of a recipe, rounded for people.
type nutritionView struct {
	Shown      bool // there is an estimate
	PerServing bool
	Kcal       int
	Nutrients  []nutrientView
	Unchecked  bool            // some amounts are guessed or from the video
	Skipped    string          // names of what is not counted
	Waiting    string          // names of what the AI will be asked about
	Lines      []nutritionLine // at the scale of the page
	Author     string          // the calories as the author wrote them
	Swap       bool            // sent to replace the one on the page
}

// nutrientView is protein, fat or carbohydrates. Share is its part of the calories
// that come from these three, in percent.
type nutrientView struct {
	Kind, Icon   string
	Grams, Share int
}

// Partial reports whether something that matters is missing from the estimate.
func (v nutritionView) Partial() bool { return v.Shown && (v.Skipped != "" || v.Waiting != "") }

// nutritionLine is an ingredient as the list of ingredients shows it.
type nutritionLine struct {
	ingredientView
	Kcal int
}

// fill rounds an estimate. asks is false if there is no AI to ask. The lines, and
// an estimate for the whole recipe, are multiplied by factor, as the amounts of the
// page are. show writes an ingredient as the page does.
func (v *nutritionView) fill(e nutrition.Estimate, asks bool, factor float64, show func(store.Ingredient) ingredientView) {
	skipped := e.Skipped
	if asks {
		v.Waiting = names(e.Unknown)
	} else {
		skipped = slices.Concat(skipped, e.Unknown)
	}
	if !e.Enough {
		return
	}
	times := factor
	if e.PerServing {
		times = 1
	}
	round := func(n float64) int { return int(math.Round(n * times)) }
	v.Shown, v.PerServing, v.Unchecked, v.Skipped = true, e.PerServing, e.Unchecked, names(skipped)
	v.Kcal = round(e.Total.Kcal/10) * 10
	part := shares(4*e.Total.Protein, 9*e.Total.Fat, 4*e.Total.Carbs) // kcal in a gram of each
	v.Nutrients = []nutrientView{
		{"protein", "meat", round(e.Total.Protein), part[0]}, {"fat", "drop", round(e.Total.Fat), part[1]}, {"carbs", "wheat", round(e.Total.Carbs), part[2]},
	}
	for _, l := range e.Lines {
		v.Lines = append(v.Lines, nutritionLine{show(l.Ingredient), int(math.Round(l.Kcal * factor))})
	}
}

// shares are the parts of a whole in percent. They add up to 100, unless there is
// nothing at all: what rounding down leaves goes to those that lost most by it.
func shares(parts ...float64) []int {
	whole := 0.0
	for _, p := range parts {
		whole += p
	}
	out := make([]int, len(parts))
	if whole <= 0 {
		return out
	}
	left, order := 100, make([]int, len(parts))
	lost := func(i int) float64 { return parts[i]*100/whole - float64(out[i]) }
	for i, p := range parts {
		out[i], order[i] = int(p*100/whole), i
		left -= out[i]
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(lost(b), lost(a)) })
	for _, i := range order[:min(left, len(order))] {
		out[i]++
	}
	return out
}

// names lists each name once.
func names(list []string) string {
	var out []string
	for _, n := range list {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

type sectionView struct {
	Name  string
	Items []ingredientView
}

// ingredientView is an ingredient line with its amount set apart:
// "2 łyżki" + "masła", or "sól" + "do smaku".
type ingredientView struct {
	ingredient.Line
	Mark  string // what nobody has checked yet: "guessed", "video" or ""
	Quote string // the words from the video
}

type stepView struct {
	Parts []highlight.Part
	Mark  string // like in ingredientView
}

// The marks of values that nobody has checked.
const (
	markGuessed = "guessed"
	markVideo   = "video"
)

func amountMark(s store.AmountSource) string {
	switch s {
	case store.Guessed:
		return markGuessed
	case store.FromVideo:
		return markVideo
	}
	return ""
}

func stepMark(s store.Step) string {
	switch {
	case s.Guessed:
		return markGuessed
	case s.FromVideo:
		return markVideo
	}
	return ""
}

type ratingView struct {
	ID      int64
	Value   string // "" when not rated, which is not the same as "0"
	Text    string
	Top     bool
	Options []option
	Photo   bool   // there is a picture, which the corgi looks over
	Swap    bool   // sent after a new rating
	Corgi   string // like Look on a page
}

// Peek is the corgi above the picture: sad about a bad recipe, starry-eyed about a 10,
// and otherwise with open eyes.
func (v ratingView) Peek() string {
	if mood := ratingMood(v.Value); mood != "-happy" {
		return v.Corgi + mood + ".svg"
	}
	return v.Corgi + ".svg"
}

// Mood is the corgi where people rate. It is happy about good recipes too.
func (v ratingView) Mood() string { return v.Corgi + ratingMood(v.Value) + ".svg" }

// MoodOf is the same for one of the options.
func (v ratingView) MoodOf(value string) string { return v.Corgi + ratingMood(value) + ".svg" }

// ratingMood is the end of the name of a corgi's picture.
func ratingMood(value string) string {
	switch n, err := strconv.Atoi(value); {
	case err != nil: // not rated
	case n >= 10:
		return "-starry"
	case n >= topRating:
		return "-happy"
	case n <= 4:
		return "-sad"
	}
	return ""
}

func (s *server) ratingView(recipe *store.Recipe, look string) ratingView {
	rating := recipe.Rating
	v := ratingView{ID: recipe.ID, Text: s.tr().T("rating_none"), Photo: recipe.Cover != "", Corgi: look}
	if rating != nil {
		v.Value = strconv.Itoa(*rating)
		v.Top = *rating >= topRating
		v.Text = s.tr().T("rating_out_of_ten", "Rating", v.Value)
	}
	v.Options = ratingOptions(rating)[1:]
	return v
}

// ratingOptions are "not rated" and 0 to 10, with the rating chosen.
func ratingOptions(rating *int) []option {
	options := []option{{Value: "", On: rating == nil}}
	for n := range 11 {
		options = append(options, option{Value: strconv.Itoa(n), On: rating != nil && *rating == n})
	}
	return options
}

// readRating reads a rating from 0 to 10. An empty value means not rated.
func readRating(v string) (rating *int, ok bool) {
	if v == "" {
		return nil, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 10 {
		return nil, false
	}
	return &n, true
}

type notesView struct {
	ID    int64
	Text  string
	Saved bool
}

type formPage struct {
	page
	Action      string
	Cancel      string
	Revision    int64 // when the recipe was last changed, to notice edits by someone else
	Error       string
	RecipeTitle string
	Cover       string // file name
	CoverURL    string
	Categories  []option
	Ingredients []rowView
	StepRows    []rowView
	Servings    string
	Prep        string
	Cook        string
	SourceURL   string
	Original    string   // the text the recipe was read from
	Language    string   // of the lines, or "" for a new form
	Note        string   // what to look at in a draft
	Guesses     int      // how many lines are guessed
	Heard       int      // how many are from the video
	Whole       bool     // a draft that lacks nothing
	Agreed      []string // marked lines that were confirmed before an error
	AgreedSteps []string
	Ratings     []option // only for a draft, which can be rated before it is saved
	Blank       rowView
	Photos      []photoView // that a draft comes from
}

// rowView is one editable line: an ingredient, a section name or a step.
type rowView struct {
	Kind  string // "ingredient" or "section"; unused for steps
	ID    string
	Text  string
	Mark  string // like in ingredientView, with a button to confirm it
	Quote string
}

// Limit is how long the browser lets a line become. It refuses to send a longer
// one, so a line that starts longer must be allowed.
func (r rowView) Limit(usual int) int { return longest(r.Text, usual) }

func longest(text string, usual int) int { return max(usual, len(utf16.Encode([]rune(text)))) }

type reviewPage struct {
	page
	ImportsOff bool // there is no key for the AI
	Waiting    int  // posts whose video nobody has started yet
	Highlight  int64
	Links      []linkView
}

// linkView is one import on the "To review" page.
type linkView struct {
	ID             int64
	Title          string // "" while it is not known
	SourceURL      string // "" for pasted text
	Place          string // "tiktok.com", or what it is instead
	Cover          string
	State          string // the status, for the look
	Watching       bool   // its video is being watched, or will be next
	Scene          string // the corgi fetches this one; only the first link can have it, see showScene
	Text           string // what is going on
	Hint           string // more about it, such as what is missing
	CreatedAtISO   string
	CreatedAtLocal string
	RecipeID       int64
	TrashedID      int64 // its recipe is in the trash
	// What can be done. The first one that is set is the main button.
	CanReview, CanWatch, CanStart, CanRetry, CanIdea, CanUpload, CanPaste, CanWrite bool
}

// uploadView is the form for a video.
type uploadView struct {
	Action string
	Limit  int64 // in bytes
}

type videoPage struct {
	page
	uploadView
	ID         int64
	Title      string
	SourceURL  string
	ImportsOff bool
	Error      string
}

type addPage struct {
	page
	uploadView
	ImportsOff bool
	Text       string
	Error      string
}

type photosPage struct {
	page
	ImportsOff bool
	Photos     []photoView // that are here already
	Most       int
	Error      string
}

type textPage struct {
	page
	Photos     []photoView // to compare the text with
	ID         int64
	Title      string
	SourceURL  string
	ImportsOff bool
	Text       string
	Hint       string
	Error      string
}

type trashPage struct {
	page
	Hint  string
	Items []trashView
}

type trashView struct {
	ID    int64
	Title string
	Left  string
}

type settingsPage struct {
	page
	uploadView // for a copy or a file of another app
	Error      string
	Snapshot   string // when the last daily copy was made, or ""
	YTDLP      string // its version, or ""
	HasRecipes bool   // outside the trash
	IPhone     bool   // the page was opened on one

	Saved          string // the part of the page whose form was just saved
	Languages      []option
	LanguageText   string
	Units          []option
	ShoppingButton bool
	ShoppingList   fieldView
	HomeAssistant  fieldView // its address
	NotSent        string    // why lists don't go to Home Assistant, or ""
	Unfinished     bool      // someone wants them to
	ImportsOff     bool      // there is no key for the AI
	Model          fieldView
}

// fieldView is a setting that people type.
type fieldView struct {
	Name        string
	Value       string
	Hint        string
	Placeholder string
	Error       string // why the value was refused
}

type messagePage struct {
	page
	Text string
}
