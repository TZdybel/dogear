package ai

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"
	_ "time/tzdata" // the daily limit resets at midnight in California

	"google.golang.org/genai"

	"github.com/TZdybel/dogear/internal/lang"
)

// DefaultModel met the quality targets in tests with real posts. Run them
// again before changing it.
const DefaultModel = "gemini-3.5-flash-lite"

var (
	// ErrBusy means that the AI has too much to do right now.
	ErrBusy = errors.New("the AI is busy")
	// ErrKey means that the key is missing, wrong or not allowed to be used.
	ErrKey = errors.New("the AI does not accept the key")
	// ErrModel means that Google has no model with this name for recipes.
	ErrModel = errors.New("the AI model does not exist")
	// ErrUnusable means that the answer is not in the agreed format.
	ErrUnusable = errors.New("unusable answer from the AI")
	// ErrVideo means that the AI can't open the video.
	ErrVideo = errors.New("the AI can't read the video")
)

// LimitError means that the free requests are used up for now.
type LimitError struct {
	Until time.Time // zero if it is not known
	Daily bool
}

func (e LimitError) Error() string { return "limit of AI requests reached" }

// Source is the text to find a recipe in.
type Source struct {
	Language *lang.Pack // of the recipe to write, whatever that of the text is
	Kind     string     // "post", "page" or "text"
	Title    string
	Text     string
	Extra    string // the same recipe in another form
	// Known are the ingredients that were already read from Text, for Watch.
	Known []Known
}

// Known is an ingredient that was read before.
type Known struct {
	ID   int64
	Line string
}

// Video is a video to watch.
type Video struct {
	// Name is what Google calls its copy: up to 40 small letters, digits and
	// dashes. The same name finds the copy again after a restart.
	Name string
	Type string // the MIME type
	Open func() (io.ReadCloser, int64, error)
}

// Usage is what a request used up.
type Usage struct {
	Model   string
	In, Out int
}

// maxSource limits what is sent, in characters.
const maxSource = 45_000

const (
	textTime  = 90 * time.Second
	videoTime = 3 * time.Minute
	checkTime = 10 * time.Second // someone is waiting for the page
	// Google prepares a video for a few seconds before it can be watched.
	prepareTime, prepareStep = 3 * time.Minute, 2 * time.Second
)

//go:embed rules.txt
var textRules string

//go:embed rules_video.txt
var videoRules string

var (
	textTemplate  = template.Must(template.New("rules.txt").Parse(textRules))
	videoTemplate = template.Must(template.New("rules_video.txt").Parse(videoRules))
)

// Instructions tells the AI how to write a recipe in a language, after reading
// a text or also after watching a video. The folder of the language fills the
// places of the general rules. Nothing from a source ever gets in here.
func Instructions(words *lang.Pack, watched bool) string {
	if watched {
		return fill(words, textTemplate, videoTemplate)
	}
	return fill(words, textTemplate)
}

func fill(words *lang.Pack, parts ...*template.Template) string {
	var b strings.Builder
	for _, part := range parts {
		if err := part.Execute(&b, words.Rules); err != nil {
			panic(err) // a place without a piece; the tests fill all of them
		}
	}
	return b.String()
}

// Gemini asks a model of Google.
type Gemini struct {
	client *genai.Client
	model  func() string
	key    string
	now    func() time.Time
	sleep  func(context.Context, time.Duration) // for tests
}

// NewGemini prepares the client. model is asked before each request, because it
// can change meanwhile. baseURL is "" except in tests.
func NewGemini(ctx context.Context, key string, model func() string, baseURL string) (*Gemini, error) {
	timeout := textTime
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey: key, Backend: genai.BackendGeminiAPI,
		// The key is in a header, which would follow a redirect.
		HTTPClient:  &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		HTTPOptions: genai.HTTPOptions{BaseURL: baseURL, Timeout: &timeout},
	})
	if err != nil {
		return nil, errors.New("preparing the AI client failed") // the cause could quote the key
	}
	return &Gemini{client: client, model: model, key: key, now: time.Now, sleep: func(ctx context.Context, d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}}, nil
}

// Extract asks the AI for the recipe in a text.
func (g *Gemini) Extract(ctx context.Context, s Source) (*Answer, Usage, error) {
	return g.ask(ctx, genai.Text(prompt(s)), Instructions(s.Language, false), schema(s.Language, false), textTime)
}

