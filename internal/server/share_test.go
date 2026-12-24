package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
)

const (
	saidAdded    = "Saved. You will find it in Dogear under “To review”."
	saidKnown    = "This link is already in Dogear, under “To review”."
	saidCookbook = "The recipe from this link is already in your cookbook in Dogear."
	saidTrash    = "The recipe from this link is in the trash in Dogear. You can restore it there."
	saidNoLink   = "There is no link in what was shared."
	saidTooLarge = "What was sent is too large."
	saidFailed   = "Something went wrong. Please try again."
	saidForeign  = "This request came from another website and was blocked."
)

// kinds are the two ways to send a form. Shortcuts on a Mac takes the first one, and
// nobody knows about an iPhone, so everything must work with both.
var kinds = map[string]func(t *testing.T, f url.Values) (kind, body string){
	"urlencoded": func(_ *testing.T, f url.Values) (string, string) {
		return "application/x-www-form-urlencoded", f.Encode()
	},
	"multipart": func(t *testing.T, f url.Values) (string, string) {
		return parts(t, func(w *multipart.Writer) error {
			for name, values := range f {
				for _, v := range values {
					if err := w.WriteField(name, v); err != nil {
						return err
					}
				}
			}
			return nil
		})
	},
}

type poster func(h http.Handler, path string, f url.Values, headers map[string]string) *httptest.ResponseRecorder

// eachKind runs a test with both kinds of form. A Shortcut sends neither
// Origin nor Sec-Fetch-Site.
func eachKind(t *testing.T, test func(t *testing.T, post poster)) {
	t.Helper()
	for name, encode := range kinds {
		t.Run(name, func(t *testing.T) {
			test(t, func(h http.Handler, path string, f url.Values, headers map[string]string) *httptest.ResponseRecorder {
				kind, body := encode(t, f)
				return post(h, path, kind, strings.NewReader(body), headers)
			})
		})
	}
}

func parts(t *testing.T, write func(w *multipart.Writer) error) (kind, body string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	if err := errors.Join(write(w), w.Close()); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), b.String()
}

