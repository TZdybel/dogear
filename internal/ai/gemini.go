package ai

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata" // the daily limit resets at midnight in California

	"google.golang.org/genai"
)

// DefaultModel met the quality targets in tests with real posts. Run them
// again before changing it.
const DefaultModel = "gemini-3.5-flash-lite"

var (
	// ErrBusy means that the AI has too much to do right now.
	ErrBusy = errors.New("the AI is busy")
	// ErrKey means that the key is missing, wrong or not allowed to be used.
	ErrKey = errors.New("the AI does not accept the key")
	// ErrUnusable means that the answer is not in the agreed format.
	ErrUnusable = errors.New("unusable answer from the AI")
)

// LimitError means that the free requests are used up for now.
type LimitError struct {
	Until time.Time // zero if it is not known
	Daily bool
}

func (e LimitError) Error() string { return "limit of AI requests reached" }

// Source is the text to find a recipe in.
type Source struct {
	Kind  string // "post", "page" or "text"
	Title string
	Text  string
	Extra string // the same recipe in another form
}

// Usage is what a request used up.
type Usage struct {
	Model   string
	In, Out int
}

// maxSource limits what is sent, in characters.
const maxSource = 45_000

//go:embed rules.txt
var rules string

// Gemini asks a model of Google.
type Gemini struct {
	client *genai.Client
	model  string
	key    string
	now    func() time.Time
}

// NewGemini prepares the client. baseURL is "" except in tests.
func NewGemini(ctx context.Context, key, model, baseURL string) (*Gemini, error) {
	timeout := 90 * time.Second
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey: key, Backend: genai.BackendGeminiAPI,
		// The key is in a header, which would follow a redirect.
		HTTPClient:  &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		HTTPOptions: genai.HTTPOptions{BaseURL: baseURL, Timeout: &timeout},
	})
	if err != nil {
		return nil, errors.New("preparing the AI client failed") // the cause could quote the key
	}
	return &Gemini{client: client, model: model, key: key, now: time.Now}, nil
}

// Extract asks the AI for the recipe in a text.
func (g *Gemini) Extract(ctx context.Context, s Source) (*Answer, Usage, error) {
	used := Usage{Model: g.model}
	resp, err := g.client.Models.GenerateContent(ctx, g.model, genai.Text(prompt(s)), &genai.GenerateContentConfig{
		SystemInstruction:  genai.NewContentFromText(rules, genai.RoleUser),
		ResponseMIMEType:   "application/json",
		ResponseJsonSchema: schema(),
		MaxOutputTokens:    16_000,
	})
	if err != nil {
		return nil, used, g.explain(ctx, err)
	}
	if u := resp.UsageMetadata; u != nil {
		used.In, used.Out = int(u.PromptTokenCount), int(u.CandidatesTokenCount+u.ThoughtsTokenCount)
	}
	if len(resp.Candidates) == 0 || resp.Candidates[0].FinishReason != genai.FinishReasonStop {
		return nil, used, ErrUnusable
	}
	a, err := parse(resp.Text())
	return a, used, err
}

func parse(text string) (*Answer, error) {
	var a Answer
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		return nil, ErrUnusable
	}
	if a.HasRecipe && strings.TrimSpace(a.Title) == "" {
		return nil, ErrUnusable
	}
	return &a, nil
}

// prompt wraps the source in a marker that its author can't know, so that
// text in it can't pretend to come after the source.
func prompt(s Source) string {
	mark := rand.Text()
	var b strings.Builder
	switch s.Kind {
	case "post":
		b.WriteString("This is the description of a post with a video. You can't see the video.\n")
	case "page":
		b.WriteString("This is the text of a web page. It may hold menus, comments and other recipes: read only the main recipe.\n")
	default:
		b.WriteString("This is a text that someone pasted.\n")
	}
	part := func(name, text string) {
		if text != "" {
			fmt.Fprintf(&b, "\n<%s %s>\n%s\n</%s %s>\n", name, mark, text, name, mark)
		}
	}
	part("title", clip(s.Title, 300))
	part("source", clip(s.Text, maxSource/2))
	part("more_of_the_same_source", clip(s.Extra, maxSource/2))
	return b.String()
}

