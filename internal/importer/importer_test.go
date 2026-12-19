package importer

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/store"
)

// world stands in for everything outside the app.
type world struct {
	t     *testing.T
	st    *store.Store
	w     *Worker
	now   time.Time
	log   bytes.Buffer
	slept []time.Duration

	pages   map[string]string // address → page; an address may follow after "→ "
	post    *Post
	postErr error
	reads   int
	answers []any // *ai.Answer or error, one per request
	sources []ai.Source
	onAI    func()
}

func (w *world) Get(_ context.Context, link string, _ int64) (*fetch.File, error) {
	page, ok := w.pages[link]
	if !ok {
		return nil, fetch.StatusError{Code: 404}
	}
	switch page {
	case "403":
		return nil, fetch.StatusError{Code: 403}
	case "502":
		return nil, fetch.StatusError{Code: 502}
	case "inside":
		return nil, fetch.ErrForbiddenAddress
	case "panic":
		panic("broken page")
	}
	at := link
	if to, rest, ok := strings.Cut(page, "→ "); ok {
		at, page = to, rest
	}
	return &fetch.File{URL: at, Type: "text/html", Data: []byte(page)}, nil
}

func (w *world) Resolve(_ context.Context, link string) (string, error) {
	if strings.Contains(link, "vm.tiktok.com") {
		return "https://www.tiktok.com/@a/video/1", nil
	}
	return link, nil
}

func (w *world) Read(context.Context, string) (*Post, error) {
	w.reads++
	if w.postErr != nil {
		return nil, w.postErr
	}
	p := *w.post
	return &p, nil
}

func (w *world) Save([]byte) (string, error) { return "c.jpg", nil }

func (w *world) Extract(_ context.Context, s ai.Source) (*ai.Answer, ai.Usage, error) {
	w.sources = append(w.sources, s)
	if w.onAI != nil {
		w.onAI()
	}
	if len(w.answers) == 0 {
		w.t.Fatal("unexpected request to the AI")
	}
	next := w.answers[0]
	w.answers = w.answers[1:]
	used := ai.Usage{Model: "test", In: 10, Out: 1}
	if err, bad := next.(error); bad {
		return nil, used, err
	}
	return next.(*ai.Answer), used, nil
}

func newWorld(t *testing.T) *world {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, st: st, now: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC), pages: map[string]string{}}
	w.w = New(Worker{
		Store: st, Web: w, Social: w, AI: w, Pictures: w, Words: tr, Logger: slog.New(slog.NewTextHandler(&w.log, nil)),
		Now:   func() time.Time { return w.now },
		Sleep: func(_ context.Context, d time.Duration) bool { w.slept = append(w.slept, d); return true },
	})
	return w
}