// post sends a body as it is. The header "Host" changes the host name.
func post(h http.Handler, path, kind string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, body)
	r.Host = domain
	r.Header.Set("Content-Type", kind)
	for k, v := range headers {
		if k == "Host" {
			r.Host = v
			continue
		}
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// said checks that the answer is this one sentence and nothing else.
func said(t *testing.T, rec *httptest.ResponseRecorder, status int, sentence string) {
	t.Helper()
	if rec.Code != status || strings.TrimSpace(rec.Body.String()) != sentence {
		t.Errorf("got %d %q, want %d %q", rec.Code, rec.Body, status, sentence)
	}
	if kind := rec.Header().Get("Content-Type"); kind != "text/plain; charset=utf-8" || rec.Header().Get("Location") != "" {
		t.Errorf("type %q, leads to %q", kind, rec.Header().Get("Location"))
	}
}

func redirected(t *testing.T, rec *httptest.ResponseRecorder, to string) {
	t.Helper()
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != to {
		t.Errorf("got %d to %q, want 303 to %q", rec.Code, rec.Header().Get("Location"), to)
	}
}

// links are the sources of all imports, the newest first. A text without a
// link is "".
func links(t *testing.T, st *store.Store) []string {
	t.Helper()
	all, err := st.ListImports(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for i := range all {
		urls = append(urls, all[i].SourceURL)
	}
	return urls
}

func wantLinks(t *testing.T, st *store.Store, want ...string) {
	t.Helper()
	if got := links(t, st); strings.Join(got, " ") != strings.Join(want, " ") || len(got) != len(want) {
		t.Errorf("stored %q, want %q", got, want)
	}
}

func fromShortcut(shared string) url.Values {
	return url.Values{"text": {shared}, "answer": {"text"}}
}

func TestShareFromShortcut(t *testing.T) {
	const link = "https://e.com/ciasto"
	eachKind(t, func(t *testing.T, post poster) {
		st, woken := openStore(t), 0
		h := newTestServerWake(t, st, func() { woken++ })
		said(t, post(h, "/share", fromShortcut(link), nil), http.StatusOK, saidAdded)
		if woken != 1 {
			t.Errorf("the worker was woken %d times, want once", woken)
		}
		said(t, post(h, "/share", fromShortcut("Look! "+link+" #cake"), nil), http.StatusOK, saidKnown)
		wantLinks(t, st, link)

		do(h, "POST", "/review/1/remove", nil, nil)
		if strings.Contains(body(t, h, "/review", nil), link) {
			t.Fatal("the link was not removed")
		}
		said(t, post(h, "/share", fromShortcut(link), nil), http.StatusOK, saidKnown)
		wantText(t, body(t, h, "/review", nil), link)

		said(t, post(h, "/share", url.Values{"url": {"https://e.com/b"}, "answer": {"text"}}, nil), http.StatusOK, saidAdded)
		wantLinks(t, st, "https://e.com/b", link)
	})
}

func TestShareKnownRecipe(t *testing.T) {
	eachKind(t, func(t *testing.T, post poster) {
		const link = "https://e.com/ciasto"
		st := openStore(t)
		h := newTestServerWake(t, st, func() {})
		at := mustSave(t, h, "/recipes", url.Values{"title": {"Ciasto"}, "source_url": {link}})
		said(t, post(h, "/share", fromShortcut(link), nil), http.StatusOK, saidCookbook)
		do(h, "POST", at+"/trash", nil, nil)
		said(t, post(h, "/share", fromShortcut(link), nil), http.StatusOK, saidTrash)
	})
}

func TestShareText(t *testing.T) {
	recipe := "Naleśniki\n2 jajka\n250 ml mleka\n200 g mąki\nSmaż na patelni."
	eachKind(t, func(t *testing.T, post poster) {
		on, off := openStore(t), openStore(t)
		said(t, post(newTestServerWake(t, on, func() {}), "/share", fromShortcut(recipe), nil), http.StatusOK, saidAdded)
		if i, err := on.GetImport(context.Background(), 1); err != nil || !i.Pasted || !strings.Contains(i.SourceText, "200 g mąki") {
			t.Errorf("stored as %+v (%v)", i, err)
		}
		said(t, post(newTestServerWith(t, off), "/share", fromShortcut(recipe), nil), http.StatusUnprocessableEntity, saidNoLink)
		wantLinks(t, off)
	})
}

func TestShareNoLink(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	eachKind(t, func(t *testing.T, post poster) {
		for _, f := range []url.Values{{"answer": {"text"}}, fromShortcut("no link here"), fromShortcut("https://user:secret@e.com/a")} {
			said(t, post(h, "/share", f, nil), http.StatusUnprocessableEntity, saidNoLink)
		}
		redirected(t, post(h, "/share", url.Values{}, nil), "/review?error=no-link")
	})
	wantLinks(t, st)
}

// TestShareFiles: a file is ignored, and none is ever written to the disk. There
// is no folder for it, so trying would fail.
func TestShareFiles(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	for name, count := range map[string]int{"one": 1, "many": 100} {
		kind, body := parts(t, func(w *multipart.Writer) error {
			for range count {
				f, err := w.CreateFormFile("text", "a.txt")
				if err != nil {
					return err
				}
				if _, err := io.WriteString(f, "https://e.com/"+strings.Repeat("a", 40000/count)); err != nil {
					return err
				}
			}
			return w.WriteField("answer", "text")
		})
		if len(body) > maxShare {
			t.Fatalf("%s: %d bytes don't fit", name, len(body))
		}
		said(t, post(h, "/share", kind, strings.NewReader(body), nil), http.StatusUnprocessableEntity, saidNoLink)
	}
	kind, body := parts(t, func(w *multipart.Writer) error {
		f, err := w.CreateFormFile("text", "a.txt")
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, strings.Repeat("a", maxShare+1))
		return err
	})
	said(t, post(h, "/share", kind, strings.NewReader(body), nil), http.StatusRequestEntityTooLarge, saidTooLarge)
	wantLinks(t, st)
}

func TestShareTooLarge(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	f := fromShortcut("https://e.com/a " + strings.Repeat("a", maxShare))
	eachKind(t, func(t *testing.T, post poster) {
		said(t, post(h, "/share", f, nil), http.StatusRequestEntityTooLarge, saidTooLarge)
	})
	for _, encode := range kinds {
		kind, body := encode(t, f)
		// A plain Reader hides the length, so there is no Content-Length.
		said(t, post(h, "/share", kind, struct{ io.Reader }{strings.NewReader(body)}, nil), http.StatusRequestEntityTooLarge, saidTooLarge)
	}
	wantLinks(t, st)
}

// TestShareFromSafari is what a Shortcut on a Mac really sent from Safari: the link,
// the text of the whole page and the link again, to an address without "/share".
func TestShareFromSafari(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	const link = "https://example.com/"
	page := strings.Repeat("Zażółć gęślą jaźń. https://ads.example/ 该域名仅用于\r\n", 3000)
	form := url.Values{"text": {link + "\r\n" + page + "Learn more\r\n" + link}, "answer": {"text"}}
	if n := len(form.Encode()); n < 4*maxBody {
		t.Fatalf("the page has only %d bytes", n)
	}
	headers := map[string]string{"User-Agent": "BackgroundShortcutRunner/5114.0.6.204 CFNetwork/3896.200.61 Darwin/27.2.0", "Accept": "*/*", "Accept-Language": "pl-PL,pl;q=0.9"}
	eachKind(t, func(t *testing.T, post poster) {
		want := saidAdded
		if list, _ := st.ListImports(context.Background(), 10); len(list) > 0 {
			want = saidKnown
		}
		said(t, post(h, "/", form, headers), http.StatusOK, want)
		said(t, post(h, "/share", form, headers), http.StatusOK, saidKnown)
		// The plain address is no way in for other websites either.
		said(t, post(h, "/", fromShortcut("https://evil.example/"), map[string]string{"Origin": "https://evil.example"}), http.StatusForbidden, saidForeign)
	})
	wantLinks(t, st, link)
}

func TestShareBrokenForm(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	kind, whole := kinds["multipart"](t, fromShortcut("https://e.com/a"))
	for name, c := range map[string]struct{ kind, body string }{
		"cut off":            {kind, whole[:len(whole)-10]},
		"cut off in a field": {kind, whole[:len(whole)/2]},
		"no boundary":        {"multipart/form-data", whole},
		"urlencoded":         {"application/x-www-form-urlencoded", "answer=text&text=%zz"},
	} {
		t.Run(name, func(t *testing.T) {
			said(t, post(h, "/share", c.kind, strings.NewReader(c.body), nil), http.StatusBadRequest, saidFailed)
		})
	}
	// Any other type counts as an empty form.
	redirected(t, post(h, "/share", "application/json", strings.NewReader(`{"text":"https://e.com/a","answer":"text"}`), nil), "/review?error=no-link")
	wantLinks(t, st)
}

// TestShareFromOtherWebsites: the form for Shortcuts opens no new way in.
func TestShareFromOtherWebsites(t *testing.T) {
	st := openStore(t)
	h := newTestServerWake(t, st, func() {})
	eachKind(t, func(t *testing.T, post poster) {
		for _, headers := range []map[string]string{
			{"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.example"}, {"Origin": "null"},
		} {
			said(t, post(h, "/share", fromShortcut("https://e.com/a"), headers), http.StatusForbidden, saidForeign)
		}
		said(t, post(h, "/share", fromShortcut("https://e.com/a"), map[string]string{"Host": "evil.example"}),
			http.StatusMisdirectedRequest, "Wrong address. Open Dogear at its own address.")
	})
	wantLinks(t, st)
}

func TestShareBrowserOnly(t *testing.T) {
	eachKind(t, func(t *testing.T, post poster) {
		h := newBrowserOnlyServer(t, settings.Options{})
		said(t, post(h, "/share", fromShortcut("https://e.com/a"), map[string]string{"Host": "192.168.1.10:8080"}), http.StatusOK, saidAdded)
	})
}

// TestShareInPolish: the language is the one of the interface, not of the phone.
func TestShareInPolish(t *testing.T) {
	const link = "https://e.com/ciasto"
	eachKind(t, func(t *testing.T, post poster) {
		st := openStore(t)
		h := newTestServerOptions(t, st, func(o *Options) {
			o.Settings = openSettings(t, st, settings.Options{Start: map[settings.Key]string{settings.Language: "pl"}})
		})
		share := func(shared string, status int, want string) {
			t.Helper()
			said(t, post(h, "/share", fromShortcut(shared), map[string]string{"Accept-Language": "en"}), status, want)
		}
		share(link, http.StatusOK, "Zapisano. Znajdziesz to w Dogear pod „Do przejrzenia”.")
		share(link, http.StatusOK, "Ten link jest już w Dogear, pod „Do przejrzenia”.")
		at := mustSave(t, h, "/recipes", url.Values{"title": {"Ciasto"}, "source_url": {"https://e.com/b"}})
		share("https://e.com/b", http.StatusOK, "Przepis z tego linku jest już w Twojej książce kucharskiej w Dogear.")
		do(h, "POST", at+"/trash", nil, nil)
		share("https://e.com/b", http.StatusOK, "Przepis z tego linku jest w koszu w Dogear. Możesz go tam przywrócić.")
		share("nic", http.StatusUnprocessableEntity, "W udostępnionej treści nie ma linku.")
	})
}

// forgetful is a database that can store links but not look them up.
type forgetful struct{ *store.Store }

func (forgetful) GetImport(context.Context, int64) (*store.Import, error) {
	return nil, errors.New("disk is broken")
}

func TestShareDatabaseFails(t *testing.T) {
	eachKind(t, func(t *testing.T, post poster) {
		st := openStore(t)
		var log bytes.Buffer
		h := newTestServerOptions(t, st, func(o *Options) {
			o.Store, o.Settings, o.Logger = forgetful{st}, openSettings(t, st, settings.Options{}), slog.New(slog.NewTextHandler(&log, nil))
		})
		said(t, post(h, "/share", fromShortcut("https://e.com/a"), nil), http.StatusOK, saidAdded)
		said(t, post(h, "/share", fromShortcut("https://e.com/a"), nil), http.StatusOK, "This link is already here.")
		if !strings.Contains(log.String(), "disk is broken") {
			t.Errorf("log: %s", &log)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		said(t, post(h, "/share", fromShortcut("https://e.com/b"), nil), http.StatusInternalServerError, saidFailed)
	})
}

// TestShareWithoutAnswer: only answer=text in the form brings a sentence.
func TestShareWithoutAnswer(t *testing.T) {
	const link = "https://e.com/a"
	eachKind(t, func(t *testing.T, post poster) {
		h := newTestServerWake(t, openStore(t), func() {})
		redirected(t, post(h, "/share", url.Values{"text": {link}}, nil), "/review?added=1")
		redirected(t, post(h, "/share", url.Values{"text": {link}, "answer": {"page"}}, nil), "/review?existing=1")
		redirected(t, post(h, "/share", url.Values{"text": {link}, "answer": {""}}, nil), "/review?existing=1")
		redirected(t, post(h, "/share?answer=text", url.Values{"text": {link}}, nil), "/review?existing=1")
		redirected(t, post(h, "/share?text="+url.QueryEscape(link), url.Values{}, nil), "/review?error=no-link")
	})
	h := newTestServer(t)
	redirected(t, do(h, "POST", "/links", url.Values{"link": {link}, "answer": {"text"}}, nil), "/review?added=1")
	// Dogear's own forms take exact names, and only the usual kind of form.
	if rec := do(h, "POST", "/links", url.Values{"Link": {link}}, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("Link instead of link: %d", rec.Code)
	}
	kind, form := kinds["multipart"](t, url.Values{"link": {link}})
	if rec := post(h, "/links", kind, strings.NewReader(form), nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("multipart at /links: %d", rec.Code)
	}
}

// TestShareTypedNames has the names of fields as the keyboard of a phone writes them.
func TestShareTypedNames(t *testing.T) {
	const a, b = "https://e.com/a", "https://e.com/b"
	eachKind(t, func(t *testing.T, post poster) {
		for name, f := range map[string]url.Values{
			"capitals":            {"Text": {a}, "Answer": {"Text"}},
			"all capitals":        {"TEXT": {a}, "ANSWER": {"TEXT"}},
			"spaces":              {"Text ": {a}, " answer ": {"text "}},
			"other fields":        {"Url": {a}, "Answer": {"text"}},
			"title":               {"Title ": {a}, "Answer ": {"text"}},
			"exact name wins":     {"TEXT": {b}, "text": {a}, "Text": {b}, "answer": {"text"}, "Answer": {"no"}},
			"first of the others": {"Text": {b}, "TEXT": {a}, "text ": {b}, "answer ": {"text"}},
		} {
			t.Run(name, func(t *testing.T) {
				st := openStore(t)
				said(t, post(newTestServerWith(t, st), "/share", f, nil), http.StatusOK, saidAdded)
				wantLinks(t, st, a)
			})
		}
		st := openStore(t)
		h := newTestServerWith(t, st)
		said(t, post(h, "/share", url.Values{"text": {""}, "Text": {a}, "answer": {"text"}}, nil), http.StatusUnprocessableEntity, saidNoLink)
		wantLinks(t, st)
		redirected(t, post(h, "/share", url.Values{"text": {a}, "answer": {"page"}, "Answer": {"text"}}, nil), "/review?added=1")
	})
}

// TestSettingsLinkToShortcutGuide: only an iPhone needs the guide. The app from its Home
// Screen looks the same to the server, so the styles hide it there.
func TestSettingsLinkToShortcutGuide(t *testing.T) {
	const guide = `href="https://github.com/TZdybel/dogear/blob/master/docs/iphone.md"`
	agents := map[string]string{
		"iPhone":  "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Mobile/15E148 Safari/604.1",
		"Android": "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Mobile Safari/537.36",
		"Mac":     "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Safari/605.1.15",
	}
	for lang, text := range map[string]string{"en": "How to set it up", "pl": "Jak go przygotować"} {
		start := settings.Options{Start: map[settings.Key]string{settings.Language: lang}}
		st := openStore(t)
		for host, h := range map[string]http.Handler{
			domain:              newTestServerOptions(t, st, func(o *Options) { o.Settings = openSettings(t, st, start) }),
			"192.168.1.10:8080": newBrowserOnlyServer(t, start),
		} {
			for name, agent := range agents {
				r := httptest.NewRequest("GET", "/settings", nil)
				r.Host = host
				r.Header.Set("User-Agent", agent)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				page, want := rec.Body.String(), name == "iPhone"
				if rec.Code != http.StatusOK || strings.Contains(page, guide) != want || strings.Contains(page, text) != want || strings.Contains(page, "only-in-browser") != want {
					t.Errorf("%s, %s, %s: %d, the guide should be there: %v", lang, host, name, rec.Code, want)
				}
			}
		}
	}
}
