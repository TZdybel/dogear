package store

import (
	"context"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/TZdybel/dogear/internal/share"
	"github.com/TZdybel/dogear/internal/store/db"
	"github.com/TZdybel/dogear/internal/textfold"
)

// KnownRecipes tells for each recipe from another app whether it is here already,
// also in the trash. Only titles and links count. Recipes are never compared with
// each other: one page can hold two.
func (s *Store) KnownRecipes(ctx context.Context, recipes []Recipe) ([]bool, error) {
	var out []bool
	err := s.inTx(ctx, func(q *db.Queries) error {
		known, err := readOrigins(ctx, q)
		if err != nil {
			return err
		}
		for i := range recipes {
			out = append(out, known.has(&recipes[i]))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("comparing recipes: %w", err)
	}
	return out, nil
}

// AddRecipes adds the recipes from another app that are not here yet, all of them
// or none, and returns how many these were. CreatedAt is the date in that app, or
// zero if it is not known.
func (s *Store) AddRecipes(ctx context.Context, recipes []Recipe, now time.Time) (int, error) {
	added := 0
	err := s.inTx(ctx, func(q *db.Queries) error {
		known, err := readOrigins(ctx, q)
		if err != nil {
			return err
		}
		undated := now.UnixMilli()
		for i := range recipes {
			r := &recipes[i]
			if known.has(r) {
				continue
			}
			at := moment(r, now)
			if at == 0 { // the first one in the file comes out on top
				at = undated
				undated--
			}
			for known.moments[at] {
				at++
			}
			known.moments[at] = true
			id, err := createRecipe(ctx, q, r, time.UnixMilli(at))
			if err != nil {
				return err
			}
			if _, err := q.SetRating(ctx, db.SetRatingParams{Rating: nullInt(r.Rating), ID: id}); err != nil {
				return err
			}
			if _, err := q.SetNotes(ctx, db.SetNotesParams{Notes: r.Notes, ID: id}); err != nil {
				return err
			}
			if err := closeImports(ctx, q, id, r.SourceURL); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("adding recipes: %w", err)
	}
	return added, nil
}

// origins is what tells the recipes that are here from others.
type origins struct {
	links, titles map[string]bool
	moments       map[int64]bool
}

func readOrigins(ctx context.Context, q *db.Queries) (*origins, error) {
	recipes, err := q.RecipeOrigins(ctx)
	if err != nil {
		return nil, err
	}
	imports, err := q.RecipeLinks(ctx)
	if err != nil {
		return nil, err
	}
	o := &origins{links: map[string]bool{}, titles: map[string]bool{}, moments: map[int64]bool{}}
	for _, r := range recipes {
		o.links[plainLink(r.SourceUrl)] = true
		o.titles[r.TitleSearch] = true
		o.moments[r.CreatedAt] = true
	}
	for _, i := range imports {
		o.links[plainLink(i.SourceUrl)] = true
		o.links[plainLink(i.PageUrl)] = true
	}
	return o, nil
}

func (o *origins) has(r *Recipe) bool {
	if r.SourceURL != "" {
		return o.links[plainLink(r.SourceURL)]
	}
	return o.titles[textfold.Fold(r.Title)]
}

// plainLink is a link in the form in which shared links are stored. One that was
// typed into a recipe can have another.
func plainLink(link string) string {
	if _, found := share.FindURL(link); found != "" {
		link = found
	}
	return share.Clean(link)
}

// moment is when a recipe from another app was made, in milliseconds, or 0 if that
// is not known. Copies of Dogear tell recipes apart by it alone, and many apps
// store only the second or the day. What they leave out is made up from the title
// and the link, so that it is the same in every Dogear.
func moment(r *Recipe, now time.Time) int64 {
	at := r.CreatedAt.UTC().Truncate(time.Millisecond)
	unknown := time.Duration(0)
	switch {
	case at.Equal(at.Truncate(24 * time.Hour)):
		unknown = 24 * time.Hour
	case at.Equal(at.Truncate(time.Second)):
		unknown = time.Second
	}
	if unknown > 0 {
		h := fnv.New64a()
		_, _ = h.Write([]byte(textfold.Fold(r.Title) + "\n" + r.SourceURL))                     // never fails
		at = at.Add(time.Duration(h.Sum64()%uint64(unknown.Milliseconds())) * time.Millisecond) //nolint:gosec // less than a day
	}
	if at.Year() < 1970 || at.After(now) {
		return 0
	}
	return at.UnixMilli()
}
