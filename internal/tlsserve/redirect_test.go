package tlsserve

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRedirectPlain(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// A certificate for tests comes with httptest.
	h := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "the app") }))
	h.EnableHTTP2 = true
	_ = h.Listener.Close()
	h.Listener = RedirectPlain(ln, "dogear.example.com")
	h.StartTLS()
	at := ln.Addr().String()

	// A silent connection must not keep the others waiting.
	silent, err := net.Dial("tcp", at)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()

	res, err := h.Client().Get("https://" + at + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(body) != "the app" || res.ProtoMajor != 2 {
		t.Errorf("over TLS: %s %q", res.Proto, body)
	}

	plain := func(request string) string {
		conn, err := net.Dial("tcp", at)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = io.WriteString(conn, request)
		answer, _ := io.ReadAll(conn)
		return string(answer)
	}
	for request, want := range map[string]string{
		"GET / HTTP/1.1\r\nHost: homeassistant.local:443\r\n\r\n":                     "Location: https://dogear.example.com/\r\n",
		"GET /x HTTP/1.1\r\nHost: 192.168.1.47:8444\r\n\r\n":                          "Location: https://dogear.example.com:8444/\r\n",
		"GET http://evil.example/ HTTP/1.1\r\nHost: evil.example\r\n\r\n":             "Location: https://dogear.example.com/\r\n",
		"GET / HTTP/1.1\r\nHost: a:99999\r\n\r\n":                                     "Location: https://dogear.example.com/\r\n",
		"POST /links HTTP/1.1\r\nHost: a\r\nContent-Length: 4\r\n\r\nlink":            "400 Bad Request",
		"GET / HTTP/1.1\r\nHost: a\r\nX: " + strings.Repeat("x", 20<<10) + "\r\n\r\n": "",
		"nonsense\r\n\r\n": "",
	} {
		got := plain(request)
		if !strings.Contains(got, want) || want == "" && got != "" {
			t.Errorf("%.60q: got %q, want %q", request, got, want)
		}
	}

	// Closing ends it, also for someone who waits.
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Listener.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("after closing: %v", err)
	}
	if _, err := tls.Dial("tcp", at, &tls.Config{InsecureSkipVerify: true}); err == nil { //nolint:gosec // only whether it connects
		t.Error("still listening")
	}
	h.Close()
}
