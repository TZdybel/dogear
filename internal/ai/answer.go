// Package ai asks an AI model to find the recipe in a text or a video.
package ai

import (
	"slices"

	"github.com/TZdybel/dogear/internal/lang"
)

// Answer is what the AI says about a post, a page or a pasted text. It is
// not trusted: package draft checks every value.
type Answer struct {
	HasRecipe      bool      `json:"has_recipe"`
	NoRecipeReason string    `json:"no_recipe_reason"`
	Title          string    `json:"title"`
	Servings       *float64  `json:"servings"`
	PrepMinutes    *float64  `json:"prep_minutes"`
	CookMinutes    *float64  `json:"cook_minutes"`
	AuthorCalories string    `json:"author_calories"`
	Categories     []string  `json:"categories"`
	Sections       []Section `json:"sections"`
	Steps          []Step    `json:"steps"`
	Missing        []Gap     `json:"missing"`
}

// Section is a group of ingredients.
type Section struct {
	Name        string       `json:"name"`
	Ingredients []Ingredient `json:"ingredients"`
}

// Ingredient is one ingredient as the AI read it, in the source's units.
type Ingredient struct {
	Original        string   `json:"original"`
	Name            string   `json:"name"`
	Amount          *float64 `json:"amount"`
	AmountMax       *float64 `json:"amount_max"`
	Unit            string   `json:"unit"`
	NameAfterAmount string   `json:"name_after_amount"`
	Remark          string   `json:"remark"`
	CupGrams        *float64 `json:"cup_grams"` // weight of one US cup of it
	Optional        bool     `json:"optional"`  // the author says that it can be left out
	AmountSource    string   `json:"amount_source"`
	// Only after watching a video:
	Quote  string `json:"quote"`   // the words that hold the amount
	SameAs *int64 `json:"same_as"` // the ID of an ingredient that was known before
}

// Step is one step of the method.
type Step struct {
	Text   string `json:"text"`
	Source string `json:"source"`
}

// Gap is something that the source does not tell.
type Gap struct {
	What  string `json:"what"`  // one of Missing
	Where string `json:"where"` // what it is about, such as "redukowanie sosu"
}

// Where the AI says a value comes from.
const (
	FromText  = "stated_text"
	FromVideo = "stated_video"
	Guess     = "guessed"
)

// Units of the source that a recipe never keeps.
const (
	CupUS   = "cup_us"
	Ounce   = "oz"
	Pound   = "lb"
	FlOunce = "fl_oz"
	Piece   = "piece"
)

// Units are the codes the AI may use. Those of package ingredient keep
// their meaning; the rest is converted.
var Units = []string{
	"g", "dag", "kg", "ml", "l", "cm", "tsp", "tbsp", "cup_250", CupUS, Ounce, Pound, FlOunce,
	Piece, "clove", "slice", "pinch", "handful", "bunch", "sprig", "can", "jar", "pack", "bag", "to_taste", "some",
}

// Missing are the codes for what a source may not tell.
var Missing = []string{"ingredients", "amounts", "steps", "temperature", "time"}

// Categories are the category codes the AI may use for recipes in a language:
// those of package store, without lunch if the language has no word for it.
func Categories(words *lang.Pack) []string {
	all := []string{"breakfast", "lunch", "dinner", "soup", "salad", "snack", "dessert", "baking", "drinks"}
	return slices.DeleteFunc(all, func(code string) bool { return code == "lunch" && !words.Lunch })
}