func (w *world) add(n store.NewImport) int64 {
	w.t.Helper()
	id, _, err := w.st.AddImport(context.Background(), n, w.now)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

// step does one import and returns how it stands then.
func (w *world) step(id int64) *store.Import {
	w.t.Helper()
	if _, err := w.w.Step(context.Background()); err != nil {
		w.t.Fatal(err)
	}
	i, err := w.st.GetImport(context.Background(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return i
}

func (w *world) want(i *store.Import, status store.Status, reason string) {
	w.t.Helper()
	if i.Status != status || i.Reason != reason {
		w.t.Errorf("import is %s %q, want %s %q\n%s", i.Status, i.Reason, status, reason, w.log.String())
	}
}

const recipeText = "Naleśniki. 2 jajka, 200 g mąki. Smaż 2 minuty."

func good() *ai.Answer {
	two, flour := 2.0, 200.0
	return &ai.Answer{HasRecipe: true, Title: "Naleśniki", Categories: []string{"breakfast"},
		Sections: []ai.Section{{Ingredients: []ai.Ingredient{
			{Original: "2 jajka", Name: "jajko", NameAfterAmount: "jajka", Amount: &two, Unit: "piece", AmountSource: ai.FromText},
			{Original: "200 g mąki", Name: "mąka", NameAfterAmount: "mąki", Amount: &flour, Unit: "g", AmountSource: ai.FromText},
		}}},
		Steps: []ai.Step{{Text: "Smaż 2 minuty.", Source: ai.FromText}},
	}
}

var (
	tiktok = store.NewImport{SourceURL: "https://vm.tiktok.com/x", PageURL: "https://vm.tiktok.com/x"}
	site   = store.NewImport{SourceURL: "https://e.com/a?utm_source=x", PageURL: "https://e.com/a"}
	html   = `<title>Naleśniki</title><meta property="og:image" content="https://e.com/c.jpg"><p>` + recipeText
)

func TestPost(t *testing.T) {
	w := newWorld(t)
	w.post = &Post{Title: "Naleśniki!", Author: "ola", Text: recipeText, Image: "https://cdn/x.jpg"}
	w.pages["https://cdn/x.jpg"] = "picture"
	w.answers = []any{good()}
	i := w.step(w.add(tiktok))
	w.want(i, store.Ready, "")
	if i.PageURL != "https://www.tiktok.com/@a/video/1" || i.Cover != "c.jpg" || i.Author != "ola" || i.SourceText != recipeText || i.Draft.Recipe.Title != "Naleśniki" {
		t.Errorf("%+v", i)
	}
	if w.sources[0].Kind != "post" {
		t.Errorf("source %+v", w.sources[0])
	}

	// The same post by its long address: nothing is downloaded again.
	reads := w.reads
	long := w.add(store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1"})
	if long != i.ID || w.reads != reads {
		t.Errorf("import %d, want %d", long, i.ID)
	}
	// By another short link it is only known after following it.
	w.want(w.step(w.add(store.NewImport{SourceURL: "https://vm.tiktok.com/other"})), store.Duplicate, "")
	if w.reads != 1 {
		t.Errorf("the post was downloaded %d times", w.reads)
	}
}

func TestDuplicateAfterRedirect(t *testing.T) {
	w := newWorld(t)
	w.pages["https://e.com/a"] = html
	w.pages["https://e.com/c.jpg"] = "picture"
	w.pages["https://sho.rt/1"] = "https://e.com/a?fbclid=1→ " + html
	w.answers = []any{good()}
	first := w.step(w.add(site))
	w.want(first, store.Ready, "")
	if w.sources[0].Kind != "page" {
		t.Errorf("source %+v", w.sources[0])
	}
	w.want(w.step(w.add(store.NewImport{SourceURL: "https://sho.rt/1"})), store.Duplicate, "")
	if n, _ := w.st.CountOpenImports(context.Background()); n != 1 {
		t.Errorf("%d open imports, want 1", n)
	}
}

func TestIncomplete(t *testing.T) {
	noTime := good()
	noTime.Missing = []ai.Gap{{What: "time", Where: "smażenie"}}
	none := &ai.Answer{Title: "Reklama"}
	for name, c := range map[string]struct {
		add    store.NewImport
		answer *ai.Answer
		status store.Status
		reason string
	}{
		"post without a time":     {tiktok, noTime, store.NeedsVideo, ""},
		"website without a time":  {site, noTime, store.Ready, ""},
		"text without a time":     {store.NewImport{Text: recipeText}, noTime, store.Ready, ""},
		"link with text":          {store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/5", Text: recipeText}, noTime, store.Ready, ""},
		"post without a recipe":   {tiktok, none, store.NoRecipe, NotInText},
		"page without a recipe":   {site, none, store.NoRecipe, ""},
		"only the name of a dish": {site, &ai.Answer{HasRecipe: true, Title: "Zupa"}, store.NoRecipe, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.post = &Post{Title: "x", Text: recipeText}
			w.pages["https://e.com/a"] = html
			w.answers = []any{c.answer}
			i := w.step(w.add(c.add))
			w.want(i, c.status, c.reason)
			if i.Draft == nil || i.Draft.Recipe.Title == "" {
				t.Error("nothing to save as an idea")
			}
		})
	}
}

// TestFailures goes through the table in PRD 10.2, as far as it needs no
// video.
func TestFailures(t *testing.T) {
	blocked := &Problem{Reason: Blocked, Retry: true, Err: errors.New("429")}
	t.Run("platform blocks", func(t *testing.T) {
		w := newWorld(t)
		w.postErr = blocked
		id := w.add(tiktok)
		for n, wait := range []time.Duration{time.Minute, 10 * time.Minute} {
			i := w.step(id)
			w.want(i, store.Queued, Blocked)
			if !i.NextAt.Equal(w.now.Add(wait)) {
				t.Errorf("try %d: next at %v", n, i.NextAt)
			}
			if worked, _ := w.w.Step(context.Background()); worked {
				t.Error("tried again too early")
			}
			w.now = w.now.Add(wait)
		}
		w.want(w.step(id), store.Failed, Blocked)
		if w.reads != 3 {
			t.Errorf("%d tries, want 3", w.reads)
		}
	})
	t.Run("no retry", func(t *testing.T) {
		for _, reason := range []string{Login, Private, Gone} {
			w := newWorld(t)
			w.postErr = &Problem{Reason: reason, Err: errors.New("x")}
			i := w.step(w.add(tiktok))
			w.want(i, store.Failed, reason)
			if i.SourceURL == "" {
				t.Error("the link is gone")
			}
		}
	})
	t.Run("no description", func(t *testing.T) {
		w := newWorld(t)
		w.post = &Post{Text: " \n"}
		w.want(w.step(w.add(tiktok)), store.Failed, NoText)
	})
	t.Run("website", func(t *testing.T) {
		for page, reason := range map[string]string{"403": Refused, "": NotPage, "inside": Forbidden, "panic": Internal} {
			w := newWorld(t)
			w.pages["https://e.com/a"] = page
			w.want(w.step(w.add(site)), store.Failed, reason)
		}
		w := newWorld(t)
		w.want(w.step(w.add(site)), store.Failed, Gone)
		w.pages["https://e.com/b"] = "502"
		w.want(w.step(w.add(store.NewImport{SourceURL: "https://e.com/b"})), store.Queued, Unreachable)
	})
	t.Run("AI busy", func(t *testing.T) {
		w := newWorld(t)
		w.answers = []any{ai.ErrBusy, ai.ErrBusy, good()}
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Ready, "")
		if len(w.slept) != 2 || w.slept[0] != 20*time.Second || w.slept[1] != 40*time.Second {
			t.Errorf("waited %v", w.slept)
		}
	})
	t.Run("AI stays busy", func(t *testing.T) {
		w := newWorld(t)
		w.post = &Post{Text: recipeText}
		w.answers = []any{ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, good()}
		id := w.add(tiktok)
		w.want(w.step(id), store.Queued, AIBusy)
		w.pages["https://e.com/a"] = html
		next := w.add(site)
		waiting := w.step(next)
		w.want(waiting, store.Queued, AIBusy) // without asking the AI, but already read
		if waiting.Title != "Naleśniki" || waiting.SourceText == "" {
			t.Errorf("not read while the AI is busy: %+v", waiting)
		}
		if len(w.sources) != 4 {
			t.Errorf("%d requests, want 4", len(w.sources))
		}
		if err := w.st.RemoveImport(context.Background(), next, w.now); err != nil {
			t.Fatal(err)
		}
		w.now = w.now.Add(busyPause + time.Second)
		w.want(w.step(id), store.Ready, "")
		if w.reads != 1 {
			t.Errorf("the post was downloaded %d times", w.reads)
		}
		// The pause grows, but not for ever.
		id = w.add(store.NewImport{Text: recipeText})
		for _, pause := range []time.Duration{3 * time.Minute, 6 * time.Minute, 12 * time.Minute, 24 * time.Minute, 30 * time.Minute, 30 * time.Minute} {
			w.answers = []any{ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy}
			if i := w.step(id); !i.NextAt.Equal(w.now.Add(pause + time.Second)) {
				t.Errorf("paused for %v, want %v", i.NextAt.Sub(w.now), pause)
			}
			w.now = w.now.Add(pause + time.Second)
		}
		w.answers = []any{ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy}
		w.now = w.now.Add(25 * time.Hour)
		w.want(w.step(id), store.Failed, AIBusy)
	})
	t.Run("one text keeps the AI busy", func(t *testing.T) {
		w := newWorld(t)
		bad, fine := w.add(store.NewImport{Text: recipeText}), w.add(store.NewImport{Text: recipeText})
		w.answers = []any{ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, good()}
		w.want(w.step(bad), store.Queued, AIBusy)
		w.want(w.step(fine), store.Queued, AIBusy)
		w.now = w.now.Add(time.Hour)
		w.want(w.step(fine), store.Ready, "") // before the bad one
	})
	t.Run("AI limit", func(t *testing.T) {
		w := newWorld(t)
		until := w.now.Add(5 * time.Hour)
		w.answers = []any{ai.LimitError{Until: until, Daily: true}, good(), good()}
		a, b := w.add(store.NewImport{Text: recipeText}), w.add(store.NewImport{Text: recipeText})
		i := w.step(a)
		w.want(i, store.Queued, AILimit)
		if !i.NextAt.Equal(until) {
			t.Errorf("next at %v", i.NextAt)
		}
		w.want(w.step(b), store.Queued, AILimit) // no request for this one
		if len(w.sources) != 1 {
			t.Errorf("%d requests, want 1", len(w.sources))
		}
		w.now = until
		w.want(w.step(a), store.Ready, "")
		w.want(w.step(b), store.Ready, "")
	})
	t.Run("AI answer unusable", func(t *testing.T) {
		w := newWorld(t)
		w.answers = []any{ai.ErrUnusable, good()}
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Ready, "")
		w.answers = []any{ai.ErrUnusable, ai.ErrUnusable}
		i := w.step(w.add(store.NewImport{Text: recipeText}))
		w.want(i, store.Failed, AIUnusable)
		if i.SourceText != recipeText {
			t.Error("the original text is gone")
		}
	})
	t.Run("steps not translated", func(t *testing.T) {
		english := good()
		english.Steps = []ai.Step{{Text: strings.Repeat("Fry the pancakes until golden brown. ", 5), Source: ai.FromText}}
		w := newWorld(t)
		w.answers = []any{english, good()}
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Ready, "")
		w.answers = []any{english, english}
		i := w.step(w.add(store.NewImport{Text: recipeText}))
		w.want(i, store.Failed, AIUnusable)
		if i.Draft == nil || len(i.Draft.Recipe.Sections) == 0 {
			t.Error("the rest of the draft is gone")
		}
	})
	t.Run("key refused", func(t *testing.T) {
		w := newWorld(t)
		w.answers = []any{ai.ErrKey, errors.New("other")}
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Failed, AIKey)
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Failed, AIFailed)
	})
}

