package server

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

const film = "\x00\x00\x00\x18ftypisom and so on"

// form is a request body with one file, as a browser sends it.
func form(t *testing.T, field, content string) (kind string, body []byte) {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	w, err := m.CreateFormFile(field, "../../etc/passwd")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(w, content)
	_ = m.Close()
	return m.FormDataContentType(), b.Bytes()
}

func send(t *testing.T, h http.Handler, path, field, content string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	kind, body := form(t, field, content)
	req := httptest.NewRequest("POST", path, bytes.NewReader(body))
	req.Host = domain
	req.Header.Set("Content-Type", kind)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var script = map[string]string{"Accept": "text/plain"}

func TestUpload(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	woken := 0
	h := newTestServerWake(t, st, func() { woken++ })
	id := finished(t, st, store.NewImport{SourceURL: "https://www.tiktok.com/@a/video/1", PageURL: "https://www.tiktok.com/@a/video/1"}, "", store.Result{Status: store.Failed, Reason: "login"})
	at := importAddress(id) + "/video"
	wantText(t, body(t, h, "/review", nil), `href="`+at+`"`)
	wantText(t, body(t, h, at, nil), `enctype="multipart/form-data"`, `action="`+at+`"`, "200 MB", "Google", "https://www.tiktok.com/@a/video/1")

	rec := send(t, h, at, "video", film, nil)
	if rec.Header().Get("Location") != "/review?started=1" || woken != 1 {
		t.Fatalf("%d %s, woken %d times: %s", rec.Code, rec.Header().Get("Location"), woken, rec.Body)
	}
	i, err := st.GetImport(ctx, id)
	if err != nil || i.Status != store.Queued || !i.Uploaded || i.SourceURL == "" || video.Type(i.Video) != "video/mp4" {
		t.Errorf("%+v %v", i, err)
	}

	// Without a link, from the "Add" page.
	wantText(t, body(t, h, "/add", nil), `action="/videos"`)
	if rec = send(t, h, "/videos", "video", film, script); rec.Header().Get("Location") != "/review?added=2" {
		t.Errorf("%d %s", rec.Code, rec.Header().Get("Location"))
	}
	wantText(t, body(t, h, "/review", nil), "Uploaded video")

	// What goes wrong is said in words, to the script and on a page.
	for name, c := range map[string]struct {
		field, content, want string
		code                 int
	}{
		"a photo":    {"video", "\xff\xd8\xff\xe0 a photo, not a film", "not a video that Dogear knows", 415},
		"a web page": {"video", "<html>film.mp4</html>", "not a video that Dogear knows", 415},
		"nothing":    {"other", film, "No video was chosen", 400},
	} {
		for _, headers := range []map[string]string{script, nil} {
			rec := send(t, h, "/videos", c.field, c.content, headers)
			if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) || strings.Contains(rec.Body.String(), "<main") != (headers == nil) {
				t.Errorf("%s: %d %.200s", name, rec.Code, rec.Body)
			}
		}
	}

	// An import that runs right now is left alone.
	if _, err := st.ClaimImport(ctx, now); err != nil {
		t.Fatal(err)
	}
	if rec = send(t, h, at, "video", film, script); rec.Code != http.StatusConflict {
		t.Errorf("upload into a running import: %d", rec.Code)
	}
	if rec = send(t, h, "/review/99/video", "video", film, script); rec.Code != http.StatusNotFound {
		t.Errorf("unknown import: %d", rec.Code)
	}
	// The checks for other websites and hosts count here too.
	if rec = send(t, h, "/videos", "video", film, map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
		t.Errorf("from another website: %d", rec.Code)
	}
	if rec = send(t, newTestServerWith(t, openStore(t)), "/videos", "video", film, script); rec.Code != http.StatusConflict {
		t.Errorf("without a key: %d", rec.Code)
	}
	// Other forms did not become larger.
	if rec = send(t, h, "/links", "link", strings.Repeat("x", maxBody+1), nil); rec.Code < 400 {
		t.Errorf("a large form: %d", rec.Code)
	}
}

// TestUploadForSavedRecipe: a link whose recipe is in the cookbook keeps it.
func TestUploadForSavedRecipe(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	kept := finished(t, st, store.NewImport{SourceURL: "https://e.com/gotowe"}, "", store.Result{Status: store.Ready, Draft: cake()})
	if _, err := st.SaveDraft(ctx, kept, &cake().Recipe, now); err != nil {
		t.Fatal(err)
	}
	rec := send(t, h, importAddress(kept)+"/video", "video", film, script)
	if k, _ := st.GetImport(ctx, kept); rec.Code != http.StatusConflict || k.RecipeID == 0 || k.Status != store.Saved {
		t.Errorf("upload for a saved recipe: %d %+v", rec.Code, k)
	}
}

