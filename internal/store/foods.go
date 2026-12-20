package store

import (
	"context"
	"fmt"
	"time"

	"github.com/TZdybel/dogear/internal/store/db"
)

// FoodKey names a food and how it is measured.
type FoodKey struct {
	Language string
	Name     string // as nutrition.Key returns it
	Unit     string // "g", "ml" or the code of a unit that is counted, such as "piece"
}

// Food is what the AI said about a food. The values are for 100 g.
type Food struct {
	FoodKey
	Known                     bool // false: there was no answer that can be used
	Kcal, Protein, Fat, Carbs float64
	Grams                     float64 // weight of one unit
	Model                     string
}

// UsedIngredient is one way an ingredient occurs in the recipes.
type UsedIngredient struct {
	Language, Name, NameAfterAmount, Unit string
	HasAmount                             bool
}

// Foods returns everything the AI said about foods.
func (s *Store) Foods(ctx context.Context) (map[FoodKey]Food, error) {
	rows, err := s.queries.ListFoods(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing foods: %w", err)
	}
	out := make(map[FoodKey]Food, len(rows))
	for _, r := range rows {
		k := FoodKey{Language: r.Language, Name: r.Name, Unit: r.Unit}
		out[k] = Food{FoodKey: k, Known: r.Known == 1, Kcal: r.Kcal, Protein: r.Protein, Fat: r.Fat, Carbs: r.Carbs, Grams: r.Grams, Model: r.AiModel}
	}
	return out, nil
}

// SaveFoods remembers answers of the AI.
func (s *Store) SaveFoods(ctx context.Context, foods []Food, now time.Time) error {
	err := s.inTx(ctx, func(q *db.Queries) error {
		for _, f := range foods {
			known := int64(0)
			if f.Known {
				known = 1
			}
			if err := q.SaveFood(ctx, db.SaveFoodParams{
				Language: f.Language, Name: f.Name, Unit: f.Unit, Known: known, Kcal: f.Kcal, Protein: f.Protein, Fat: f.Fat, Carbs: f.Carbs,
				Grams: f.Grams, AiModel: f.Model, CreatedAt: now.UTC().UnixMilli(),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("saving foods: %w", err)
	}
	return nil
}

// PurgeFoods forgets the foods without a usable answer that are older than
// before, so that the AI is asked again.
func (s *Store) PurgeFoods(ctx context.Context, before time.Time) (int64, error) {
	n, err := s.queries.PurgeFoods(ctx, before.UTC().UnixMilli())
	if err != nil {
		return 0, fmt.Errorf("forgetting foods: %w", err)
	}
	return n, nil
}

// UsedIngredients returns what the recipes outside the trash are made of.
func (s *Store) UsedIngredients(ctx context.Context) ([]UsedIngredient, error) {
	rows, err := s.queries.ListUsedIngredients(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing used ingredients: %w", err)
	}
	out := make([]UsedIngredient, 0, len(rows))
	for _, r := range rows {
		out = append(out, UsedIngredient{Language: r.Language, Name: r.Name, NameAfterAmount: r.NameAfterAmount, Unit: r.Unit, HasAmount: r.HasAmount == 1})
	}
	return out, nil
}