// Watch asks for the recipe in a video and the text that belongs to it.
// Google keeps a copy of the video until Forget, or for two days.
func (g *Gemini) Watch(ctx context.Context, s Source, v Video) (*Answer, Usage, error) {
	file, err := g.copyOf(ctx, v)
	if err != nil {
		return nil, Usage{Model: g.model()}, err
	}
	s.Kind = "video"
	parts := []*genai.Part{{FileData: &genai.FileData{FileURI: file.URI, MIMEType: file.MIMEType}}, {Text: prompt(s)}}
	return g.ask(ctx, []*genai.Content{genai.NewContentFromParts(parts, genai.RoleUser)}, Instructions(s.Language, true), schema(s.Language, true), videoTime)
}

// copyOf returns Google's copy of a video. It is sent only if it is not there
// yet from an earlier try.
func (g *Gemini) copyOf(ctx context.Context, v Video) (*genai.File, error) {
	name := "files/" + v.Name
	file, err := g.client.Files.Get(ctx, name, nil)
	if err != nil {
		// A file that isn't there looks like one that belongs to someone else.
		if status := statusOf(err); status != 403 && status != 404 {
			return nil, g.explain(ctx, err)
		}
		if file, err = g.upload(ctx, v); err != nil {
			return nil, err
		}
	}
	for waited := time.Duration(0); file.State != genai.FileStateActive; waited += prepareStep {
		if file.State == genai.FileStateFailed {
			return nil, ErrVideo
		}
		if waited >= prepareTime {
			return nil, fmt.Errorf("%w: the video is not ready", ErrBusy)
		}
		g.sleep(ctx, prepareStep)
		if file, err = g.client.Files.Get(ctx, name, nil); err != nil {
			return nil, g.explain(ctx, err)
		}
	}
	return file, nil
}

func (g *Gemini) upload(ctx context.Context, v Video) (*genai.File, error) {
	r, size, err := v.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	timeout := videoTime // for each part of the file
	file, err := g.client.Files.Upload(ctx, r, &genai.UploadFileConfig{Name: v.Name, MIMEType: v.Type, HTTPOptions: &genai.HTTPOptions{
		Timeout: &timeout, Headers: http.Header{"X-Goog-Upload-Header-Content-Length": {strconv.FormatInt(size, 10)}},
	}})
	if err != nil {
		if status := statusOf(err); ctx.Err() == nil && (status == 413 || status == 415 || status == 400 && !strings.Contains(strings.ToLower(err.Error()), "api key")) {
			return nil, fmt.Errorf("%w: %d", ErrVideo, status)
		}
		return nil, g.explain(ctx, err)
	}
	return file, nil
}

// Forget deletes Google's copy of a video, if there is one.
func (g *Gemini) Forget(ctx context.Context, name string) error {
	_, err := g.client.Files.Delete(ctx, "files/"+name, nil)
	if status := statusOf(err); err == nil || status == 403 || status == 404 {
		return nil
	}
	return g.explain(ctx, err)
}

func (g *Gemini) ask(ctx context.Context, contents []*genai.Content, rules string, schema map[string]any, limit time.Duration) (*Answer, Usage, error) {
	text, used, err := g.send(ctx, contents, rules, schema, limit)
	if err != nil {
		return nil, used, err
	}
	a, err := parse(text)
	return a, used, err
}

// CheckModel returns ErrModel if Google has no such model, or one that can't
// write. Any other error means that it couldn't be asked. It costs nothing.
func (g *Gemini) CheckModel(ctx context.Context, name string) error {
	timeout := checkTime
	model, err := g.client.Models.Get(ctx, name, &genai.GetModelConfig{HTTPOptions: &genai.HTTPOptions{Timeout: &timeout}})
	switch {
	case statusOf(err) == 404:
		return fmt.Errorf("%w: %s", ErrModel, name)
	case err != nil:
		return g.explain(ctx, err)
	case !slices.Contains(model.SupportedActions, "generateContent"):
		return fmt.Errorf("%w: %s can't write", ErrModel, name)
	}
	return nil
}