func clip(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}

// explain turns an error of the library into one of ours. Google's text can
// quote the key, so it goes no further than this.
func (g *Gemini) explain(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var e genai.APIError
	if !errors.As(err, &e) {
		var p *genai.APIError
		if !errors.As(err, &p) {
			return fmt.Errorf("%w: no connection", ErrBusy)
		}
		e = *p
	}
	switch {
	case e.Code == 429:
		return g.limit(e)
	case e.Code == 408 || e.Code >= 500:
		return fmt.Errorf("%w: %d", ErrBusy, e.Code)
	case e.Code == 401, e.Code == 403, e.Code == 400 && strings.Contains(strings.ToLower(e.Message), "api key"):
		return fmt.Errorf("%w: %d", ErrKey, e.Code)
	}
	return fmt.Errorf("the AI refused the request: %d %s", e.Code, strings.ReplaceAll(e.Status, g.key, "[redacted]"))
}

// limit reads from the details which limit it is and when to come back.
func (g *Gemini) limit(e genai.APIError) error {
	out := LimitError{}
	for _, d := range e.Details {
		if s, ok := d["retryDelay"].(string); ok {
			if wait, err := time.ParseDuration(s); err == nil && wait > 0 && wait < 25*time.Hour {
				out.Until = g.now().Add(wait + time.Second)
			}
		}
		violations, _ := d["violations"].([]any)
		for _, v := range violations {
			if m, ok := v.(map[string]any); ok && strings.Contains(fmt.Sprint(m["quotaId"]), "PerDay") {
				out.Daily = true
			}
		}
	}
	if out.Daily {
		out.Until = nextReset(g.now())
	}
	return out
}

// nextReset is shortly after the next midnight in California.
func nextReset(now time.Time) time.Time {
	zone, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		return now.Add(24 * time.Hour)
	}
	y, m, d := now.In(zone).Date()
	return time.Date(y, m, d+1, 0, 2, 0, 0, zone)
}

// schema is the format of an Answer.
func schema() map[string]any {
	type m = map[string]any
	object := func(fields m, order ...string) m {
		return m{"type": "object", "properties": fields, "required": order, "propertyOrdering": order}
	}
	list := func(items m) m { return m{"type": "array", "items": items} }
	text := m{"type": "string"}
	maybe := m{"type": []string{"string", "null"}}
	number := m{"type": []string{"number", "null"}}
	whole := m{"type": []string{"integer", "null"}}
	from := m{"type": "string", "enum": []string{FromText, Guess}}
	return object(m{
		"has_recipe": m{"type": "boolean"}, "no_recipe_reason": maybe, "title": text,
		"servings": whole, "prep_minutes": whole, "cook_minutes": whole, "author_calories": maybe,
		"categories": list(m{"type": "string", "enum": Categories}),
		"sections": list(object(m{
			"name": maybe,
			"ingredients": list(object(m{
				"original": text, "name": text, "amount": number, "amount_max": number, "unit": m{"type": "string", "enum": Units},
				"name_after_amount": text, "remark": maybe, "cup_grams": number, "optional": m{"type": "boolean"}, "amount_source": from,
			}, "original", "name", "amount", "amount_max", "unit", "name_after_amount", "remark", "cup_grams", "optional", "amount_source")),
		}, "name", "ingredients")),
		"steps":   list(object(m{"text": text, "source": from}, "text", "source")),
		"missing": list(object(m{"what": m{"type": "string", "enum": Missing}, "where": text}, "what", "where")),
	}, "has_recipe", "no_recipe_reason", "title", "servings", "prep_minutes", "cook_minutes", "author_calories", "categories", "sections", "steps", "missing")
}

// Wait returns how long to wait before trying again after ErrBusy, or ok =
// false after the last try.
func Wait(try int) (wait time.Duration, ok bool) {
	if try < 0 || try > 2 {
		return 0, false
	}
	return time.Duration(math.Round(float64(try+1)*20)) * time.Second, true
}
