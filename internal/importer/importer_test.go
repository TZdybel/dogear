package importer

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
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

	texts  []any      // string or error, one per request to read photos
	photos [][][]byte // those of each request

	videos    *video.Folder
	dir       string
	film      string // what a post's video holds
	videoErr  error
	downloads int
	watched   []ai.Video
	forgotten []string

	foods     [][]ai.FoodQuestion // one list per request
	foodWords []*lang.Pack        // the language of each request
	foodsErr  error
	onFoods   func()

	forms    [][]ai.FormQuestion // one list per request
	formsErr error

	language string // of the installation
	path     string // of the database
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

func (w *world) Video(_ context.Context, _ string, save func(io.Reader) error) error {
	w.downloads++
	if w.videoErr != nil {
		return w.videoErr
	}
	return save(strings.NewReader(w.film))
}

type pictures struct{}

func (pictures) Save([]byte) (string, error) { return "c.jpg", nil }

func (pictures) Read(name string) (io.ReadCloser, error) {
	if name == "gone.jpg" {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(strings.NewReader("photo " + name)), nil
}

func (w *world) Transcribe(_ context.Context, photos [][]byte) (string, ai.Usage, error) {
	w.photos = append(w.photos, photos)
	if len(w.texts) == 0 {
		w.t.Fatal("unexpected request to read photos")
	}
	next := w.texts[0]
	w.texts = w.texts[1:]
	used := ai.Usage{Model: "test", In: 1000, Out: 100}
	if err, bad := next.(error); bad {
		return "", used, err
	}
	return next.(string), used, nil
}

func (w *world) Watch(ctx context.Context, s ai.Source, v ai.Video) (*ai.Answer, ai.Usage, error) {
	r, size, err := v.Open()
	if err != nil {
		w.t.Fatalf("the video can't be opened: %v", err)
	}
	_ = r.Close()
	if size == 0 || v.Type != "video/mp4" || len(v.Name) > 40 {
		w.t.Errorf("video %+v of %d bytes", v, size)
	}
	w.watched = append(w.watched, v)
	s.Kind = "video"
	return w.Extract(ctx, s)
}

func (w *world) Forget(_ context.Context, name string) error {
	w.forgotten = append(w.forgotten, name)
	return nil
}

// left counts the videos that are still on the disk.
func (w *world) left() int {
	gone, err := w.videos.Sweep(nil, time.Now().Add(-100*time.Hour))
	if err != nil || len(gone) > 0 {
		w.t.Fatal(gone, err)
	}
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	return len(entries)
}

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
	path := filepath.Join(t.TempDir(), "dogear.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	w := &world{t: t, st: st, now: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC), pages: map[string]string{}, film: film, language: "pl", path: path, dir: filepath.Join(t.TempDir(), "videos")}
	if w.videos, err = video.Open(w.dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.videos.Close() })
	w.w = New(Worker{
		Store: st, Web: w, Social: w, AI: w, Pictures: pictures{}, Videos: w.videos, Language: func() *lang.Pack { return lang.Get(w.language) }, Logger: slog.New(slog.NewTextHandler(&w.log, nil)),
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

// exec changes the database behind the store's back, also while the worker writes: it
// waits for it as the store does. It can run in any goroutine, so it doesn't end the
// test if it fails.
func (w *world) exec(query string, args ...any) {
	w.t.Helper()
	db, err := sql.Open("sqlite", w.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		w.t.Error(err)
		return
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), query, args...); err != nil {
		w.t.Error(err)
	}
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

const film = "\x00\x00\x00\x18ftypisom and so on"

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
	// The same with a recipe, also in the trash.
	ctx := context.Background()
	recipe, err := w.st.SaveDraft(ctx, i.ID, &i.Draft.Recipe, w.now)
	if err != nil {
		t.Fatal(err)
	}
	saved := w.step(w.add(store.NewImport{SourceURL: "https://vm.tiktok.com/third"}))
	w.want(saved, store.Duplicate, "")
	if err := w.st.TrashRecipe(ctx, recipe, w.now); err != nil {
		t.Fatal(err)
	}
	trashed := w.step(w.add(store.NewImport{SourceURL: "https://vm.tiktok.com/fourth"}))
	w.want(trashed, store.Duplicate, "")
	if saved.RecipeID != recipe || trashed.TrashedID != recipe {
		t.Errorf("recipe %d, in the trash %d, want %d", saved.RecipeID, trashed.TrashedID, recipe)
	}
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
		"website without a time":  {site, noTime, store.Ready, ""},
		"text without a time":     {store.NewImport{Text: recipeText}, noTime, store.Ready, ""},
		"link with text":          {store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/5", Text: recipeText}, noTime, store.Ready, ""},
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

// gaps is a post whose text is not enough, and what its video adds.
func gaps() (post *Post, text, video *ai.Answer) {
	text = good()
	text.Sections[0].Ingredients[1].Amount, text.Sections[0].Ingredients[1].Original = ptr(100.0), "mąka"
	text.Sections[0].Ingredients[1].AmountSource = ai.Guess
	video = good()
	video.Title = "Coś innego"
	egg, flour := &video.Sections[0].Ingredients[0], &video.Sections[0].Ingredients[1]
	egg.Amount, egg.AmountSource, egg.Quote, egg.SameAs = ptr(3.0), ai.FromVideo, "trzy jajka", ptr(int64(1))
	flour.AmountSource, flour.Quote, flour.SameAs = ai.FromVideo, "dwieście gramów mąki", ptr(int64(2))
	return &Post{Title: "Naleśniki", Text: "Naleśniki. 2 jajka, mąka. Smaż 2 minuty."}, text, video
}

func ptr[T any](v T) *T { return &v }

// onlyText is how a draft looks when the video was not seen.
func (w *world) onlyText(i *store.Import, reason string) {
	w.t.Helper()
	w.want(i, store.Ready, reason)
	if i.Stage != store.StageWatch || i.Draft == nil || len(i.Draft.Recipe.Sections) == 0 || i.Draft.Recipe.Sections[0].Ingredients[1].Source != store.Guessed || len(i.Draft.Missing) == 0 {
		w.t.Errorf("draft from the text: stage %q, %+v", i.Stage, i.Draft)
	}
}

func TestVideo(t *testing.T) {
	t.Run("fills the gaps of the text", func(t *testing.T) {
		w := newWorld(t)
		post, text, video := gaps()
		w.post, w.answers = post, []any{text, video}
		i := w.step(w.add(tiktok))
		w.want(i, store.Ready, "")
		got := i.Draft.Recipe
		egg, flour := got.Sections[0].Ingredients[0], got.Sections[0].Ingredients[1]
		if got.Title != "Naleśniki" || *egg.Amount != 2 || egg.Source != store.Stated || *flour.Amount != 200 || flour.Source != store.FromVideo || flour.Quote != "dwieście gramów mąki" {
			t.Errorf("%+v", got)
		}
		if w.sources[1].Kind != "video" || w.sources[1].Text != post.Text || len(w.sources[1].Known) != 2 || w.sources[1].Known[0].ID != 1 || w.sources[1].Known[0].Line != "2 jajka" {
			t.Errorf("the AI was told %+v", w.sources[1])
		}
		if strings.Contains(i.SourceText, "dwieście") || i.Stage != store.StageWatched || i.Video != "" {
			t.Errorf("import %+v", i)
		}
		if w.left() != 0 || len(w.forgotten) != 1 || w.forgotten[0] != w.watched[0].Name {
			t.Errorf("%d videos left, forgotten %v", w.left(), w.forgotten)
		}
	})
	t.Run("not needed", func(t *testing.T) {
		w := newWorld(t)
		w.post, w.answers = &Post{Text: recipeText}, []any{good()}
		w.want(w.step(w.add(tiktok)), store.Ready, "")
		if w.downloads != 0 {
			t.Error("a video was downloaded for a complete text")
		}
	})
	t.Run("post without a text", func(t *testing.T) {
		w := newWorld(t)
		_, _, video := gaps()
		w.post, w.answers = &Post{Text: " \n"}, []any{video}
		i := w.step(w.add(tiktok))
		w.want(i, store.Ready, "")
		if i.Draft.Recipe.Sections[0].Ingredients[0].Source != store.FromVideo {
			t.Errorf("%+v", i.Draft)
		}
	})
	t.Run("no recipe anywhere", func(t *testing.T) {
		w := newWorld(t)
		none := &ai.Answer{Title: "Reklama"}
		w.post, w.answers = &Post{Title: "Catering", Text: "Zamów catering!"}, []any{none, none}
		i := w.step(w.add(tiktok))
		w.want(i, store.NoRecipe, NotInVideo)
		if i.Draft == nil || i.Draft.Recipe.Title == "" || len(i.Draft.Recipe.Sections) != 0 {
			t.Errorf("%+v", i.Draft)
		}
	})
	t.Run("waited since an earlier version", func(t *testing.T) {
		w := newWorld(t)
		_, text, video := gaps()
		w.post, w.answers = &Post{Text: "Naleśniki. 2 jajka, mąka."}, []any{text}
		w.videoErr = &Problem{Reason: Gone, Err: errors.New("x")}
		id := w.add(tiktok)
		w.onlyText(w.step(id), Gone)
		// A tap later, only the video is asked for.
		w.videoErr, w.answers = nil, []any{video}
		if err := w.st.StartVideo(context.Background(), id, w.now); err != nil {
			t.Fatal(err)
		}
		w.want(w.step(id), store.Ready, "")
		if w.reads != 1 || len(w.sources) != 2 {
			t.Errorf("%d reads, %d requests", w.reads, len(w.sources))
		}
	})
	t.Run("uploaded", func(t *testing.T) {
		w := newWorld(t)
		_, _, seen := gaps()
		w.answers = []any{seen}
		name, err := w.videos.Save(strings.NewReader(film))
		if err != nil {
			t.Fatal(err)
		}
		w.want(w.step(w.add(store.NewImport{Video: name})), store.Ready, "")
		// For a link whose post can't be read.
		w.postErr = &Problem{Reason: Login, Err: errors.New("x")}
		id := w.add(tiktok)
		w.want(w.step(id), store.Failed, Login)
		if name, err = w.videos.Save(strings.NewReader(film)); err != nil {
			t.Fatal(err)
		}
		if err := w.st.StartUpload(context.Background(), id, name, w.now); err != nil {
			t.Fatal(err)
		}
		w.answers = []any{seen}
		i := w.step(id)
		w.want(i, store.Ready, "")
		if i.SourceURL == "" || w.downloads != 0 || w.left() != 0 {
			t.Errorf("%+v, %d downloads, %d left", i, w.downloads, w.left())
		}
		// Pasted text and a video together.
		id = w.add(store.NewImport{Text: recipeText})
		w.answers = []any{ai.ErrUnusable, ai.ErrUnusable}
		w.want(w.step(id), store.Failed, AIUnusable)
		if name, err = w.videos.Save(strings.NewReader(film)); err != nil {
			t.Fatal(err)
		}
		if err := w.st.StartUpload(context.Background(), id, name, w.now); err != nil {
			t.Fatal(err)
		}
		w.answers = []any{good(), seen}
		w.want(w.step(id), store.Ready, "")
	})
}

func TestVideoFailures(t *testing.T) {
	blocked := &Problem{Reason: Blocked, Retry: true, Err: errors.New("403")}
	t.Run("blocked", func(t *testing.T) {
		for name, useful := range map[string]bool{"with a part of the recipe": true, "without": false} {
			w := newWorld(t)
			post, text, _ := gaps()
			if !useful {
				text = &ai.Answer{Title: "Obiad"}
			}
			w.post, w.answers, w.videoErr = post, []any{text}, blocked
			id := w.add(tiktok)
			for _, wait := range []time.Duration{time.Minute, 10 * time.Minute} {
				i := w.step(id)
				w.want(i, store.Queued, Blocked)
				if !i.NextAt.Equal(w.now.Add(wait)) {
					t.Errorf("%s: next at %v", name, i.NextAt)
				}
				w.now = w.now.Add(wait)
			}
			i := w.step(id)
			if useful {
				w.onlyText(i, Blocked)
			} else {
				w.want(i, store.Failed, Blocked)
			}
			if w.downloads != 3 || w.reads != 1 || len(w.sources) != 1 {
				t.Errorf("%s: %d downloads, %d reads, %d requests", name, w.downloads, w.reads, len(w.sources))
			}
		}
	})
	t.Run("no retry", func(t *testing.T) {
		for _, reason := range []string{Login, Private, Gone, NoVideo, VideoLong, VideoLarge} {
			w := newWorld(t)
			post, text, _ := gaps()
			w.post, w.answers, w.videoErr = post, []any{text}, &Problem{Reason: reason, Err: errors.New("x")}
			w.onlyText(w.step(w.add(tiktok)), reason)
		}
	})
	t.Run("not a video", func(t *testing.T) {
		w := newWorld(t)
		post, text, _ := gaps()
		w.post, w.answers, w.film = post, []any{text}, "<html>blocked</html>"
		w.onlyText(w.step(w.add(tiktok)), VideoUnreadable)
	})
	t.Run("the AI can't open it", func(t *testing.T) {
		w := newWorld(t)
		post, text, _ := gaps()
		w.post, w.answers = post, []any{text, ai.ErrVideo}
		w.onlyText(w.step(w.add(tiktok)), VideoUnreadable)
		if w.left() != 0 || len(w.forgotten) != 1 {
			t.Errorf("%d videos left, forgotten %v", w.left(), w.forgotten)
		}
	})
	t.Run("the disk is full", func(t *testing.T) {
		w := newWorld(t)
		post, text, _ := gaps()
		w.post, w.answers, w.videoErr = post, []any{text}, fmt.Errorf("saving: %w", video.ErrNoSpace)
		w.onlyText(w.step(w.add(tiktok)), NoSpace)
	})
	t.Run("the AI stays busy", func(t *testing.T) {
		w := newWorld(t)
		post, text, video := gaps()
		w.post, w.answers = post, []any{text, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, video}
		id := w.add(tiktok)
		w.want(w.step(id), store.Queued, AIBusy)
		if w.left() != 1 || len(w.forgotten) != 0 {
			t.Errorf("%d videos left, forgotten %v", w.left(), w.forgotten)
		}
		w.now = w.now.Add(busyPause + time.Second)
		w.want(w.step(id), store.Ready, "")
		if w.downloads != 1 || w.reads != 1 || w.left() != 0 || w.watched[0].Name != w.watched[4].Name {
			t.Errorf("%d downloads, %d reads, %d left", w.downloads, w.reads, w.left())
		}
	})
	t.Run("the AI limit", func(t *testing.T) {
		w := newWorld(t)
		post, text, video := gaps()
		until := w.now.Add(5 * time.Hour)
		w.post, w.answers = post, []any{text, ai.LimitError{Until: until}, video}
		id := w.add(tiktok)
		w.want(w.step(id), store.Queued, AILimit)
		w.now = until.Add(time.Second)
		w.want(w.step(id), store.Ready, "")
		if w.downloads != 1 {
			t.Errorf("%d downloads", w.downloads)
		}
	})
	t.Run("busy for a day", func(t *testing.T) {
		w := newWorld(t)
		post, text, _ := gaps()
		w.post, w.answers = post, []any{text, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy}
		id := w.add(tiktok)
		w.step(id)
		w.now = w.now.Add(25 * time.Hour)
		w.answers = []any{ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy}
		w.onlyText(w.step(id), AIBusy)
		if w.left() != 0 {
			t.Error("the video is still there")
		}
	})
	t.Run("a long queue before a busy AI", func(t *testing.T) {
		// Days of waiting for the daily limit don't count against an upload.
		w := newWorld(t)
		name, err := w.videos.Save(strings.NewReader(film))
		if err != nil {
			t.Fatal(err)
		}
		until := w.now.Add(30 * time.Hour)
		w.answers = []any{ai.LimitError{Until: until, Daily: true}, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy, ai.ErrBusy}
		id := w.add(store.NewImport{Video: name})
		w.want(w.step(id), store.Queued, AILimit)
		w.now = until.Add(time.Second)
		w.want(w.step(id), store.Queued, AIBusy)
		if w.left() != 1 {
			t.Error("the upload was deleted")
		}
	})
	t.Run("too long for the limit per minute", func(t *testing.T) {
		w := newWorld(t)
		name, err := w.videos.Save(strings.NewReader(film))
		if err != nil {
			t.Fatal(err)
		}
		id := w.add(store.NewImport{Video: name})
		other := w.add(store.NewImport{Text: recipeText})
		for n := range 40 {
			w.answers = []any{ai.LimitError{Until: w.now.Add(time.Minute)}}
			i := w.step(id)
			if i.Status == store.Failed {
				w.want(i, store.Failed, VideoLong)
				break
			}
			w.now = w.now.Add(time.Minute + time.Second)
			if n == 0 { // the others are not held up
				w.answers = []any{good()}
				w.want(w.step(other), store.Ready, "")
			}
			if n == 39 {
				t.Error("goes on for ever")
			}
		}
		if w.left() != 0 {
			t.Error("the video is still there")
		}
	})
	t.Run("the time for one import is up", func(t *testing.T) {
		w := newWorld(t)
		post, text, _ := gaps()
		ended, stop := context.WithCancel(context.Background())
		w.post, w.answers = post, []any{text, context.DeadlineExceeded}
		id := w.add(tiktok)
		w.onAI = func() {
			if len(w.sources) == 2 {
				stop()
			}
		}
		i, err := w.st.ClaimImport(context.Background(), w.now)
		if err != nil || i.ID != id {
			t.Fatal(err)
		}
		if _, p := w.w.try(ended, i); p == nil || p.Reason != AIBusy {
			t.Errorf("%+v", p)
		}
	})
	t.Run("saved while the video is watched", func(t *testing.T) {
		w := newWorld(t)
		post, text, seen := gaps()
		w.post, w.answers = post, []any{text, seen}
		id := w.add(tiktok)
		w.onAI = func() {
			if len(w.sources) != 2 {
				return
			}
			if _, err := w.st.SaveDraft(context.Background(), id, &store.Recipe{Title: "Moje", Language: "pl"}, w.now); err != nil {
				t.Error(err)
			}
		}
		i := w.step(id) // fails the test if Step returns an error
		if i.Status != store.Saved || w.left() != 0 || len(w.forgotten) != 1 {
			t.Errorf("%s, %d videos left, forgotten %v", i.Status, w.left(), w.forgotten)
		}
	})
	t.Run("answers without sense", func(t *testing.T) {
		w := newWorld(t)
		post, text, _ := gaps()
		w.post, w.answers = post, []any{text, ai.ErrUnusable, ai.ErrUnusable}
		w.onlyText(w.step(w.add(tiktok)), AIUnusable)
	})
	t.Run("upload lost", func(t *testing.T) {
		w := newWorld(t)
		w.want(w.step(w.add(store.NewImport{Video: strings.Repeat("a", 32) + ".mp4"})), store.Failed, VideoLost)
	})
	t.Run("download lost", func(t *testing.T) {
		w := newWorld(t)
		post, text, seen := gaps()
		w.post, w.answers = post, []any{text, ai.LimitError{Until: w.now.Add(time.Hour)}, seen}
		id := w.add(tiktok)
		i := w.step(id)
		if err := w.videos.Remove(i.Video); err != nil {
			t.Fatal(err)
		}
		w.now = w.now.Add(time.Hour + time.Second)
		w.want(w.step(id), store.Ready, "")
		if w.downloads != 2 {
			t.Errorf("%d downloads", w.downloads)
		}
	})
}

// TestLeftoverVideos: what a crash left behind is deleted at the start, here
// and at the AI's. A video that an import still needs is not.
func TestLeftoverVideos(t *testing.T) {
	w := newWorld(t)
	var names []string
	for range 2 {
		name, err := w.videos.Save(strings.NewReader(film))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	w.add(store.NewImport{Video: names[0]})
	w.w.SweepVideos(context.Background(), time.Now().Add(time.Second))
	if !w.videos.Has(names[0]) || w.videos.Has(names[1]) || len(w.forgotten) != 1 || w.forgotten[0] != remote(names[1]) {
		t.Errorf("forgotten %v", w.forgotten)
	}
}

// TestFailures goes through everything that can go wrong before the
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
		if !i.NextAt.Equal(until.Add(time.Second)) {
			t.Errorf("next at %v", i.NextAt)
		}
		w.want(w.step(b), store.Queued, AILimit) // no request for this one
		if len(w.sources) != 1 {
			t.Errorf("%d requests, want 1", len(w.sources))
		}
		w.now = until.Add(time.Second)
		w.want(w.step(b), store.Ready, "")
		w.want(w.step(a), store.Ready, "")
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
	t.Run("key or model refused", func(t *testing.T) {
		w := newWorld(t)
		w.answers = []any{ai.ErrKey, ai.ErrModel, errors.New("other")}
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Failed, AIKey)
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Failed, AIModel)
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

// TestRestartWhileWatching: the download and the first answer are not lost.
func TestRestartWhileWatching(t *testing.T) {
	w := newWorld(t)
	post, text, video := gaps()
	ctx, stop := context.WithCancel(context.Background())
	w.post, w.answers = post, []any{text, context.Canceled}
	w.onAI = func() {
		if len(w.sources) == 2 {
			stop()
		}
	}
	id := w.add(tiktok)
	if _, err := w.w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	i, _ := w.st.GetImport(context.Background(), id)
	w.want(i, store.Queued, "")
	if w.left() != 1 {
		t.Error("the video is gone")
	}
	w.onAI, w.answers = nil, []any{video}
	w.want(w.step(id), store.Ready, "")
	if w.downloads != 1 || w.reads != 1 || len(w.sources) != 3 || w.left() != 0 {
		t.Errorf("%d downloads, %d reads, %d requests, %d left", w.downloads, w.reads, len(w.sources), w.left())
	}
}

// inEnglish is gaps for an installation in English.
func inEnglish() (post *Post, text, video *ai.Answer) {
	post, text, video = gaps()
	for _, a := range []*ai.Answer{text, video} {
		a.Title = "Pancakes"
		egg, flour := &a.Sections[0].Ingredients[0], &a.Sections[0].Ingredients[1]
		egg.Name, egg.NameAfterAmount, flour.Name, flour.NameAfterAmount = "egg", "eggs", "flour", "flour"
		a.Steps = []ai.Step{{Text: "Whisk the eggs and flour, and let the batter rest. Fry the pancakes in a skillet for 2 minutes per side, until golden. Serve them warm.", Source: ai.FromText}}
	}
	return post, text, video
}

// lines are the ingredients of a draft as people see them.
func (w *world) lines(i *store.Import) string {
	w.t.Helper()
	if i.Draft == nil || len(i.Draft.Recipe.Sections) != 1 {
		w.t.Fatalf("draft %+v", i.Draft)
	}
	var out []string
	for _, ing := range i.Draft.Recipe.Sections[0].Ingredients {
		out = append(out, strings.ReplaceAll(w.w.Lines[i.Draft.Recipe.Language].String(ing.Parts), "\u00a0", " "))
	}
	return strings.Join(out, ", ")
}

// asked checks in which languages the AI was asked to write, one letter pair
// for each request.
func (w *world) asked(want string) {
	w.t.Helper()
	var got []string
	for _, s := range w.sources {
		got = append(got, s.Language.Code)
	}
	if strings.Join(got, " ") != want {
		w.t.Errorf("the AI was asked in %v, want %s", got, want)
	}
}

// TestLanguage: an import has one language from its text to its video, also if
// the setting changes in between.
func TestLanguage(t *testing.T) {
	const english, polish = "2 eggs, 200 g flour", "2 jajka, 200 g mąki"
	t.Run("English", func(t *testing.T) {
		w := newWorld(t)
		w.language = "en"
		post, text, video := inEnglish()
		w.post, w.answers = post, []any{text, video}
		i := w.step(w.add(tiktok))
		w.want(i, store.Ready, "")
		w.asked("en en")
		if i.Draft.Recipe.Language != "en" || w.lines(i) != english || w.sources[1].Known[0].Line != "2 eggs" {
			t.Errorf("%s, %+v", w.lines(i), i.Draft.Recipe)
		}
		// Pasted text and an uploaded video.
		_, text, video = inEnglish()
		w.answers = []any{text}
		i = w.step(w.add(store.NewImport{Text: recipeText}))
		w.want(i, store.Ready, "")
		name, err := w.videos.Save(strings.NewReader(film))
		if err != nil {
			t.Fatal(err)
		}
		w.answers = []any{video}
		up := w.step(w.add(store.NewImport{Video: name}))
		w.want(up, store.Ready, "")
		if i.Draft.Recipe.Language != "en" || up.Draft.Recipe.Language != "en" {
			t.Errorf("text in %s, video in %s", i.Draft.Recipe.Language, up.Draft.Recipe.Language)
		}
	})
	t.Run("changed while the text is read", func(t *testing.T) {
		w := newWorld(t)
		post, text, video := gaps()
		w.post, w.answers = post, []any{text, video}
		w.onAI = func() { w.language = "en" }
		id := w.add(tiktok)
		i := w.step(id)
		w.want(i, store.Ready, "")
		w.asked("pl pl")
		if i.Draft.Recipe.Language != "pl" || w.lines(i) != polish {
			t.Errorf("%s: %s", i.Draft.Recipe.Language, w.lines(i))
		}
		// Import again starts from the beginning, in the new language.
		if err := w.st.StartImport(context.Background(), id, w.now); err != nil {
			t.Fatal(err)
		}
		_, text, video = inEnglish()
		w.answers = []any{text, video}
		i = w.step(id)
		w.want(i, store.Ready, "")
		w.asked("pl pl en en")
		if i.Draft.Recipe.Language != "en" || w.lines(i) != english {
			t.Errorf("%s: %s", i.Draft.Recipe.Language, w.lines(i))
		}
	})
	t.Run("changed before the video, with a restart", func(t *testing.T) {
		w := newWorld(t)
		post, text, video := gaps()
		w.post, w.answers = post, []any{text, context.Canceled}
		ctx, stop := context.WithCancel(context.Background())
		w.onAI = func() {
			if len(w.sources) == 2 {
				stop()
			}
		}
		id := w.add(tiktok)
		w.w.Run(ctx) // returns because ctx ends
		w.language = "en"
		w.onAI, w.answers = nil, []any{video}
		w.w = New(*w.w) // as after a restart
		i := w.step(id)
		w.want(i, store.Ready, "")
		w.asked("pl pl pl")
		if i.Draft.Recipe.Language != "pl" || w.lines(i) != polish || w.sources[2].Known[0].Line != "2 jajka" {
			t.Errorf("%s: %s", i.Draft.Recipe.Language, w.lines(i))
		}
	})
	t.Run("changed while the import waits for the AI", func(t *testing.T) {
		w := newWorld(t)
		w.answers = []any{ai.LimitError{Until: w.now.Add(time.Hour)}}
		id := w.add(store.NewImport{Text: recipeText})
		w.want(w.step(id), store.Queued, AILimit)
		// Nothing was read yet, so nothing can be mixed.
		w.language, w.now = "en", w.now.Add(2*time.Hour)
		_, text, _ := inEnglish()
		w.answers = []any{text}
		i := w.step(id)
		w.want(i, store.Ready, "")
		w.asked("pl en")
		if i.Draft.Recipe.Language != "en" {
			t.Errorf("%+v", i.Draft.Recipe)
		}
	})
	t.Run("video without any text", func(t *testing.T) {
		w := newWorld(t)
		w.post, w.videoErr = &Post{Title: "Clip"}, &Problem{Reason: Gone, Err: errors.New("x")}
		id := w.add(tiktok)
		w.want(w.step(id), store.Failed, Gone)
		w.asked("")
		_, _, video := inEnglish()
		w.language, w.videoErr, w.answers = "en", nil, []any{video}
		if err := w.st.StartVideo(context.Background(), id, w.now); err != nil {
			t.Fatal(err)
		}
		i := w.step(id)
		w.want(i, store.Ready, "")
		w.asked("en")
		if i.Draft.Recipe.Language != "en" {
			t.Errorf("%+v", i.Draft.Recipe)
		}
	})
	t.Run("answer in the wrong language", func(t *testing.T) {
		w := newWorld(t)
		w.language = "en"
		_, text, _ := inEnglish()
		wrong := good()
		wrong.Steps = []ai.Step{{Text: strings.Repeat("Smaż naleśniki na złoty kolor z obu stron. ", 4), Source: ai.FromText}}
		w.answers = []any{wrong, text}
		i := w.step(w.add(store.NewImport{Text: recipeText}))
		w.want(i, store.Ready, "")
		if i.Draft.Recipe.Title != "Pancakes" {
			t.Errorf("%+v", i.Draft.Recipe)
		}
		w.answers = []any{wrong, wrong}
		w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Failed, AIUnusable)
	})
}

// TestDraftOfEarlierVersion: a draft that version 1.3.0 left waiting for its
// video is finished in Polish, although the interface is English by now.
func TestDraftOfEarlierVersion(t *testing.T) {
	w := newWorld(t)
	w.language = "en"
	id := w.add(store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1", PageURL: "https://www.tiktok.com/@a/video/1"})
	// As 1.3.0 wrote it.
	const stored = `{"recipe":{"title":"Naleśniki","language":"pl","categories":["breakfast"],"sections":[{"ingredients":[{"id":1,"amount":2,"name":"jajko","name_after_amount":"jajka","original":"2 jajka","source":"stated"},{"id":2,"amount":100,"unit":"g","name":"mąka","name_after_amount":"mąki","original":"mąka","source":"guessed"}]}],"steps":[{"id":3,"text":"Smaż 2 minuty."}]},"missing":["amounts"],"where":{"amounts":["mąka"]}}`
	w.exec("UPDATE imports SET status = 'needs_video', stage = 'watch', source_text = 'Naleśniki. 2 jajka, mąka. Smaż 2 minuty.', draft = ? WHERE id = ?", stored, id)
	if err := w.st.StartVideo(context.Background(), id, w.now); err != nil {
		t.Fatal(err)
	}
	_, _, video := gaps()
	w.answers = []any{video}
	i := w.step(id)
	w.want(i, store.Ready, "")
	w.asked("pl")
	if i.Draft.Recipe.Language != "pl" || w.lines(i) != "2 jajka, 200 g mąki" || i.Draft.Recipe.Sections[0].Ingredients[1].Source != store.FromVideo {
		t.Errorf("%s, %+v", w.lines(i), i.Draft.Recipe)
	}
}

// TestEveryReasonHasWords: nobody should ever read "reason_blocked".
func TestEveryReasonHasWords(t *testing.T) {
	for _, lang := range i18n.Languages() {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []string{Blocked, Unreachable, Refused, Private, Gone, Login, NotPage, Forbidden, NoText, NotInText,
			AIBusy, AILimit, AIKey, AIModel, AIFailed, AIUnusable, Internal, "interrupted",
			NoVideo, NotInVideo, VideoLong, VideoLarge, VideoUnreadable, VideoLost, NoSpace,
			PhotoNoText, PhotoRefused, PhotoLost} {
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
