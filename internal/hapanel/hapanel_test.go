package hapanel

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
	o := Options{Domain: "dogear.example.com", HTTPS: true, Port: "8443", API: api.URL, Token: "token", Lang: "pl", Text: "Otwórz Dogear", Logger: slog.New(slog.NewTextHandler(&log, nil))}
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
