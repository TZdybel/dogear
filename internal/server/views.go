package server

import "strconv"

// The types in this file are what the templates in web/templates show.

// topRating is the lowest rating that makes a recipe stand out.
const topRating = 8

// page is what every full page needs.
type page struct {
	Lang        string
	Version     string
	Theme       string // "light", "dark" or "" to follow the device
	PageTitle   string
	Tab         string // the current tab of the bottom bar: "home" or "review"
	ReviewCount int
	Flash       *flash
}

type flash struct {
	Kind   string // "ok" or "warn"
	Text   string
	UndoID int64 // recipe that "undo" takes out of the trash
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
	Query         string
	Categories    []categoryView
	RatingOptions []option
}

type resultsView struct {
	Cards    []cardView
	Filtered bool
}

type categoryView struct {
	Code  string
	Name  string
	Cover string // address of the newest picture in this category
	On    bool
}

// Initial is shown when no recipe in the category has a picture.
func (c categoryView) Initial() string {
	for _, r := range c.Name {
		return string(r)
	}
	return ""
}

type cardView struct {
	ID         int64
	Title      string
	Cover      string
	Rating     string // "" when not rated, which is not the same as "0"
	Top        bool
	Tone       string // colour of the card: its first category, or "none"
	Categories string
}

type recipePage struct {
	page
	ID          int64
	RecipeTitle string
	Cover       string
	CoverX      string // the part of the photo that matters, such as "42%"
	CoverY      string
	Categories  string
	Tone        string
	Rating      ratingView
	Facts       []factView
	Sections    []sectionView
	Steps       []string
	Notes       notesView
	SourceURL   string
	SourceHost  string
}

type factView struct{ Name, Value string }

type sectionView struct {
	Name  string
	Items []ingredientView
}

// ingredientView is an ingredient line with its amount set apart:
// "2 łyżki" + "masła", or "sól" + "do smaku".
type ingredientView struct{ Before, Amount, After, Remark string }

type ratingView struct {
	ID      int64
	Value   string // "" when not rated, which is not the same as "0"
	Text    string
	Top     bool
	Options []option
}

func (s *server) ratingView(id int64, rating *int) ratingView {
	v := ratingView{ID: id, Text: s.Translator.T("rating_none")}
	if rating != nil {
		v.Value = strconv.Itoa(*rating)
		v.Top = *rating >= topRating
		v.Text = s.Translator.T("rating_out_of_ten", "Rating", v.Value)
	}
	for n := range 11 {
		o := strconv.Itoa(n)
		v.Options = append(v.Options, option{Value: o, On: o == v.Value})
	}
	return v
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
	Blank       rowView
}

// rowView is one editable line: an ingredient, a section name or a step.
type rowView struct {
	Kind string // "ingredient" or "section"; unused for steps
	ID   string
	Text string
}

type reviewPage struct {
	page
	Highlight int64
	Links     []linkView
}

type linkView struct {
	ID             int64
	SourceURL      string
	CreatedAtISO   string
	CreatedAtLocal string
	RecipeID       int64 // the recipe written from this link, or 0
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

type messagePage struct {
	page
	Text string
}
