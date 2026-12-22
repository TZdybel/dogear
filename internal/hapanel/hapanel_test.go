package hapanel

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/i18n"
)

func in(t *testing.T, lang string) func() *i18n.Translator {
	t.Helper()
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	return func() *i18n.Translator { return tr }
}

func get(h http.Handler, path, from string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.RemoteAddr = from
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestHandler(t *testing.T) {
	answer, status := "", http.StatusOK
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/addons/self/info" || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("%s with %q", r.URL, r.Header.Get("Authorization"))
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer api.Close()
	var log bytes.Buffer
	o := Options{Domain: "dogear.example.com", HTTPS: true, Port: "8443", API: api.URL, Token: "token", Translator: in(t, "pl"), Logger: slog.New(slog.NewTextHandler(&log, nil))}
	for _, c := range []struct {
		name, answer string
		status       int
		want         string
	}{
		{"usual port", `{"result":"ok","data":{"network":{"8443/tcp":443}}}`, 200, "https://dogear.example.com/"},
		{"another port", `{"data":{"network":{"8443/tcp":8444}}}`, 200, "https://dogear.example.com:8444/"},
		{"port is off", `{"data":{"network":{"8443/tcp":null}}}`, 200, "https://dogear.example.com/"},
		{"no network", `{"data":{"network":null}}`, 200, "https://dogear.example.com/"},
		{"refused", `{}`, 403, "https://dogear.example.com/"},
		{"nonsense", `{"data":{"options":{"gemini_api_key":"AIza-secret"},"network":"x"}}`, 200, "https://dogear.example.com/"},
	} {
		answer, status = c.answer, c.status
		rec := get(Handler(o), "/", supervisor+":1234")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `href="`+c.want+`"`) || !strings.Contains(rec.Body.String(), "Otwórz Dogear") {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	if strings.Contains(log.String(), "secret") || strings.Contains(log.String(), "Bearer") {
		t.Errorf("a key in the log: %s", &log)
	}

	// Behind a reverse proxy nobody is asked.
	o.HTTPS, o.API = false, "http://127.0.0.1:1"
	if rec := get(Handler(o), "/", supervisor+":1"); !strings.Contains(rec.Body.String(), `href="https://dogear.example.com/"`) {
		t.Errorf("behind a proxy: %s", rec.Body)
	}
	if rec := get(Handler(o), "/panel.js", supervisor+":1"); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("script: %d", rec.Code)
	}
	if rec := get(Handler(o), "/export", supervisor+":1"); rec.Code != http.StatusNotFound {
		t.Errorf("something else of Dogear: %d", rec.Code)
	}
	for _, from := range []string{"192.168.1.20:1", "172.30.32.1:1", "[::1]:1", ""} {
		if rec := get(Handler(o), "/", from); rec.Code != http.StatusForbidden {
			t.Errorf("from %q: %d", from, rec.Code)
		}
	}
}

// TestWithoutDomain: only the script knows at which address Home Assistant was
// opened, so the page gives it Dogear's port.
func TestWithoutDomain(t *testing.T) {
	answer, status := "", http.StatusOK
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer api.Close()
	o := Options{Port: "8443", API: api.URL, Token: "token", Translator: in(t, "en"), Logger: slog.New(slog.DiscardHandler)}
	for _, c := range []struct {
		name, answer string
		status       int
		port         string
	}{
		{"usual port", `{"data":{"network":{"8443/tcp":443}}}`, 200, "443"},
		{"another port", `{"data":{"network":{"8443/tcp":8080}}}`, 200, "8080"},
		{"port is off", `{"data":{"network":{"8443/tcp":null}}}`, 200, "443"},
		{"refused", `{}`, 403, "443"},
	} {
		answer, status = c.answer, c.status
		body := get(Handler(o), "/", supervisor+":1").Body.String()
		if !strings.Contains(body, `data-port="`+c.port+`"`) || !strings.Contains(body, `<p id="elsewhere" hidden>Dogear has no domain yet`) || strings.Contains(body, "href=") {
			t.Errorf("%s: %s", c.name, body)
		}
	}
}

// TestLanguage: the button follows the language when it changes.
func TestLanguage(t *testing.T) {
	now := in(t, "en")
	h := Handler(Options{Port: "8443", API: "http://127.0.0.1:1", Translator: func() *i18n.Translator { return now() }, Logger: slog.New(slog.DiscardHandler)})
	for _, c := range []struct{ lang, text, elsewhere string }{
		{"en", "Open Dogear", "Dogear has no domain yet"}, {"pl", "Otwórz Dogear", "Dogear nie ma jeszcze domeny"},
	} {
		now = in(t, c.lang)
		body := get(h, "/", supervisor+":1").Body.String()
		for _, want := range []string{`<html lang="` + c.lang + `">`, c.text, c.elsewhere} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: lacks %q: %s", c.lang, want, body)
			}
		}
	}
}

// TestScript runs the page's script with Node, which GitHub's machines have.
func TestScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip("needs Node")
	}
	const run = `
const [hostname, port, href, blocked] = process.argv.slice(1);
const link = { dataset: port ? { port } : {}, href, target: "_top", hidden: false };
const elsewhere = { hidden: true };
let opened = "";
globalThis.location = { hostname };
globalThis.document = { querySelector: (s) => s === "a" ? link : elsewhere };
globalThis.window = { top: { location: { replace(to) { if (blocked) throw new Error(); opened = to; } } } };
new Function(require("fs").readFileSync("panel.js", "utf8"))();
console.log([opened, link.href, link.target, link.hidden, elsewhere.hidden].join(" "));`
	const own = "https://dogear.example.com:8444/"
	for _, c := range []struct{ name, host, port, href, blocked, want string }{
		{"with a domain, at home", "192.168.1.10", "", own, "", own + " " + own + " _top false true"},
		{"with a domain, elsewhere", "abc.ui.nabu.casa", "", own, "", own + " " + own + " _top false true"},
		{"leaving the frame is blocked", "192.168.1.10", "8080", "", "x", " http://192.168.1.10:8080/ _blank false true"},
		{"IP address", "192.168.1.10", "8080", "", "", "http://192.168.1.10:8080/ http://192.168.1.10:8080/ _top false true"},
		{"IPv6 address", "[fd12::1]", "8080", "", "", "http://[fd12::1]:8080/ http://[fd12::1]:8080/ _top false true"},
		{"homeassistant.local", "homeassistant.local", "443", "", "", "http://homeassistant.local:443/ http://homeassistant.local:443/ _top false true"},
		{"localhost", "localhost", "8080", "", "", "http://localhost:8080/ http://localhost:8080/ _top false true"},
		{"Nabu Casa", "abc.ui.nabu.casa", "8080", "", "", "  _top true false"},
		{"a proxy", "ha.example.com", "8080", "", "", "  _top true false"},
		{"an address in a foreign name", "192.168.1.10.evil.example", "8080", "", "", "  _top true false"},
		{"a name without a dot", "homeassistant", "8080", "", "", "  _top true false"},
	} {
		out, err := exec.Command(node, "-e", run, c.host, c.port, c.href, c.blocked).CombinedOutput()
		if got := strings.TrimRight(string(out), "\n"); err != nil || got != c.want {
			t.Errorf("%s: got %q, want %q (%v)", c.name, got, c.want, err)
		}
	}
}
