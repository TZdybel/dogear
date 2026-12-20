package importer

import (
	"context"
	"errors"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/nutrition"
)

const (
	// maxFoods is how many foods go into one request.
	maxFoods = 30
	// foodsPause is the wait after a request about foods that failed. Nobody
	// waits for them as for an import.
	foodsPause = time.Hour
)

// Foods asks the AI about foods in the recipes that Dogear doesn't know, in
// one request. It comes after all imports that are due. asked is true if
// there may be more to ask.
func (w *Worker) Foods(ctx context.Context) (asked bool) {
	now := w.Now()
	if !w.foodsDue || now.Before(w.paused) || now.Before(w.foodsNext) {
		return false
	}
	asked, err := w.askFoods(ctx)
	var limit ai.LimitError
	switch {
	case err == nil:
		w.foodsDue = asked
		return asked
	case ctx.Err() != nil: // the app stops, and asks at the next start
	case errors.As(err, &limit):
		w.limited(w.Logger, limit)
	default:
		w.foodsNext = now.Add(foodsPause)
		w.Logger.Warn("asking about foods failed, trying again later", "err", err, "next", w.foodsNext)
	}
	return false
}

func (w *Worker) askFoods(ctx context.Context) (asked bool, err error) {
	used, err := w.Store.UsedIngredients(ctx)
	if err != nil {
		return false, err
	}
	known, err := w.Store.Foods(ctx)
	if err != nil {
		return false, err
	}
	needs := nutrition.Missing(used, known)
	if len(needs) == 0 {
		return false, nil
	}
	needs = needs[:min(len(needs), maxFoods)]
	answers, usage, err := w.AI.Foods(ctx, nutrition.Questions(needs))
	if err != nil {
		return false, err
	}
	foods := nutrition.Read(needs, answers, usage.Model)
	found := 0
	for _, f := range foods {
		if f.Known {
			found++
		}
	}
	w.limits = 0
	w.Logger.Info("asked about foods", "count", len(foods), "found", found, "tokens_in", usage.In, "tokens_out", usage.Out)
	return true, w.Store.SaveFoods(ctx, foods, w.Now())
}
