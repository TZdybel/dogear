package server

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

// TestDatabaseFails: when the database can't be used, every page says so in plain
// words, and nobody is told that something was saved.
func TestDatabaseFails(t *testing.T) {
	st := openStore(t)
	dir := filepath.Join(t.TempDir(), "videos")
	films, err := video.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = films.Close() })
	var log bytes.Buffer
	set := openSettings(t, st, settings.Options{})
	h := newTestServerOptions(t, st, func(o *Options) {
		o.Wake, o.Videos, o.Settings, o.Logger = func() {}, films, set, slog.New(slog.NewTextHandler(&log, nil))
	})
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	link, recipe := url.Values{"link": {"https://example.com/a"}, "text": {strings.Repeat("a recipe ", 20)}}, url.Values{"title": {"Soup"}}
	for _, c := range []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodGet, "/", nil},
		{http.MethodGet, "/review", nil},
		{http.MethodGet, "/review/1", nil},
		{http.MethodPost, "/review/1", recipe},
		{http.MethodPost, "/review/1/import", url.Values{}},
		{http.MethodGet, "/review/1/text", nil},
		{http.MethodPost, "/review/1/text", link},
		{http.MethodPost, "/review/1/watch", url.Values{}},
		{http.MethodGet, "/review/1/video", nil},
		{http.MethodPost, "/review/videos", url.Values{}},
		{http.MethodPost, "/review/1/remove", url.Values{}},
		{http.MethodPost, "/review/1/restore", url.Values{}},
		{http.MethodPost, "/links", link},
		{http.MethodPost, "/share", link},
		{http.MethodPost, "/recipes", recipe},
		{http.MethodGet, "/recipes/1", nil},
		{http.MethodPost, "/recipes/1", recipe},
		{http.MethodGet, "/recipes/1/edit", nil},
		{http.MethodGet, "/recipes/1/shopping", nil},
		{http.MethodPost, "/recipes/1/rating", url.Values{"rating": {"8"}}},
		{http.MethodPost, "/recipes/1/notes", url.Values{"notes": {"x"}}},
		{http.MethodPost, "/recipes/1/trash", url.Values{}},
		{http.MethodPost, "/recipes/1/restore", url.Values{}},
		{http.MethodGet, "/trash", nil},
		{http.MethodGet, "/export", nil},
		{http.MethodPost, "/settings", url.Values{"language": {"pl"}}},
	} {
		log.Reset()
		rec := do(h, c.method, c.path, c.form, nil)
		if rec.Code != http.StatusInternalServerError || !strings.Contains(log.String(), "database is closed") {
			t.Errorf("%s %s: %d, log %q", c.method, c.path, rec.Code, log.String())
		}
		if strings.Contains(rec.Body.String(), "database") {
			t.Errorf("%s %s shows the cause: %s", c.method, c.path, rec.Body)
		}
	}

	// An upload that can't be noted down leaves no file behind.
	if rec := send(t, h, "/videos", "video", "\x00\x00\x00\x18ftypisom and so on", nil); rec.Code != http.StatusInternalServerError {
		t.Errorf("upload: %d %s", rec.Code, rec.Body)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v (%v)", left, err)
	}
}

// TestCleanUpFails: without the list of pictures in use, none is deleted.
func TestCleanUpFails(t *testing.T) {
	st := openStore(t)
	dir := filepath.Join(t.TempDir(), "pictures")
	pics, err := picture.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pics.Close() }()
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 9, 9)), nil); err != nil {
		t.Fatal(err)
	}
	name, err := pics.Save(photo.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	CleanUp(context.Background(), st, pics, time.Now().AddDate(1, 0, 0), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if !pics.Exists(name) {
		t.Error("a picture was deleted that could be in use")
	}
}

// TestStartRemoveRestore goes through what can be done with a link.
func TestStartRemoveRestore(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	woken := 0
	h := newTestServerWake(t, st, func() { woken++ })
	id, _, err := st.AddImport(ctx, store.NewImport{SourceURL: "https://example.com/a", Wait: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		do, to  string
		status  store.Status
		removed bool
	}{
		{"import", "/review?started=1", store.Queued, false},
		{"remove", "/review?removed=1", store.Queued, true},
		{"remove", "/review?removed=1", store.Queued, true}, // a second tap
		{"restore", "/review?highlight=1", store.Queued, false},
	} {
		rec := do(h, http.MethodPost, importAddress(id)+"/"+c.do, url.Values{}, nil)
		i, err := st.GetImport(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != c.to || i.Status != c.status || i.RemovedAt.IsZero() == c.removed {
			t.Errorf("%s: %d to %s, import %+v", c.do, rec.Code, rec.Header().Get("Location"), i)
		}
	}
	if woken != 2 {
		t.Errorf("the worker was woken %d times, want 2", woken)
	}
}
