package server

import (
	"strconv"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store"
)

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
	Steps       []stepView
	Calories    string // as the author wrote it
	Original    string // the text the recipe was read from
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
type ingredientView struct {
	ingredient.Line
	Mark  string // what nobody has checked yet: "guessed", "video" or ""
	Quote string // the words from the video
}

type stepView struct {
	Text string
	Mark string // like in ingredientView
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
	Original    string   // the text the recipe was read from
	Note        string   // what to look at in a draft
	Guesses     bool     // some lines are guessed
	Heard       bool     // some lines are from the video
	Agreed      []string // marked lines that were confirmed before an error
	AgreedSteps []string
	Blank       rowView
}

// rowView is one editable line: an ingredient, a section name or a step.
type rowView struct {
	Kind  string // "ingredient" or "section"; unused for steps
	ID    string
	Text  string
	Mark  string // like in ingredientView, with a button to confirm it
	Quote string
}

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

type textPage struct {
	page
	ID        int64
	Title     string
	SourceURL string
	Text      string
	Hint      string
	Error     string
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
	uploadView // for a copy
	Error      string
	Snapshot   string // when the last daily copy was made, or ""
	YTDLP      string // its version, or ""
}

type messagePage struct {
	page
	Text string
}
