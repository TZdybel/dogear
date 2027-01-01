package importer

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/store"
)

var pages = store.NewImport{Photos: []string{"a.jpg", "b.jpg"}}

func TestPhotos(t *testing.T) {
	w := newWorld(t)
	w.texts = []any{recipeText}
	// The day's requests end between the two. The photos are not read again.
	w.answers = []any{ai.LimitError{Daily: true, Until: w.now.Add(time.Hour)}, good()}
	id := w.add(pages)
	i := w.step(id)
	w.want(i, store.Queued, AILimit)
	if i.SourceText != recipeText || i.Stage != store.StageRead {
		t.Errorf("the text is not kept: %q, stage %q", i.SourceText, i.Stage)
	}
	w.now = w.now.Add(2 * time.Hour)
	i = w.step(id)
	w.want(i, store.Ready, "")
	if w.lines(i) != "2 jajka, 200 g mąki" || i.Draft.Recipe.Sections[0].Ingredients[0].Source != store.Stated || i.Pasted || len(i.Photos) != 2 {
		t.Errorf("%s, %+v", w.lines(i), i)
	}
	if len(w.photos) != 1 || fmt.Sprintf("%s", w.photos[0]) != "[photo a.jpg photo b.jpg]" {
		t.Errorf("sent %s", w.photos)
	}
	if s := w.sources[1]; s.Kind != "photo" || s.Text != recipeText {
		t.Errorf("source %+v", s)
	}
}

func TestPhotosThatFail(t *testing.T) {
	refused := fmt.Errorf("%w: RECITATION", ai.ErrRefused)
	for name, c := range map[string]struct {
		photo  string
		texts  []any
		direct []any // answers to the request for the recipe itself
		status store.Status
		reason string
	}{
		"no text":      {"a.jpg", []any{""}, nil, store.NoRecipe, PhotoNoText},
		"unreadable":   {"a.jpg", []any{"[…]\n[…]"}, nil, store.NoRecipe, PhotoNoText},
		"refused":      {"a.jpg", []any{refused, refused}, []any{refused, refused}, store.Failed, PhotoRefused},
		"only a dish":  {"a.jpg", []any{refused, refused}, []any{&ai.Answer{}}, store.NoRecipe, ""},
		"no answer":    {"a.jpg", []any{ai.ErrUnusable, ai.ErrUnusable}, nil, store.Failed, AIUnusable},
		"wrong key":    {"a.jpg", []any{ai.ErrKey}, nil, store.Failed, AIKey},
		"deleted file": {"gone.jpg", nil, nil, store.Failed, PhotoLost},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.texts, w.answers = c.texts, c.direct
			id := w.add(store.NewImport{Photos: []string{c.photo}})
			w.want(w.step(id), c.status, c.reason)
			if len(w.texts) != 0 || len(w.answers) != 0 || len(w.sources) != len(c.direct) {
				t.Errorf("%d and %d answers left, %d requests for a recipe", len(w.texts), len(w.answers), len(w.sources))
			}
			// "Try again" reads the photos once more, and a text that someone typed
			// is used instead of them.
			if c.photo == "gone.jpg" {
				return
			}
			if err := w.st.StartImport(context.Background(), id, w.now); err != nil {
				t.Fatal(err)
			}
			w.texts, w.answers = []any{recipeText}, []any{good()}
			w.want(w.step(id), store.Ready, "")
			if err := w.st.StartImportFromText(context.Background(), id, recipeText, w.now); err != nil {
				t.Fatal(err)
			}
			w.answers = []any{good()}
			w.want(w.step(id), store.Ready, "")
			if s := w.sources[len(w.sources)-1]; s.Kind != "text" {
				t.Errorf("source %+v", s)
			}
		})
	}
}

// TestPhotosOfABook: the AI may not copy the page, but tells the recipe.
func TestPhotosOfABook(t *testing.T) {
	w := newWorld(t)
	refused := fmt.Errorf("%w: RECITATION", ai.ErrRefused)
	w.texts, w.answers = []any{refused, refused}, []any{good()}
	i := w.step(w.add(pages))
	w.want(i, store.Ready, "")
	if w.lines(i) != "2 jajka, 200 g mąki" || i.Draft.Recipe.Sections[0].Ingredients[0].Source != store.Stated || i.SourceText != "" || len(i.Photos) != 2 {
		t.Errorf("%s, %+v", w.lines(i), i)
	}
	if s := w.sources[0]; len(s.Photos) != 2 || s.Text != "" {
		t.Errorf("source %+v", s)
	}
}

// TestPhotosWaitForTheAI: reading photos is a request too, so a limit holds it up.
func TestPhotosWaitForTheAI(t *testing.T) {
	w := newWorld(t)
	w.texts = []any{ai.LimitError{Until: w.now.Add(time.Minute)}}
	first, second := w.add(pages), w.add(pages)
	w.want(w.step(first), store.Queued, AILimit)
	w.want(w.step(second), store.Queued, AILimit)
	if len(w.photos) != 1 {
		t.Errorf("%d requests during the pause", len(w.photos))
	}
	w.now = w.now.Add(2 * time.Minute)
	w.texts, w.answers = []any{recipeText}, []any{good()}
	w.step(first)
}
