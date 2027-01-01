package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/TZdybel/dogear/internal/store/db"
)

// Copy is what an export holds: recipes, also from the trash, and imports
// that have no recipe. Their numbers are not used.
type Copy struct {
	Recipes []Recipe
	Imports []Import
}

// OnlyNew takes everything out of a copy that is here already, also if it was
// changed, is in the trash or was removed.
func (s *Store) OnlyNew(ctx context.Context, c *Copy) error {
	if err := s.inTx(ctx, func(q *db.Queries) error { return onlyNew(ctx, q, c) }); err != nil {
		return fmt.Errorf("comparing a copy: %w", err)
	}
	return nil
}

// onlyNew knows things by the moment they were made. That stays the same when
// they are changed, and in a copy. Beyond that, a link that came here in
// another way since is not added once more.
func onlyNew(ctx context.Context, q *db.Queries, c *Copy) error {
	recipes, err := q.RecipeOrigins(ctx)
	if err != nil {
		return err
	}
	copied := map[int64]bool{}
	for _, r := range c.Recipes {
		copied[r.CreatedAt.UnixMilli()] = true
	}
	known, sources := map[int64]bool{}, map[string]bool{}
	for _, r := range recipes {
		known[r.CreatedAt] = true
		// One page can hold two recipes. So only a source counts whose
		// recipe is not from this copy.
		if r.Live == 1 && r.SourceUrl != "" && !copied[r.CreatedAt] {
			sources[r.SourceUrl] = true
		}
	}
	c.Recipes = slices.DeleteFunc(c.Recipes, func(r Recipe) bool {
		return known[r.CreatedAt.UnixMilli()] || sources[r.SourceURL]
	})

	dates, err := q.ImportDates(ctx)
	if err != nil {
		return err
	}
	clear(known)
	for _, at := range dates {
		known[at] = true
	}
	c.Imports = slices.DeleteFunc(c.Imports, func(i Import) bool {
		if known[i.CreatedAt.UnixMilli()] || err != nil {
			return true
		}
		if i.SourceURL == "" {
			return false
		}
		page := cmp.Or(i.PageURL, i.SourceURL)
		_, noImport := q.FindImportByURL(ctx, db.FindImportByURLParams{SourceUrl: nullText(i.SourceURL), PageUrl: nullText(page)})
		_, noRecipe := q.FindRecipeByURL(ctx, db.FindRecipeByURLParams{SourceUrl: i.SourceURL, PageUrl: page})
		for _, e := range []error{noImport, noRecipe} {
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				err = e
			}
		}
		return noImport == nil || noRecipe == nil
	})
	return err
}

// AddCopy adds what is new in a copy, all of it or nothing. Nothing that is
// here is changed. Afterwards c holds what was added.
func (s *Store) AddCopy(ctx context.Context, c *Copy, now time.Time) error {
	err := s.inTx(ctx, func(q *db.Queries) error {
		if err := onlyNew(ctx, q, c); err != nil {
			return err
		}
		trashed := map[string]int64{}
		for i := range c.Recipes {
			r := &c.Recipes[i]
			id, err := createRecipe(ctx, q, r, r.CreatedAt)
			if err != nil {
				return err
			}
			if _, err := q.SetRating(ctx, db.SetRatingParams{Rating: nullInt(r.Rating), ID: id}); err != nil {
				return err
			}
			if _, err := q.SetNotes(ctx, db.SetNotesParams{Notes: r.Notes, ID: id}); err != nil {
				return err
			}
			if r.DeletedAt.IsZero() {
				continue
			}
			// An old copy would lose its trash within the hour.
			if r.DeletedAt.After(now) || r.DeletedAt.Before(now.AddDate(0, 0, -TrashDays)) {
				r.DeletedAt = now
			}
			if _, err := q.TrashRecipe(ctx, db.TrashRecipeParams{DeletedAt: nullTime(r.DeletedAt), ID: id}); err != nil {
				return err
			}
			trashed[r.SourceURL] = id
		}
		added := c.Imports[:0]
		for _, i := range c.Imports {
			p := db.AddCopiedImportParams{
				SourceUrl: nullText(i.SourceURL), PageUrl: i.PageURL, Pasted: flag(i.Pasted), Status: string(i.Status), Reason: i.Reason,
				Stage: string(i.Stage), Uploaded: flag(i.Uploaded), SourceText: i.SourceText, Title: i.Title, Author: i.Author, Cover: i.Cover,
				CreatedAt: i.CreatedAt.UnixMilli(),
			}
			if i.Status == Saved && i.SourceURL != "" { // its recipe is in the trash
				id := cmp.Or(trashed[i.URL()], trashed[i.SourceURL])
				p.RecipeID = sql.NullInt64{Int64: id, Valid: id != 0}
			}
			var err error
			if p.Draft, err = draftJSON(i.Draft); err != nil {
				return err
			}
			if p.Photos, err = photosJSON(i.Photos); err != nil {
				return err
			}
			n, err := q.AddCopiedImport(ctx, p)
			if err != nil {
				return err
			}
			if n > 0 { // or the same link twice in the copy
				added = append(added, i)
			}
		}
		c.Imports = added
		return nil
	})
	if err != nil {
		return fmt.Errorf("adding a copy: %w", err)
	}
	return nil
}