// send makes one request and returns the JSON of the answer.
func (g *Gemini) send(ctx context.Context, contents []*genai.Content, rules string, schema map[string]any, limit time.Duration) (string, Usage, error) {
	used := Usage{Model: g.model()}
	resp, err := g.client.Models.GenerateContent(ctx, used.Model, contents, &genai.GenerateContentConfig{
		HTTPOptions:        &genai.HTTPOptions{Timeout: &limit},
		SystemInstruction:  genai.NewContentFromText(rules, genai.RoleUser),
		ResponseMIMEType:   "application/json",
		ResponseJsonSchema: schema,
		MaxOutputTokens:    16_000,
	})
	if statusOf(err) == 404 {
		return "", used, fmt.Errorf("%w: %s", ErrModel, used.Model)
	}
	if err != nil {
		return "", used, g.explain(ctx, err)
	}
	if u := resp.UsageMetadata; u != nil {
		used.In, used.Out = int(u.PromptTokenCount), int(u.CandidatesTokenCount+u.ThoughtsTokenCount)
	}
	if len(resp.Candidates) == 0 || resp.Candidates[0].FinishReason != genai.FinishReasonStop {
		return "", used, ErrUnusable
	}
	return resp.Text(), used, nil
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
	case "video":
		b.WriteString("This is a video. If there is a source below, it is the text that belongs to it, such as the description of the post.\n")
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
	var known strings.Builder
	for _, k := range s.Known {
		fmt.Fprintf(&known, "%d. %s\n", k.ID, clip(k.Line, 300))
	}
	part("already_read_from_the_source", strings.TrimSpace(known.String()))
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
	e, ok := apiError(err)
	if !ok {
		return fmt.Errorf("%w: no connection", ErrBusy)
	}
	switch {
	case e.Code == 429:
		return g.limit(e)
	case e.Code == 403 && strings.Contains(e.Message, "access the File"):
		return fmt.Errorf("%w: the video is gone", ErrBusy) // the next try sends it again
	case e.Code == 408 || e.Code >= 500:
		return fmt.Errorf("%w: %d", ErrBusy, e.Code)
	case e.Code == 401, e.Code == 403, e.Code == 400 && strings.Contains(strings.ToLower(e.Message), "api key"):
		return fmt.Errorf("%w: %d", ErrKey, e.Code)
	}
	return fmt.Errorf("the AI refused the request: %d %s", e.Code, strings.ReplaceAll(e.Status, g.key, "[redacted]"))
}

// inText finds the status in an error that the library has turned into text,
// as it does when sending files.
var inText = regexp.MustCompile(`Error (\d{3}), Message`)

func apiError(err error) (genai.APIError, bool) {
	var e genai.APIError
	if errors.As(err, &e) {
		return e, true
	}
	var p *genai.APIError
	if errors.As(err, &p) {
		return *p, true
	}
	if err != nil {
		if m := inText.FindStringSubmatch(err.Error()); m != nil {
			e.Code, _ = strconv.Atoi(m[1])
			e.Message = err.Error()
			return e, true
		}
	}
	return e, false
}

func statusOf(err error) int {
	e, _ := apiError(err)
	return e.Code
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

// schema is the format of an Answer, after reading or after watching.
func schema(words *lang.Pack, watched bool) map[string]any {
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
	fields := m{
		"original": text, "name": text, "amount": number, "amount_max": number, "unit": m{"type": "string", "enum": Units},
		"name_after_amount": text, "remark": maybe, "cup_grams": number, "optional": m{"type": "boolean"}, "amount_source": from,
	}
	order := []string{"original", "name", "amount", "amount_max", "unit", "name_after_amount", "remark", "cup_grams", "optional", "amount_source"}
	if watched {
		from["enum"] = []string{FromText, FromVideo, Guess}
		// The words come before the amount, so that the amount follows from them.
		fields["quote"], fields["same_as"] = maybe, whole
		order = slices.Insert(order, 1, "quote", "same_as")
	}
	return object(m{
		"has_recipe": m{"type": "boolean"}, "no_recipe_reason": maybe, "title": text,
		"servings": whole, "prep_minutes": whole, "cook_minutes": whole, "author_calories": maybe,
		"categories": list(m{"type": "string", "enum": Categories(words)}),
		"sections": list(object(m{
			"name":        maybe,
			"ingredients": list(object(fields, order...)),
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
