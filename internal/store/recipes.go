package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store/db"
	"github.com/TZdybel/dogear/internal/textfold"
)

// ErrNotFound means that there is no such recipe, or that it is in the
// trash (or not in it, when restoring).
var ErrNotFound = errors.New("recipe not found")

// ErrChanged means that the recipe was saved by someone else since it was
// read for editing.
var ErrChanged = errors.New("recipe changed in the meantime")

// ErrKnown means that there is a recipe from the same link already.
var ErrKnown = errors.New("the link has a recipe already")

// Categories are the fixed category codes, in the order they are shown.
var Categories = []string{"breakfast", "lunch", "dinner", "soup", "salad", "snack", "dessert", "baking", "drinks"}

// Recipe is one recipe with everything on its page. The JSON names are those
// of drafts in the database: don't rename them.
type Recipe struct {
	ID          int64     `json:"-"`
	Title       string    `json:"title"`
	Language    string    `json:"language"` // of the ingredient lines, such as "pl"
	Servings    *int      `json:"servings,omitempty"`
	PrepMinutes *int      `json:"prep_minutes,omitempty"`
	CookMinutes *int      `json:"cook_minutes,omitempty"`
	Categories  []string  `json:"categories,omitempty"`
	Sections    []Section `json:"sections,omitempty"`
	Steps       []Step    `json:"steps,omitempty"`
	Cover       string    `json:"cover,omitempty"` // file name in the pictures folder, or ""
	Author      string    `json:"author,omitempty"`
	SourceURL   string    `json:"source_url,omitempty"`
	Original    string    `json:"-"`                  // the text it was read from, or ""
	Calories    string    `json:"calories,omitempty"` // as the author wrote it, or ""
	Rating      *int      `json:"-"`                  // nil: not rated yet, which is different from 0
	Notes       string    `json:"-"`
	CreatedAt   time.Time `json:"-"`
	DeletedAt   time.Time `json:"-"` // zero unless it is in the trash
	// Revision changes each time the form is saved.
	Revision int64 `json:"-"`
}

// Section is a group of ingredients. The first one often has no name.
type Section struct {
	Name        string       `json:"name,omitempty"`
	Ingredients []Ingredient `json:"ingredients"`
}

// AmountSource tells where the amount of an ingredient comes from.
type AmountSource string

// An amount typed by a person has no source.
const (
	Stated    AmountSource = "stated"    // found in the original text
	FromVideo AmountSource = "video"     // said or shown in the video, and not checked: the AI can mishear
	Guessed   AmountSource = "guessed"   // an estimate nobody has checked
	Confirmed AmountSource = "confirmed" // a guess or an amount from the video that a person agreed with
)

// Unchecked reports whether the amount needs a look from a person.
func (s AmountSource) Unchecked() bool { return s == Guessed || s == FromVideo }

// Ingredient is one stored ingredient.
type Ingredient struct {
	ID int64 `json:"id"`
	ingredient.Parts
	Source AmountSource `json:"source,omitempty"`
	Quote  string       `json:"quote,omitempty"` // the words from the video that hold the amount
}

// Step is one step of the method. At most one of its marks is set.
type Step struct {
	ID        int64  `json:"id"`
	Text      string `json:"text"`
	Guessed   bool   `json:"guessed,omitempty"`    // worked out by the AI, and not checked yet
	FromVideo bool   `json:"from_video,omitempty"` // holds a number from the video, and not checked yet
}

// Unchecked reports whether the step needs a look from a person.
func (s Step) Unchecked() bool { return s.Guessed || s.FromVideo }

// Card is what the cookbook shows of a recipe.
type Card struct {
	ID         int64
	Title      string
	Folded     string // title prepared for textfold.Match
	Language   string // of the recipe, such as "pl"
	Minutes    int    // of work and cooking together; 0 if neither is known
	Rating     *int
	Cover      string
	Categories []string
}

// Trashed is a recipe in the trash.
type Trashed struct {
	ID        int64
	Title     string
	DeletedAt time.Time
}

