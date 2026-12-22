package ingredient_test

import (
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/nutrition"
)

// The tests use the real weights of cups. Package nutrition needs the one that
// is tested, so only a file outside of it can bring both together.
func init() { ingredient.RealCups = nutrition.TypedCup }