// TestSlowUpload talks to a real server whose time limits are much shorter
// than the upload takes.
func TestSlowUpload(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	s := httptest.NewUnstartedServer(h)
	s.Config.ReadTimeout, s.Config.WriteTimeout = 300*time.Millisecond, 300*time.Millisecond
	s.Start()
	defer s.Close()
	kind, body := form(t, "video", film+strings.Repeat("x", 5000))
	request := func(length int) net.Conn {
		conn, err := net.Dial("tcp", strings.TrimPrefix(s.URL, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		_, _ = io.WriteString(conn, "POST /videos HTTP/1.1\r\nHost: "+domain+"\r\nConnection: close\r\nContent-Type: "+kind+"\r\nContent-Length: "+strconv.Itoa(length)+"\r\n\r\n")
		return conn
	}

	conn := request(len(body))
	for part := range 5 {
		size := len(body) / 5
		end := (part + 1) * size
		if part == 4 {
			end = len(body)
		}
		if _, err := conn.Write(body[part*size : end]); err != nil {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
	}
	answer, _ := io.ReadAll(conn)
	_ = conn.Close()
	if !strings.Contains(string(answer), "Location: /review?added=1") {
		t.Errorf("slow upload: %.300s", answer)
	}

	// A phone that goes away halfway leaves nothing behind.
	conn = request(len(body))
	_, _ = conn.Write(body[:len(body)/2])
	_ = conn.Close()
	// Too large is refused before anything is sent.
	conn = request(video.Limit + formRoom + 1)
	answer, _ = io.ReadAll(conn)
	_ = conn.Close()
	if !strings.Contains(string(answer), "413") {
		t.Errorf("too large: %.100s", answer)
	}
	if list, _ := st.ListImports(context.Background(), 10); len(list) != 1 {
		t.Errorf("%d imports, want 1", len(list))
	}
}

func TestVideoList(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	link := func(n int) store.NewImport {
		at := "https://www.tiktok.com/@a/video/" + strconv.Itoa(n)
		return store.NewImport{SourceURL: at, PageURL: at}
	}
	short := cake()
	short.Missing, short.Where = []string{"time"}, map[string][]string{"time": {"pieczenie ciasta"}}
	waiting := finished(t, st, link(1), "a", store.Result{Status: store.NeedsVideo, Stage: store.StageWatch, Draft: short})
	old := finished(t, st, link(2), "a", store.Result{Status: store.NoRecipe, Reason: "not_in_text", Stage: store.StageWatch, Draft: &store.Draft{}})
	unchecked := finished(t, st, link(3), "a", store.Result{Status: store.Ready, Reason: "blocked", Stage: store.StageWatch, Draft: short})
	failed := finished(t, st, link(4), "a", store.Result{Status: store.Failed, Reason: "gone", Stage: store.StageWatch, Draft: &store.Draft{}})
	page := body(t, h, "/review", nil)
	wantText(t, page, "Waiting for their video: 2.", `action="/review/videos"`, "The video was not checked.", "The description is not enough")
	for _, id := range []int64{waiting, old, unchecked, failed} {
		wantText(t, page, `action="`+importAddress(id)+`/watch"`, `href="`+importAddress(id)+`/video"`)
	}
	wantText(t, body(t, h, importAddress(unchecked), nil), "The video was not checked.", "Missing: time (pieczenie ciasta)")

	// Nothing starts without a tap, and the first tap starts only one.
	if i, _ := st.ClaimImport(ctx, now); i != nil {
		t.Fatalf("import %d started by itself", i.ID)
	}
	do(h, "POST", importAddress(unchecked)+"/watch", nil, nil)
	if i, _ := st.ClaimImport(ctx, now); i == nil || i.ID != unchecked || i.Draft == nil {
		t.Errorf("after a tap: %+v", i)
	}
	// The one that runs is at the top, the others stay newest first.
	for _, headers := range []map[string]string{nil, htmx} {
		page = body(t, h, "/review", headers)
		wantText(t, page, "Watching the video")
		last := 0
		for _, id := range []int64{unchecked, failed, old, waiting} {
			at := strings.Index(page, `id="import-`+strconv.FormatInt(id, 10)+`"`)
			if at <= last {
				t.Errorf("import %d is not in its place", id)
			}
			last = at
		}
	}
	do(h, "POST", "/review/videos", nil, nil)
	for _, want := range []int64{waiting, old} {
		if i, _ := st.ClaimImport(ctx, now); i == nil || i.ID != want {
			t.Errorf("after starting all: %+v, want %d", i, want)
		}
	}
	if i, _ := st.ClaimImport(ctx, now); i != nil {
		t.Errorf("import %d started as well", i.ID)
	}
}
