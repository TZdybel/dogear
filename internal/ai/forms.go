package ai

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/genai"
)

//go:embed rules_forms.txt
var formRules string

// FormQuestion is the name of an ingredient whose forms after other
// numbers Dogear doesn't know.
type FormQuestion struct {
	ID       int
	Phrase   string
	Language string    // of the name, such as "pl"
	Follows  float64   // the number the phrase follows in a recipe
	Numbers  []float64 // to give a form for each
}

// FormAnswer is what the AI says about a name: one form for each number of
// the question, in their order. Like Answer, it is not trusted: package
// ingredient checks it. nil: the AI doesn't know.
type FormAnswer struct {
	ID    int      `json:"id"`
	Forms []string `json:"forms"`
}

// Forms asks how some names change after numbers.
func (g *Gemini) Forms(ctx context.Context, list []FormQuestion) ([]FormAnswer, Usage, error) {
	mark := rand.Text()
	var b strings.Builder
	fmt.Fprintf(&b, "<names %s>\n", mark)
	for _, q := range list {
		numbers := make([]string, len(q.Numbers))
		for i, n := range q.Numbers {
			numbers[i] = strconv.FormatFloat(n, 'f', -1, 64)
		}
		fmt.Fprintf(&b, "%d. %s | %s | follows %s | forms after: %s\n", q.ID, clip(strings.Join(strings.Fields(q.Phrase), " "), 100),
			q.Language, strconv.FormatFloat(q.Follows, 'f', -1, 64), strings.Join(numbers, ", "))
	}
	fmt.Fprintf(&b, "</names %s>\n", mark)
	text, used, err := g.send(ctx, genai.Text(b.String()), formRules, formSchema(), textTime)
	if err != nil {
		return nil, used, err
	}
	var a struct {
		Names []FormAnswer `json:"names"`
	}
	if json.Unmarshal([]byte(text), &a) != nil || len(a.Names) == 0 {
		return nil, used, ErrUnusable
	}
	return a.Names, used, nil
}

func formSchema() map[string]any {
	type m = map[string]any
	one := m{
		"type": "object",
		"properties": m{
			"id":    m{"type": "integer"},
			"forms": m{"type": []string{"array", "null"}, "items": m{"type": "string"}},
		},
		"required":         []string{"id", "forms"},
		"propertyOrdering": []string{"id", "forms"},
	}
	return m{"type": "object", "properties": m{"names": m{"type": "array", "items": one}}, "required": []string{"names"}}
}
