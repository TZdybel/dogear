package server

import (
	"bytes"
	"context"
	"encoding/json"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

const domain = "dogear.example.com"

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return newTestServerWith(t, st)
}

func newTestServerWith(t *testing.T, st *store.Store) http.Handler {
	t.Helper()
	return newTestServerWake(t, st, nil)
}

// newTestServerWake has imports switched on.
func newTestServerWake(t *testing.T, st *store.Store, wake func()) http.Handler {
	t.Helper()
	return newTestServerOptions(t, st, func(o *Options) { o.Wake = wake })
}

func openSettings(t *testing.T, st *store.Store, o settings.Options) *settings.Settings {
	t.Helper()
	set, err := settings.Open(context.Background(), st, o)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// newTestServerOptions lets a test change the options.
func newTestServerOptions(t *testing.T, st *store.Store, change func(*Options)) http.Handler {
	t.Helper()
	pics, err := picture.Open(filepath.Join(t.TempDir(), "pictures"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pics.Close() })
	films, err := video.Open(filepath.Join(t.TempDir(), "videos"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = films.Close() })
	warsaw, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Zone:     warsaw,
		Domain:   domain,
		HTTPS:    true,
		Store:    st,
		Pictures: pics,
		Videos:   films,
		Logger:   slog.New(slog.DiscardHandler),
		Version:  "test",
		Now:      func() time.Time { return time.Date(2026, 12, 18, 11, 30, 0, 0, time.UTC) },
	}
	change(&opts)
	if opts.Settings == nil {
		// The tests are in English and mostly name metric amounts.
		opts.Settings = openSettings(t, st, settings.Options{Start: map[settings.Key]string{settings.Units: settings.Metric}})
	}
	h, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func do(h http.Handler, method, target string, form url.Values, headers map[string]string) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	req.Host = domain
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestShareSavesLinkAndRedirects(t *testing.T) {
	h := newTestServer(t)
	form := url.Values{"title": {""}, "text": {"Look! https://vm.tiktok.com/ZNdAbC123/ #recipe"}, "url": {""}}

	rec := do(h, "POST", "/share", form, map[string]string{"Sec-Fetch-Site": "none"})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/review?added=1" {
		t.Fatalf("share: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	rec = do(h, "GET", "/review?added=1", nil, nil)
	body := rec.Body.String()
	for _, want := range []string{
		`<li class="box link link-received new" id="import-1">`,
		`href="https://vm.tiktok.com/ZNdAbC123/"`,
		"Saved. You can close Dogear, the import goes on.",
		"2026-12-18 12:30", // shown in the configured time zone
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	rec = do(h, "POST", "/share", url.Values{"text": {"https://vm.tiktok.com/ZNdAbC123/"}}, nil)
	if rec.Header().Get("Location") != "/review?existing=1" {
		t.Errorf("duplicate share: %q", rec.Header().Get("Location"))
	}
}

// TestAndroidShareRequest has the form of a TikTok video that is shared from
// Chrome on Android: a same-origin navigation whose text field holds only the
// link.
func TestAndroidShareRequest(t *testing.T) {
	h := newTestServer(t)
	form := url.Values{"title": {""}, "text": {"https://vm.tiktok.com/ZNdAbC123/"}, "url": {""}}
	rec := do(h, "POST", "/share", form, map[string]string{
		"Sec-Fetch-Site": "same-origin",
		"Sec-Fetch-Mode": "navigate",
		"Origin":         "https://" + domain + ":8443",
	})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/review?added=1" {
		t.Fatalf("got %d %q, want 303 to /review?added=1", rec.Code, rec.Header().Get("Location"))
	}
}

func TestPasteAndNoLink(t *testing.T) {
	h := newTestServer(t)
	rec := do(h, "POST", "/links", url.Values{"link": {"https://przepisy.example/przepis/zapiekanka"}}, map[string]string{"Sec-Fetch-Site": "same-origin"})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/review?added=1" {
		t.Fatalf("paste: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(h, "POST", "/links", url.Values{"link": {"no link here"}}, nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "no link here</textarea>") {
		t.Errorf("no link: %d", rec.Code)
	}
	rec = do(h, "POST", "/share", url.Values{"text": {"no link here"}}, nil)
	if rec.Header().Get("Location") != "/review?error=no-link" {
		t.Errorf("no link shared: %q", rec.Header().Get("Location"))
	}
	rec = do(h, "GET", "/review", nil, map[string]string{"HX-Request": "true"})
	if !strings.Contains(rec.Body.String(), "zapiekanka") || strings.Contains(rec.Body.String(), "<html") {
		t.Errorf("fragment should list the link without the page shell: %s", rec.Body.String())
	}
}

func TestCrossSitePostRejected(t *testing.T) {
	h := newTestServer(t)
	form := url.Values{"text": {"https://evil.example/"}}
	for name, headers := range map[string]map[string]string{
		"sec-fetch-site": {"Sec-Fetch-Site": "cross-site"},
		"origin":         {"Origin": "https://evil.example"},
	} {
		t.Run(name, func(t *testing.T) {
			if rec := do(h, "POST", "/share", form, headers); rec.Code != http.StatusForbidden {
				t.Errorf("got %d, want 403", rec.Code)
			}
		})
	}
	rec := do(h, "GET", "/review", nil, nil)
	if strings.Contains(rec.Body.String(), "evil.example") {
		t.Error("a rejected request was saved")
	}
}

// TestFormsWithoutHTTPS replays what browsers send to a plain http address:
// no Sec-Fetch-Site, only an Origin.
func TestFormsWithoutHTTPS(t *testing.T) {
	h := newTestServer(t)
	for origin, want := range map[string]int{
		"http://" + domain: http.StatusSeeOther,
		"null":             http.StatusForbidden,
		"http://evil.test": http.StatusForbidden,
	} {
		if rec := do(h, "POST", "/recipes", url.Values{"title": {"x"}}, map[string]string{"Origin": origin}); rec.Code != want {
			t.Errorf("origin %s: %d, want %d", origin, rec.Code, want)
		}
	}
}

// TestOwnAddress: behind a reverse proxy, the button in Home Assistant leads
// to the computer's address and from there to Dogear's name.
func TestOwnAddress(t *testing.T) {
	for _, c := range []struct {
		domain, method, path string
		https, want          bool
	}{
		{"dogear.example.com", "GET", "/", false, true},
		{"dogear.example.com", "GET", "/", true, false}, // tlsserve does it
		{"dogear.example.com", "POST", "/", false, false},
		{"dogear.example.com", "GET", "/export", false, false},
		{"127.0.0.1", "GET", "/", false, false},
		{"localhost", "GET", "/", false, false},
	} {
		s := &server{Options: Options{Domain: c.domain, HTTPS: c.https, Logger: slog.New(slog.DiscardHandler)}}
		if got := s.toOwnAddress(httptest.NewRequest(c.method, c.path, nil)); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
		if !c.want {
			continue
		}
		rec := httptest.NewRecorder()
		s.hostCheck(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(c.method, "http://homeassistant.local:8443/", nil))
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://dogear.example.com/" {
			t.Errorf("%d %s", rec.Code, rec.Header().Get("Location"))
		}
	}
}

// TestHiddenHostIsLogged: a reverse proxy that doesn't pass on the host name
// makes the browser go round in circles, so the log must say why.
func TestHiddenHostIsLogged(t *testing.T) {
	var log bytes.Buffer
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	h := newTestServerOptions(t, st, func(o *Options) {
		o.HTTPS, o.Logger = false, slog.New(slog.NewTextHandler(&log, nil))
	})
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "dogear_upstream:8443"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusFound || !strings.Contains(log.String(), "level=WARN") ||
		!strings.Contains(log.String(), "host=dogear_upstream:8443") || !strings.Contains(log.String(), "must pass on the original host name") {
		t.Errorf("%d, log: %s", rec.Code, &log)
	}
}

func newBrowserOnlyServer(t *testing.T, start settings.Options) http.Handler {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return newTestServerOptions(t, st, func(o *Options) {
		o.Domain, o.HTTPS = "", false
		o.Settings = openSettings(t, st, start)
	})
}

func TestBrowserOnlyHosts(t *testing.T) {
	h := newBrowserOnlyServer(t, settings.Options{})
	get := func(path, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for _, host := range []string{
		"192.168.1.10", "192.168.1.10:8080", "127.0.0.1:8080", "[::1]", "[::1]:8080", "[fd12:3456::1]:8080",
		"localhost", "localhost:8080", "LOCALHOST", "x.local", "x.local:8080", "HomeAssistant.Local.:8080",
	} {
		for _, path := range []string{"/", "/settings"} {
			if rec := get(path, host); rec.Code != http.StatusOK {
				t.Errorf("%s at %q: got %d, want 200", path, host, rec.Code)
			}
		}
	}
	for _, host := range []string{
		"", "evil.example", "evil.example:8080", "192.168.1.10.evil.example", "192.168.1.10.evil.example:8080",
		"x.local.evil.example", "localhost.evil.example", "notlocalhost", "xlocal", ".local", "local", "homeassistant",
		"::1", "[::1", "[evil.example]", "[192.168.1.10]", "192.168.1.10:x", "x.local:x", ":8080", domain,
	} {
		for _, path := range []string{"/", "/settings"} {
			rec := get(path, host)
			if rec.Code != http.StatusMisdirectedRequest || !strings.Contains(rec.Body.String(), "DOGEAR_DOMAIN") {
				t.Errorf("%s at %q: got %d %q, want 421 that names DOGEAR_DOMAIN", path, host, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
}

// TestBrowserOnlyForms: other websites are still kept out without a domain.
func TestBrowserOnlyForms(t *testing.T) {
	h := newBrowserOnlyServer(t, settings.Options{})
	for origin, want := range map[string]int{
		"http://192.168.1.10:8080": http.StatusSeeOther,
		"http://192.168.1.10:9999": http.StatusForbidden,
		"http://evil.example":      http.StatusForbidden,
		"null":                     http.StatusForbidden,
	} {
		r := httptest.NewRequest("POST", "/recipes", strings.NewReader("title=x"))
		r.Host = "192.168.1.10:8080"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("origin %s: got %d, want %d", origin, rec.Code, want)
		}
	}
}

func TestBrowserOnlyPages(t *testing.T) {
	const manifestLink, guide = `rel="manifest"`, "https://github.com/TZdybel/dogear/blob/master/docs/https.md"
	for _, lang := range i18n.Languages() {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		note, title := template.HTMLEscapeString(tr.T("browser_only_note")), template.HTMLEscapeString(tr.T("browser_only_title"))
		h := newBrowserOnlyServer(t, settings.Options{Start: map[settings.Key]string{settings.Language: lang}})
		page := func(path string) (string, http.Header) {
			r := httptest.NewRequest("GET", path, nil)
			r.Host = "192.168.1.10:8080"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec.Body.String(), rec.Header()
		}
		home, header := page("/")
		if !strings.Contains(home, note) || strings.Contains(home, manifestLink) || header.Get("Strict-Transport-Security") != "" {
			t.Errorf("%s: home page: note %v, manifest %v", lang, strings.Contains(home, note), strings.Contains(home, manifestLink))
		}
		// Closing the note counts for good. The settings still explain the mode.
		r := httptest.NewRequest("POST", "/settings", strings.NewReader("browser_only_note=false"))
		r.Host = "192.168.1.10:8080"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Errorf("%s: closing the note: %d to %q", lang, rec.Code, rec.Header().Get("Location"))
		}
		if home, _ := page("/"); strings.Contains(home, note) {
			t.Errorf("%s: the note is still there", lang)
		}
		settings, _ := page("/settings")
		if !strings.Contains(settings, title) || !strings.Contains(settings, `href="`+guide+`"`) || strings.Contains(settings, manifestLink) {
			t.Errorf("%s: settings page: %s", lang, settings)
		}
	}

	h := newTestServer(t)
	for _, path := range []string{"/", "/settings"} {
		body := do(h, "GET", path, nil, nil).Body.String()
		if !strings.Contains(body, manifestLink) || strings.Contains(body, "Browser-only mode") {
			t.Errorf("%s with a domain: the manifest is missing, or the note is there", path)
		}
	}
}

func TestUnexpectedHostRejected(t *testing.T) {
	h := newTestServer(t)
	for _, host := range []string{"evil.example", "192.168.1.47", "dogear.example.com.evil.example"} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMisdirectedRequest {
			t.Errorf("host %q: got %d, want 421", host, rec.Code)
		}
	}
	for _, host := range []string{domain, domain + ":443", domain + ":8443", "DOGEAR.example.com", domain + "."} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("host %q: got %d, want 200", host, rec.Code)
		}
	}
}

func TestBodyLimit(t *testing.T) {
	h := newTestServer(t)
	big := url.Values{"text": {strings.Repeat("a", maxShare+1)}}
	if rec := do(h, "POST", "/share", big, nil); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("got %d, want 413", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newTestServer(t)
	rec := do(h, "GET", "/", nil, nil)
	for _, k := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "Strict-Transport-Security"} {
		if rec.Header().Get(k) == "" {
			t.Errorf("missing %s", k)
		}
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy %q: our own forms need an Origin header without HTTPS", got)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); strings.Contains(csp, "unsafe") {
		t.Errorf("CSP must not allow unsafe sources: %s", csp)
	}
}

func TestManifest(t *testing.T) {
	h := newTestServer(t)
	rec := do(h, "GET", "/manifest.webmanifest", nil, nil)
	if ct := rec.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("content type %q", ct)
	}
	var m manifest
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Name == "" || m.StartURL != "/" || m.Display != "standalone" || m.Lang != "en" {
		t.Errorf("manifest basics wrong: %+v", m)
	}
	st := m.ShareTarget
	if st.Action != "/share" || st.Method != "POST" || st.Enctype != "multipart/form-data" ||
		st.Params.Text != "text" || st.Params.URL != "url" || st.Params.Title != "title" ||
		len(st.Params.Files) != 1 || st.Params.Files[0].Name != "photos" || !slices.Equal(st.Params.Files[0].Accept, []string{"image/*"}) {
		t.Errorf("share target wrong: %+v", st)
	}

	// Chrome needs a PNG icon of at least 144 px with purpose "any".
	var anyOK bool
	for _, ic := range m.Icons {
		if ic.Purpose == "any" && ic.Type == "image/png" && ic.Sizes == "512x512" {
			anyOK = true
		}
		res := do(h, "GET", ic.Src, nil, nil)
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/png" {
			t.Errorf("icon %s: %d %s", ic.Src, res.Code, res.Header().Get("Content-Type"))
		}
	}
	if !anyOK {
		t.Error("no 512 px PNG icon with purpose any")
	}
}

// TestServiceWorker: it counts for all of Dogear only from the top folder, and
// browsers take no other type. A handler for requests would be a decision of its
// own: it can slow down every page and stays on the phones.
func TestServiceWorker(t *testing.T) {
	rec := do(newTestServer(t), "GET", "/sw.js", nil, nil)
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("got %d, %q", rec.Code, ct)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control %q", got)
	}
	if strings.Contains(rec.Body.String(), "addEventListener") {
		t.Error("the service worker handles events")
	}
}

func TestStaticFiles(t *testing.T) {
	h := newTestServer(t)
	for _, p := range []string{"/static/app.css", "/static/app.js", "/static/htmx.min.js"} {
		if rec := do(h, "GET", p, nil, nil); rec.Code != http.StatusOK {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if rec := do(h, "GET", "/nope", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown path: %d", rec.Code)
	}
}
