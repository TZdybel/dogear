package store

import (
	"context"
	"fmt"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/store/db"
)

// FormsRetry is how long a name without a usable answer waits before the AI
// is asked again. Unlike for foods it is short: one answer in a few fails the
// checks, and the next one is usually right.
const FormsRetry = 24 * time.Hour

// NameFormKey names a phrase and the plural category of the number it
// follows, as ingredient.FormKey returns them.
type NameFormKey struct {
	Language string
	Phrase   string
	After    string
}

// NameForm is what the AI said about the forms of a name after numbers.
type NameForm struct {
	NameFormKey
	Known bool // false: there was no answer that can be used
	ingredient.Forms
	Model string
}

// CountedIngredient is an ingredient whose name follows a number without a
// unit, as in "3 jajka".
type CountedIngredient struct {
	Language string
	Parts    ingredient.Parts
}

// NameForms returns everything the AI said about forms of names.
func (s *Store) NameForms(ctx context.Context) (map[NameFormKey]NameForm, error) {
	rows, err := s.queries.ListNameForms(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing name forms: %w", err)
	}
	out := make(map[NameFormKey]NameForm, len(rows))
	for _, r := range rows {
		k := NameFormKey{Language: r.Language, Phrase: r.Phrase, After: r.After}
		out[k] = NameForm{NameFormKey: k, Known: r.Known == 1, Forms: ingredient.Forms{One: r.One, Few: r.Few, Many: r.Many, Other: r.Other}, Model: r.AiModel}
	}
	return out, nil
}

// SaveNameForms remembers answers of the AI.
func (s *Store) SaveNameForms(ctx context.Context, forms []NameForm, now time.Time) error {
	err := s.inTx(ctx, func(q *db.Queries) error {
		for _, f := range forms {
			known := int64(0)
			if f.Known {
				known = 1
			}
			if err := q.SaveNameForm(ctx, db.SaveNameFormParams{
				Language: f.Language, Phrase: f.Phrase, After: f.After, Known: known,
				One: f.One, Few: f.Few, Many: f.Many, Other: f.Other, AiModel: f.Model, CreatedAt: now.UTC().UnixMilli(),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("saving name forms: %w", err)
	}
	return nil
}

// PurgeNameForms forgets the phrases without a usable answer that are older
// than before, so that the AI is asked again.
func (s *Store) PurgeNameForms(ctx context.Context, before time.Time) (int64, error) {
	n, err := s.queries.PurgeNameForms(ctx, before.UTC().UnixMilli())
	if err != nil {
		return 0, fmt.Errorf("forgetting name forms: %w", err)
	}
	return n, nil
}

// CountedIngredients returns the ingredients outside the trash whose names
// change with their amounts.
func (s *Store) CountedIngredients(ctx context.Context) ([]CountedIngredient, error) {
	rows, err := s.queries.ListCountedIngredients(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing counted ingredients: %w", err)
	}
	out := make([]CountedIngredient, 0, len(rows))
	for _, r := range rows {
		p := ingredient.Parts{Amount: &r.Amount, Name: r.Name, NameAfterAmount: r.NameAfterAmount}
		if r.AmountMax.Valid {
			p.AmountMax = &r.AmountMax.Float64
		}
		out = append(out, CountedIngredient{Language: r.Language, Parts: p})
	}
	return out, nil
}
