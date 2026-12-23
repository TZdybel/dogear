package importer

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
)

const (
	// maxFoods is how many foods go into one request.
	maxFoods = 30
	// asidePause is the wait after a request that nobody waits for, about
	// foods or names, failed.
	asidePause = time.Hour
)

// Foods asks the AI about foods in the recipes that Dogear doesn't know, in
// one request for those of one language. It comes after all imports that are
// due. asked is true if there may be more to ask.
func (w *Worker) Foods(ctx context.Context) (asked bool) {
	return w.aside(ctx, &w.foodsDue, &w.foodsNext, "foods", w.askFoods)
}

// aside makes a request that nobody waits for as for an import. due says
// whether there may be something to ask, and next is the earliest time.
func (w *Worker) aside(ctx context.Context, due *bool, next *time.Time, what string, ask func(context.Context) (bool, error)) (asked bool) {
	now := w.Now()
	if !*due || now.Before(w.paused) || now.Before(*next) {
		return false
	}
	asked, err := guarded(ctx, ask)
	var limit ai.LimitError
	switch {
	case err == nil:
		*due = asked
		return asked
	case ctx.Err() != nil: // the app stops, and asks at the next start
	case errors.As(err, &limit):
		w.limited(w.Logger, limit)
	default:
		*next = now.Add(asidePause)
		w.Logger.Warn("asking about "+what+" failed, trying again later", "err", err, "next", *next)
	}
	return false
}

// guarded turns a crash into an error. What is asked about comes from recipes,
// and one that can't be read must not stop the app, at each start again.
func guarded(ctx context.Context, ask func(context.Context) (bool, error)) (asked bool, err error) {
	defer func() {
		if x := recover(); x != nil {
			asked, err = false, fmt.Errorf("crash: %v\n%s", x, debug.Stack())
		}
	}()
	return ask(ctx)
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
	// They are sorted by language, and the next request has the others.
	language := needs[0].Language
	if other := slices.IndexFunc(needs, func(n nutrition.Need) bool { return n.Language != language }); other > 0 {
		needs = needs[:other]
	}
	needs = needs[:min(len(needs), maxFoods)]
	answers, usage, err := w.AI.Foods(ctx, lang.Of(language), nutrition.Questions(needs))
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
	w.Logger.Info("asked about foods", "language", language, "count", len(foods), "found", found, "tokens_in", usage.In, "tokens_out", usage.Out)
	return true, w.Store.SaveFoods(ctx, foods, w.Now())
}
