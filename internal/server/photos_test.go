package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/store"
)

func aPhoto(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 60, 90)), nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// sendPhotos sends a form with fields and then files, as Android does.
func sendPhotos(t *testing.T, h http.Handler, path string, f url.Values, files ...string) *httptest.ResponseRecorder {
	t.Helper()
	kind, body := parts(t, func(w *multipart.Writer) error {
		for name, values := range f {
			for _, v := range values {
				if err := w.WriteField(name, v); err != nil {
					return err
				}
			}
		}
		for _, data := range files {
			part, err := w.CreateFormFile("photos", "../x.jpg")
			if err != nil {
				return err
			}
			if _, err := io.WriteString(part, data); err != nil {
				return err
			}
		}
		return nil
	})
	return post(h, path, kind, strings.NewReader(body), nil)
}

func newest(t *testing.T, st *store.Store) store.Import {
	t.Helper()
	all, err := st.ListImports(context.Background(), 1)
	if err != nil || len(all) == 0 {
		t.Fatal("no import", err)
	}
	return all[0]
}

func TestPhotos(t *testing.T) {
	st := openStore(t)
	woken := 0
	h := newTestServerWake(t, st, func() { woken++ })
	wantText(t, body(t, h, "/add", nil), `href="/photos"`)
	wantText(t, body(t, h, "/photos", nil), `action="/photos"`, `enctype="multipart/form-data"`, "Google", `data-most="5"`)

	photo := aPhoto(t)
	redirected(t, sendPhotos(t, h, "/photos", nil, photo, photo), "/review?added=1")
	if i := newest(t, st); len(i.Photos) != 2 || i.Status != store.Queued || i.Pasted || woken != 1 {
		t.Errorf("%+v, woken %d times", i, woken)
	}
	wantText(t, body(t, h, "/review", nil), "Photos of a recipe", smallCover(newest(t, st).Photos[0]))

	// Our script sends each photo by itself before.
	var sent struct{ Name, Small string }
	if err := json.Unmarshal(send(t, h, "/pictures", "page", photo, nil).Body.Bytes(), &sent); err != nil || sent.Small != smallCover(sent.Name) {
		t.Fatalf("%+v %v", sent, err)
	}
	redirected(t, sendPhotos(t, h, "/photos", url.Values{"photo": {sent.Name}}), "/review?added=2")

	gone := strings.Repeat("0", 32) + ".jpg"
	for name, c := range map[string]struct {
		names  []string
		files  []string
		status int
		want   string
	}{
		"nothing":       {nil, nil, http.StatusUnprocessableEntity, "No photo was chosen."},
		"not a photo":   {nil, []string{photo, "<html>"}, http.StatusUnsupportedMediaType, "It reads JPEG, PNG, WebP and HEIC."},
		"six files":     {nil, []string{photo, photo, photo, photo, photo, photo}, http.StatusUnprocessableEntity, "5 photos at most"},
		"six names":     {[]string{sent.Name, sent.Name, sent.Name, sent.Name, sent.Name, sent.Name}, nil, http.StatusUnprocessableEntity, "5 photos at most"},
		"a deleted one": {[]string{sent.Name, gone}, nil, http.StatusUnprocessableEntity, "no longer available"},
		"a strange one": {[]string{"../dogear.db"}, nil, http.StatusUnprocessableEntity, "no longer available"},
		"a large one":   {nil, []string{strings.Repeat("a", maxUpload+1)}, http.StatusRequestEntityTooLarge, "too large"},
	} {
		rec := sendPhotos(t, h, "/photos", url.Values{"photo": c.names}, c.files...)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d, want %d and %q", name, rec.Code, c.status, c.want)
		}
		if strings.Contains(rec.Body.String(), "dogear.db") || strings.Contains(rec.Body.String(), gone) {
			t.Errorf("%s: an unknown name is on the page", name)
		}
	}
	// What arrived is not lost.
	wantText(t, sendPhotos(t, h, "/photos", url.Values{"photo": {sent.Name, gone}}).Body.String(), `value="`+sent.Name+`"`)
	if i := newest(t, st); i.ID != 2 {
		t.Errorf("import %d was added", i.ID)
	}
}

func TestSharePhotos(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	photo := aPhoto(t)
	android := url.Values{"title": {"IMG_1.jpg"}, "text": {""}}
	redirected(t, sendPhotos(t, h, "/share", android, photo, photo), "/review?added=1")
	if i := newest(t, st); len(i.Photos) != 2 || i.SourceURL != "" {
		t.Errorf("%+v", i)
	}
	// Some apps add a small picture to a link. It may even be one that can't be read.
	link := url.Values{"text": {"Look https://e.com/a"}}
	redirected(t, sendPhotos(t, h, "/share", link, photo), "/review?added=2")
	redirected(t, sendPhotos(t, h, "/share", url.Values{"text": {"https://e.com/b"}}, "GIF89a"), "/review?added=3")
	if i := newest(t, st); len(i.Photos) != 0 || i.SourceURL != "https://e.com/b" {
		t.Errorf("%+v", i)
	}
	// All photos or none: one page less would be another recipe.
	rec := sendPhotos(t, h, "/share", android, photo, "GIF89a")
	wantText(t, rec.Body.String(), "It reads JPEG, PNG, WebP and HEIC.", `href="/photos"`)
	said(t, sendPhotos(t, h, "/share", url.Values{"answer": {"text"}}, photo, photo, photo, photo, photo, photo),
		http.StatusUnprocessableEntity, "One recipe can have 5 photos at most.")
	if i := newest(t, st); i.ID != 3 {
		t.Errorf("import %d was added", i.ID)
	}
}

