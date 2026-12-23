package ai

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"

	"google.golang.org/genai"

	"github.com/TZdybel/dogear/internal/lang"
)

//go:embed rules_foods.txt
var foodRules string

// FoodQuestion is a food that Dogear doesn't know.
type FoodQuestion struct {
	ID   int
	Name string
	Unit string // "g", "ml" or a unit that is counted
}

// FoodAnswer is what the AI says about a food. Like Answer, it is not
// trusted: package nutrition checks it. nil: the AI doesn't know.
type FoodAnswer struct {
	ID      int      `json:"id"`
	Kcal    *float64 `json:"kcal"` // this and the next five: in 100 g
	Protein *float64 `json:"protein"`
	Fat     *float64 `json:"fat"`
	Carbs   *float64 `json:"carbs"`
	Alcohol *float64 `json:"alcohol"`
	Polyols *float64 `json:"polyols"`
	Grams   *float64 `json:"grams"` // weight of one unit
}

var foodTemplate = template.Must(template.New("rules_foods.txt").Parse(foodRules))

// FoodInstructions tells the AI how to answer questions about foods with names
// in one language. Its folder fills the places of the general rules.
func FoodInstructions(words *lang.Pack) string { return fill(words, foodTemplate) }

// Foods asks what is in some foods. Their names are in the language of words.
func (g *Gemini) Foods(ctx context.Context, words *lang.Pack, list []FoodQuestion) ([]FoodAnswer, Usage, error) {
	mark := rand.Text()
	var b strings.Builder
	fmt.Fprintf(&b, "<foods %s>\n", mark)
	for _, q := range list {
		fmt.Fprintf(&b, "%d. %s | %s\n", q.ID, clip(strings.Join(strings.Fields(q.Name), " "), 100), q.Unit)
	}
	fmt.Fprintf(&b, "</foods %s>\n", mark)
	text, used, err := g.send(ctx, genai.Text(b.String()), FoodInstructions(words), foodSchema(), textTime)
	if err != nil {
		return nil, used, err
	}
	var a struct {
		Foods []FoodAnswer `json:"foods"`
	}
	if json.Unmarshal([]byte(text), &a) != nil || len(a.Foods) == 0 {
		return nil, used, ErrUnusable
	}
	return a.Foods, used, nil
}

func foodSchema() map[string]any {
	type m = map[string]any
	fields, order := m{"id": m{"type": "integer"}}, []string{"id"}
	for _, name := range []string{"kcal", "protein", "fat", "carbs", "alcohol", "polyols", "grams"} {
		fields[name] = m{"type": []string{"number", "null"}}
		order = append(order, name)
	}
	one := m{"type": "object", "properties": fields, "required": order, "propertyOrdering": order}
	return m{"type": "object", "properties": m{"foods": m{"type": "array", "items": one}}, "required": []string{"foods"}}
}
