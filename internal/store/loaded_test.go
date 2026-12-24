package store

import (
	"context"
	"testing"
	"time"
)

// TestMoments: every loaded recipe gets a moment of its own, and what the other
// app didn't say comes from the recipe, not from the clock.
func TestMoments(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	now := time.Date(2026, 12, 24, 12, 0, 0, 5e8, time.UTC)
	exact := time.Date(2024, 5, 1, 10, 20, 30, 123_456_789, time.UTC)
	trashed, err := s.CreateRecipe(ctx, &Recipe{Title: "Old", Language: "en"}, exact)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TrashRecipe(ctx, trashed, now); err != nil {
		t.Fatal(err)
	}
	day, second := time.Date(2024, 5, 2, 0, 0, 0, 0, time.UTC), time.Date(2024, 5, 3, 1, 2, 3, 0, time.UTC)
	recipes := []Recipe{
		{Title: "one in the trash has it", CreatedAt: exact},
		{Title: "day", CreatedAt: day},
		{Title: "another day", CreatedAt: day},
		{Title: "day", SourceURL: "https://e.com/", CreatedAt: day},
		{Title: "second", CreatedAt: second},
		{Title: "another second", CreatedAt: second.In(time.FixedZone("", 7200))},
		{Title: "none"},
		{Title: "none 2"},
		{Title: "future", CreatedAt: now.Add(time.Hour)},
		{Title: "long ago", CreatedAt: time.Date(1969, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	add := func(s *Store) []time.Time {
		for i := range recipes {
			recipes[i].Language = "en"
		}
		if n, err := s.AddRecipes(ctx, recipes, now); err != nil || n != len(recipes) {
			t.Fatal(n, err)
		}
		if n, err := s.AddRecipes(ctx, recipes, now); err != nil || n != 0 {
			t.Fatal("added twice:", n, err)
		}
		var out []time.Time
		ids, err := s.AllRecipes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			r, err := s.GetAnyRecipe(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, r.CreatedAt)
		}
		return out
	}
	got := add(s)[1:] // without the old one
	seen := map[time.Time]bool{}
	for i, at := range got {
		if seen[at] {
			t.Errorf("%s: %s is there twice", recipes[i].Title, at)
		}
		seen[at] = true
	}
	if want := exact.Truncate(time.Millisecond).Add(time.Millisecond); !got[0].Equal(want) {
		t.Errorf("next to the one in the trash: %s, want %s", got[0], want)
	}
	for _, at := range got[1:4] {
		if at.Before(day) || !at.Before(day.AddDate(0, 0, 1)) || at.Sub(day) < time.Second {
			t.Errorf("a day became %s", at)
		}
	}
	for _, at := range got[4:6] {
		if !at.Truncate(time.Second).Equal(second) {
			t.Errorf("a second became %s", at)
		}
	}
	for i, at := range got[6:] {
		if want := now.Add(-time.Duration(i) * time.Millisecond); !at.Equal(want) {
			t.Errorf("%s: %s, want %s", recipes[6+i].Title, at, want)
		}
	}
	// The same in another Dogear.
	for i, at := range add(open(t))[1:6] {
		if !at.Equal(got[1+i]) {
			t.Errorf("%s: %s there and %s here", recipes[1+i].Title, at, got[1+i])
		}
	}
}
