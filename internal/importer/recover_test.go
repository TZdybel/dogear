package importer

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/store"
)

// run lets the worker run by itself until done says so. It works on the real
// clock, because Run waits on it.
func (w *world) run(done func() bool) {
	w.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		w.w.Run(ctx)
	}()
	for until := time.Now().Add(10 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(until) {
			w.t.Error("the worker did not get there")
			break
		}
		w.w.Wake()
	}
	cancel()
	<-ended
}

func (w *world) status(id int64) store.Status {
	i, err := w.st.GetImport(context.Background(), id)
	if err != nil {
		w.t.Error(err)
		return ""
	}
	return i.Status
}

// fullDisk makes the database refuse every result of an import.
const fullDisk = `CREATE TRIGGER full BEFORE UPDATE ON imports WHEN OLD.status = 'working' BEGIN SELECT RAISE(ABORT, 'disk full'); END`

// TestResultNotStored: an import whose result could not be written starts again
// by itself, and its video is still there.
func TestResultNotStored(t *testing.T) {
	w := newWorld(t)
	name, err := w.videos.Save(strings.NewReader(film))
	if err != nil {
		t.Fatal(err)
	}
	w.answers = []any{good(), good()}
	id := w.add(store.NewImport{Video: name})
	w.exec(fullDisk)
	asked := 0
	w.onAI = func() {
		if asked++; asked == 2 && w.status(id) != store.Working {
			t.Errorf("import is %s", w.status(id))
		}
	}
	w.w.Step(context.Background()) //nolint:errcheck // the error is the point
	if w.status(id) != store.Working || w.left() != 1 {
		t.Fatalf("import is %s with %d videos", w.status(id), w.left())
	}
	w.exec(`DROP TRIGGER full`)
	w.run(func() bool { return w.status(id) == store.Ready })
	if asked != 2 || w.left() != 0 {
		t.Errorf("asked %d times, %d videos are left", asked, w.left())
	}
}

// TestRunRecovers is the same while the worker goes on running.
func TestRunRecovers(t *testing.T) {
	w := newWorld(t)
	w.answers = []any{good(), good(), good(), good()}
	id := w.add(store.NewImport{Text: recipeText})
	w.exec(fullDisk)
	stored := make(chan struct{})
	go func() {
		defer close(stored)
		time.Sleep(200 * time.Millisecond)
		w.exec(`DROP TRIGGER full`)
	}()
	w.run(func() bool { return w.status(id) == store.Ready })
	<-stored
}

// TestCrashAside: a crash in a question that nobody waits for must not end the
// app, and imports go on.
func TestCrashAside(t *testing.T) {
	w := newWorld(t)
	w.cook("twaróg")
	w.onFoods = func() { panic("broken food") }
	w.answers = []any{good()}
	w.w.foodsDue = true
	if w.w.Foods(context.Background()) {
		t.Error("asks again at once after a crash")
	}
	if !strings.Contains(w.log.String(), "broken food") {
		t.Errorf("not in the log: %s", w.log.String())
	}
	asked := len(w.foods)
	w.w.foodsDue = true
	if w.w.Foods(context.Background()); len(w.foods) != asked {
		t.Error("asked again within the hour")
	}
	w.want(w.step(w.add(store.NewImport{Text: recipeText})), store.Ready, "")
}