// TestRestart stops the worker in the middle of a request. The import must
// go back into the queue and be finished after the start.
func TestRestart(t *testing.T) {
	w := newWorld(t)
	w.post = &Post{Text: recipeText}
	ctx, stop := context.WithCancel(context.Background())
	w.onAI = stop
	w.answers = []any{context.Canceled}
	id := w.add(tiktok)
	w.w.Run(ctx) // returns because ctx ends
	i, err := w.st.GetImport(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	w.want(i, store.Queued, "")

	ctx, stop = context.WithCancel(context.Background())
	defer stop()
	w.onAI = nil
	w.answers = []any{good()}
	done := make(chan struct{})
	go func() { w.w.Run(ctx); close(done) }()
	for range 500 {
		if i, _ = w.st.GetImport(context.Background(), id); i.Status == store.Ready {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-done
	w.want(i, store.Ready, "")
	if w.reads != 1 {
		t.Errorf("the post was downloaded %d times", w.reads)
	}
}

// TestEveryReasonHasWords: nobody should ever read "reason_blocked".
func TestEveryReasonHasWords(t *testing.T) {
	for _, lang := range i18n.Supported {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []string{Blocked, Unreachable, Refused, Private, Gone, Login, NotPage, Forbidden, NoText, NotInText,
			AIBusy, AILimit, AIKey, AIFailed, AIUnusable, Internal, "interrupted"} {
			if id := "reason_" + r; tr.T(id) == id {
				t.Errorf("%s has no text for %s", lang, id)
			}
		}
		for _, m := range ai.Missing {
			if id := "missing_" + m; tr.T(id) == id {
				t.Errorf("%s has no text for %s", lang, id)
			}
		}
	}
}
