package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/store"
)

const domain = "dogear.example.com"

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "dogear.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	warsaw, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Options{
		Domain:     domain,
		HTTPS:      true,
		Store:      st,
		Translator: tr,
		Location:   warsaw,
		Logger:     slog.New(slog.DiscardHandler),
		Version:    "test",
		Now:        func() time.Time { return time.Date(2026, 12, 18, 11, 30, 0, 0, time.UTC) },
	})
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
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?added=1" {
		t.Fatalf("share: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	rec = do(h, "GET", "/?added=1", nil, nil)
	body := rec.Body.String()
	for _, want := range []string{
		`<li class="new">`,
		`href="https://vm.tiktok.com/ZNdAbC123/"`,
		"Saved. The link is at the top of the list.",
		"Added 2026-12-18 12:30", // shown in the configured time zone
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	rec = do(h, "POST", "/share", url.Values{"text": {"https://vm.tiktok.com/ZNdAbC123/"}}, nil)
	if rec.Header().Get("Location") != "/?existing=1" {
		t.Errorf("duplicate share: %q", rec.Header().Get("Location"))
	}
}

// TestAndroidShareRequest replays the request Chrome on Android sent when
// a TikTok video was shared on a real phone (Milestone 1 spike): a
// same-origin navigation whose text field holds only the link.
func TestAndroidShareRequest(t *testing.T) {
	h := newTestServer(t)
	form := url.Values{"title": {""}, "text": {"https://vm.tiktok.com/YNWn2YPHN/"}, "url": {""}}
	rec := do(h, "POST", "/share", form, map[string]string{
		"Sec-Fetch-Site": "same-origin",
		"Sec-Fetch-Mode": "navigate",
		"Origin":         "https://" + domain + ":8443",
	})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?added=1" {
		t.Fatalf("got %d %q, want 303 to /?added=1", rec.Code, rec.Header().Get("Location"))
	}
}

func TestPasteAndNoLink(t *testing.T) {
	h := newTestServer(t)
	rec := do(h, "POST", "/links", url.Values{"link": {"https://aniagotuje.pl/przepis/carbonara"}}, map[string]string{"Sec-Fetch-Site": "same-origin"})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?added=1" {
		t.Fatalf("paste: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(h, "POST", "/links", url.Values{"link": {"no link here"}}, nil)
	if rec.Header().Get("Location") != "/?error=no-link" {
		t.Errorf("no link: %q", rec.Header().Get("Location"))
	}
	rec = do(h, "GET", "/links", nil, nil)
	if !strings.Contains(rec.Body.String(), "carbonara") || strings.Contains(rec.Body.String(), "<html") {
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
	rec := do(h, "GET", "/links", nil, nil)
	if strings.Contains(rec.Body.String(), "evil.example") {
		t.Error("a rejected request was saved")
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
	big := url.Values{"text": {strings.Repeat("a", maxBody+1)}}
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
	if st.Action != "/share" || st.Method != "POST" || st.Enctype != "application/x-www-form-urlencoded" ||
		st.Params["text"] != "text" || st.Params["url"] != "url" || st.Params["title"] != "title" {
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