// ListCards returns all recipes outside the trash, newest first.
func (s *Store) ListCards(ctx context.Context) ([]Card, error) {
	rows, err := s.queries.ListCards(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing recipes: %w", err)
	}
	out := make([]Card, 0, len(rows))
	for _, r := range rows {
		c := Card{ID: r.ID, Title: r.Title, Folded: r.TitleSearch, Language: r.Language, Rating: intPtr(r.Rating), Cover: r.Cover}
		for _, m := range []*int{intPtr(r.PrepMinutes), intPtr(r.CookMinutes)} {
			if m != nil {
				c.Minutes += *m
			}
		}
		if r.Categories != "" {
			c.Categories = sortCategories(strings.Split(r.Categories, ","))
		}
		out = append(out, c)
	}
	return out, nil
}

// IngredientNames returns the names of the ingredients of each recipe outside the
// trash, by its number. Each has the basic form and the one after an amount, as far
// as they are known.
func (s *Store) IngredientNames(ctx context.Context) (map[int64][]string, error) {
	rows, err := s.queries.ListIngredientNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing names of ingredients: %w", err)
	}
	out := map[int64][]string{}
	for _, r := range rows {
		out[r.RecipeID] = append(out[r.RecipeID], r.Names)
	}
	return out, nil
}

// GetRecipe returns a recipe that is not in the trash.
func (s *Store) GetRecipe(ctx context.Context, id int64) (*Recipe, error) {
	r, err := s.GetAnyRecipe(ctx, id)
	if err == nil && !r.DeletedAt.IsZero() {
		return nil, fmt.Errorf("reading recipe %d: %w", id, ErrNotFound)
	}
	return r, err
}

// AllRecipes returns the numbers of all recipes, also of those in the trash.
func (s *Store) AllRecipes(ctx context.Context) ([]int64, error) {
	ids, err := s.queries.AllRecipes(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing all recipes: %w", err)
	}
	return ids, nil
}