func TestPhotosWithoutKey(t *testing.T) {
	st := openStore(t)
	h := newTestServerWith(t, st)
	page := body(t, h, "/photos", nil)
	wantText(t, page, "Gemini API key")
	if strings.Contains(page, `name="photos"`) || strings.Contains(body(t, h, "/add", nil), `href="/photos"`) {
		t.Error("photos are offered without a key")
	}
	for _, path := range []string{"/photos", "/share"} {
		if rec := sendPhotos(t, h, path, nil, aPhoto(t)); rec.Code != http.StatusConflict {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	// A link is still saved, with a photo or without.
	redirected(t, sendPhotos(t, h, "/share", url.Values{"text": {"https://e.com/a"}}, aPhoto(t)), "/review?added=1")
}

// photoDraft is a draft from two photos.
func photoDraft(t *testing.T, st *store.Store, h http.Handler, r store.Result) store.Import {
	t.Helper()
	ctx := context.Background()
	redirected(t, sendPhotos(t, h, "/photos", nil, aPhoto(t), aPhoto(t)), "/review?added=1")
	i, err := st.ClaimImport(ctx, now.AddDate(1, 0, 0))
	if err != nil || i == nil {
		t.Fatal("not claimed", err)
	}
	if r.Status != store.Queued {
		if err := st.SaveImportText(ctx, i.ID, "mąka 200 g", store.Result{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.FinishImport(ctx, i.ID, r); err != nil {
		t.Fatal(err)
	}
	return newest(t, st)
}

func TestPhotoDraft(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	i := photoDraft(t, st, h, store.Result{Status: store.Ready, Draft: cake()})
	page := body(t, h, importAddress(i.ID), nil)
	wantText(t, page, `id="page-photos"`, `src="`+cover(i.Photos[0])+`"`, `src="`+cover(i.Photos[1])+`"`, "Compare the amounts with them.", "mąka 200 g")
	wantText(t, body(t, h, importAddress(i.ID)+"/text", nil), `id="page-photos"`, "mąka 200 g")
	if list := body(t, h, "/review", nil); strings.Contains(list, importAddress(i.ID)+"/video") {
		t.Error("a video is offered for photos")
	}
}

func TestCopyWithPhotos(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		before store.Result
		after  store.Status
		lost   store.Status // if the photos are broken in the copy
	}{
		"draft":   {store.Result{Status: store.Ready, Draft: cake()}, store.Ready, store.Ready},
		"refused": {store.Result{Status: store.Failed, Reason: "photo_refused"}, store.Failed, store.Failed},
		"waiting": {store.Result{Status: store.Queued}, store.Received, store.Failed},
	} {
		t.Run(name, func(t *testing.T) {
			from := openStore(t)
			h := newTestServerWake(t, from, func() {})
			photoDraft(t, from, h, c.before)
			export := do(h, "GET", "/export", nil, nil).Body.String()
			files := unpack(t, export)
			if len(files) != 3 {
				t.Fatalf("%d files in the copy", len(files))
			}

			to := openStore(t)
			empty := newTestServerWake(t, to, func() {})
			wantCounts(t, load(t, empty, export), "0", "1", "0")
			i := newest(t, to)
			if i.Status != c.after || len(i.Photos) != 2 || i.Uploaded || i.Pasted || i.Stage != "" {
				t.Errorf("%+v", i)
			}
			for _, photo := range i.Photos {
				if rec := do(empty, "GET", cover(photo), nil, nil); rec.Code != http.StatusOK {
					t.Errorf("photo: %d", rec.Code)
				}
			}
			body(t, empty, "/review", nil)
			if c.after == store.Received {
				if err := to.StartImport(ctx, i.ID, now); err != nil {
					t.Error(err)
				}
			}

			for file := range files {
				if strings.HasPrefix(file, "pictures/") {
					files[file] = "broken"
					break
				}
			}
			to = openStore(t)
			empty = newTestServerWake(t, to, func() {})
			load(t, empty, pack(t, files))
			if i := newest(t, to); i.Status != c.lost || len(i.Photos) != 0 {
				t.Errorf("with a broken photo: %+v", i)
			}
			body(t, empty, "/review", nil)
		})
	}
}