// GetAnyRecipe returns a recipe, also one in the trash.
func (s *Store) GetAnyRecipe(ctx context.Context, id int64) (*Recipe, error) {
	var out *Recipe
	// One transaction, so that all parts come from the same moment.
	err := s.inTx(ctx, func(q *db.Queries) error {
		r, err := q.GetRecipe(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out = &Recipe{
			DeletedAt: timeFrom(r.DeletedAt),
			ID:        r.ID, Title: r.Title, Language: r.Language, Servings: intPtr(r.Servings), PrepMinutes: intPtr(r.PrepMinutes),
			CookMinutes: intPtr(r.CookMinutes), Cover: r.Cover, Author: r.Author, SourceURL: r.SourceUrl,
			Rating: intPtr(r.Rating), Notes: r.Notes, CreatedAt: time.UnixMilli(r.CreatedAt).UTC(), Revision: r.UpdatedAt,
			Original: r.OriginalText, Calories: r.AuthorCalories,
		}
		if out.Categories, err = q.ListCategories(ctx, id); err != nil {
			return err
		}
		out.Categories = sortCategories(out.Categories)
		steps, err := q.ListSteps(ctx, id)
		if err != nil {
			return err
		}
		for _, st := range steps {
			out.Steps = append(out.Steps, Step{ID: st.ID, Text: st.Text, Guessed: st.Guessed == 1, FromVideo: st.FromVideo == 1})
		}
		sections, err := q.ListSections(ctx, id)
		if err != nil {
			return err
		}
		rows, err := q.ListIngredients(ctx, id)
		if err != nil {
			return err
		}
		for _, sec := range sections {
			section := Section{Name: sec.Name}
			for _, i := range rows {
				if i.SectionID == sec.ID {
					section.Ingredients = append(section.Ingredients, Ingredient{ID: i.ID, Source: AmountSource(i.AmountSource), Quote: i.AmountQuote, Parts: ingredient.Parts{
						Amount: floatPtr(i.Amount), AmountMax: floatPtr(i.AmountMax), Unit: i.Unit, Name: i.Name,
						NameAfterAmount: i.NameAfterAmount, Remark: i.Remark, Original: i.OriginalText,
					}})
				}
			}
			out.Sections = append(out.Sections, section)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading recipe %d: %w", id, err)
	}
	return out, nil
}

// CreateRecipe saves a new recipe and returns its number. Rating and notes
// are not part of the form and are ignored.
func (s *Store) CreateRecipe(ctx context.Context, r *Recipe, now time.Time) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(q *db.Queries) error {
		var err error
		if id, err = createRecipe(ctx, q, r, now); err != nil {
			return err
		}
		return closeImports(ctx, q, id, r.SourceURL)
	})
	if err != nil {
		return 0, fmt.Errorf("saving recipe: %w", err)
	}
	return id, nil
}

func createRecipe(ctx context.Context, q *db.Queries, r *Recipe, now time.Time) (int64, error) {
	ms := now.UTC().UnixMilli()
	id, err := q.CreateRecipe(ctx, db.CreateRecipeParams{
		Title: r.Title, TitleSearch: textfold.Fold(r.Title), Language: r.Language, Servings: nullInt(r.Servings),
		PrepMinutes: nullInt(r.PrepMinutes), CookMinutes: nullInt(r.CookMinutes),
		Cover: r.Cover, Author: r.Author, SourceUrl: r.SourceURL, OriginalText: r.Original, AuthorCalories: r.Calories,
		CreatedAt: ms, UpdatedAt: ms,
	})
	if err != nil {
		return 0, err
	}
	return id, addParts(ctx, q, id, r)
}

// closeImports ends the import of the link a recipe names as its source.
func closeImports(ctx context.Context, q *db.Queries, recipe int64, sourceURL string) error {
	if sourceURL == "" {
		return nil
	}
	return q.CloseImportsByURL(ctx, db.CloseImportsByURLParams{RecipeID: sql.NullInt64{Int64: recipe, Valid: true}, Url: nullText(sourceURL)})
}

// UpdateRecipe replaces what the form holds and leaves rating and notes
// alone. It returns ErrChanged, and changes nothing, if r.Revision is not
// the current one.
func (s *Store) UpdateRecipe(ctx context.Context, r *Recipe, now time.Time) error {
	err := s.inTx(ctx, func(q *db.Queries) error {
		n, err := q.UpdateRecipe(ctx, db.UpdateRecipeParams{
			ID: r.ID, Revision: r.Revision,
			Title: r.Title, TitleSearch: textfold.Fold(r.Title), Language: r.Language, Servings: nullInt(r.Servings),
			PrepMinutes: nullInt(r.PrepMinutes), CookMinutes: nullInt(r.CookMinutes),
			Cover: r.Cover, Author: r.Author, SourceUrl: r.SourceURL,
			// Never the same number twice, even if the clock steps back.
			UpdatedAt: max(now.UTC().UnixMilli(), r.Revision+1),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			current, err := q.GetRecipe(ctx, r.ID)
			if errors.Is(err, sql.ErrNoRows) || err == nil && current.DeletedAt.Valid {
				return ErrNotFound
			}
			return cmp.Or(err, ErrChanged)
		}
		if err := errors.Join(q.DeleteCategories(ctx, r.ID), q.DeleteSections(ctx, r.ID), q.DeleteSteps(ctx, r.ID)); err != nil {
			return err
		}
		return errors.Join(addParts(ctx, q, r.ID, r), closeImports(ctx, q, r.ID, r.SourceURL))
	})
	if err != nil {
		return fmt.Errorf("saving recipe %d: %w", r.ID, err)
	}
	return nil
}

func addParts(ctx context.Context, q *db.Queries, id int64, r *Recipe) error {
	for _, c := range r.Categories {
		if err := q.AddCategory(ctx, db.AddCategoryParams{RecipeID: id, Category: c}); err != nil {
			return err
		}
	}
	for i, sec := range r.Sections {
		sectionID, err := q.AddSection(ctx, db.AddSectionParams{RecipeID: id, Position: int64(i), Name: sec.Name})
		if err != nil {
			return err
		}
		for j, ing := range sec.Ingredients {
			if err := q.AddIngredient(ctx, db.AddIngredientParams{
				SectionID: sectionID, Position: int64(j), Amount: nullFloat(ing.Amount), AmountMax: nullFloat(ing.AmountMax),
				Unit: ing.Unit, Name: ing.Name, NameAfterAmount: ing.NameAfterAmount, Remark: ing.Remark, OriginalText: ing.Original,
				AmountSource: string(ing.Source), AmountQuote: ing.Quote,
			}); err != nil {
				return err
			}
		}
	}
	for i, step := range r.Steps {
		if err := q.AddStep(ctx, db.AddStepParams{
			RecipeID: id, Position: int64(i), Text: step.Text, Guessed: flag(step.Guessed), FromVideo: flag(step.FromVideo),
		}); err != nil {
			return err
		}
	}
	return nil
}

// SetRating rates a recipe from 0 to 10. nil means not rated.
func (s *Store) SetRating(ctx context.Context, id int64, rating *int) error {
	return one(s.queries.SetRating(ctx, db.SetRatingParams{Rating: nullInt(rating), ID: id}))
}

// SetNotes replaces a recipe's notes.
func (s *Store) SetNotes(ctx context.Context, id int64, notes string) error {
	return one(s.queries.SetNotes(ctx, db.SetNotesParams{Notes: notes, ID: id}))
}

// TrashRecipe moves a recipe to the trash.
func (s *Store) TrashRecipe(ctx context.Context, id int64, now time.Time) error {
	return one(s.queries.TrashRecipe(ctx, db.TrashRecipeParams{
		DeletedAt: sql.NullInt64{Int64: now.UTC().UnixMilli(), Valid: true}, ID: id,
	}))
}

// RestoreRecipe takes a recipe out of the trash.
func (s *Store) RestoreRecipe(ctx context.Context, id int64) error {
	return one(s.queries.RestoreRecipe(ctx, id))
}

// ListTrash returns the recipes in the trash, last deleted first.
func (s *Store) ListTrash(ctx context.Context) ([]Trashed, error) {
	rows, err := s.queries.ListTrash(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing trash: %w", err)
	}
	out := make([]Trashed, 0, len(rows))
	for _, r := range rows {
		out = append(out, Trashed{ID: r.ID, Title: r.Title, DeletedAt: time.UnixMilli(r.DeletedAt.Int64).UTC()})
	}
	return out, nil
}

// PurgeTrash deletes for good what went to the trash before the given time.
func (s *Store) PurgeTrash(ctx context.Context, before time.Time) (int64, error) {
	var n int64
	err := s.inTx(ctx, func(q *db.Queries) error {
		err := q.CloseDuplicates(ctx, nullTime(before))
		if err == nil {
			n, err = q.PurgeTrash(ctx, nullTime(before))
		}
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("emptying trash: %w", err)
	}
	return n, nil
}

// Covers returns the file names of all pictures in use, including those of
// drafts and of recipes in the trash, and the photos that drafts come from.
func (s *Store) Covers(ctx context.Context) ([]string, error) {
	names, err := s.queries.ListCovers(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing pictures: %w", err)
	}
	lists, err := s.queries.ListPhotos(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing photos: %w", err)
	}
	for _, list := range lists {
		photos, err := photosFrom(list)
		if err != nil {
			return nil, err
		}
		names = append(names, photos...)
	}
	return names, nil
}

func (s *Store) inTx(ctx context.Context, f func(*db.Queries) error) error {
	tx, err := s.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // does nothing after Commit
	if err := f(s.queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func one(n int64, err error) error {
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func sortCategories(codes []string) []string {
	slices.SortFunc(codes, func(a, b string) int {
		return cmp.Compare(slices.Index(Categories, a), slices.Index(Categories, b))
	})
	return codes
}

func flag(on bool) int64 {
	if on {
		return 1
	}
	return 0
}

func intPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func floatPtr(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	return &n.Float64
}

func nullInt(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}

func nullFloat(p *float64) sql.NullFloat64 {
	if p == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *p, Valid: true}
}
