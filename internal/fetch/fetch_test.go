package fetch

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestPublic(t *testing.T) {
	for address, want := range map[string]bool{
		"93.184.216.34:443": true, "1.1.1.1:80": true, "[::ffff:1.1.1.1]:443": true,
		"93.184.216.34:8080": false, "93.184.216.34:22": false,
		"127.0.0.1:80": false, "127.8.8.8:80": false, "0.0.0.0:80": false, "10.0.0.1:80": false, "172.16.0.1:443": false, "172.31.255.1:443": false,
		"192.168.1.1:80": false, "169.254.169.254:80": false, "100.64.0.1:80": false, "198.18.0.1:80": false, "224.0.0.1:80": false,
		"255.255.255.255:80": false, "240.0.0.1:80": false, "192.0.0.1:80": false,
		"[::1]:80": false, "[::ffff:192.168.1.1]:80": false, "[fe80::1]:80": false, "[fd00::1]:443": false,
		"[2606:4700::1111]:443": false, "[64:ff9b::c0a8:101]:443": false,
	} {
		if got := public(netip.MustParseAddrPort(address)); got != want {
			t.Errorf("%s: %v, want %v", address, got, want)
		}
	}
}

// TestHomeNetworkBlocked uses the real rules against a server on this
// computer, by address, by name and through a redirect.
func TestHomeNetworkBlocked(t *testing.T) {
	reached := false
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer inside.Close()
	port := inside.URL[strings.LastIndex(inside.URL, ":"):]
	c := New()
	for _, link := range []string{inside.URL, "http://localhost" + port, "http://localhost/", "http://127.1/", "http://2130706433/", "http://0x7f.1/", "http://[::1]" + port,
		"ftp://example.com/", "file:///etc/passwd", "http://user:pass@example.com/", "gopher://x/", ""} {
		if _, err := c.Get(context.Background(), link, 10); err == nil {
			t.Errorf("%q was opened", link)
		}
	}

	// A public page that redirects into the home network.
	c.allowed = func(at netip.AddrPort) bool {
		return at == netip.MustParseAddrPort(strings.TrimPrefix(inside.URL, "http://"))
	}
	target := "http://127.0.0.1:1/"
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, http.StatusFound) }))
	defer redirecting.Close()
	outside := netip.MustParseAddrPort(strings.TrimPrefix(redirecting.URL, "http://"))
	c.allowed = func(at netip.AddrPort) bool { return at == outside }
	for _, target = range []string{inside.URL, "http://localhost" + port, "file:///etc/passwd"} {
		_, err := c.Get(context.Background(), redirecting.URL, 10)
		if err == nil {
			t.Errorf("redirect to %s was followed", target)
		}
		if strings.HasPrefix(target, "http") && !errors.Is(err, ErrForbiddenAddress) {
			t.Errorf("redirect to %s: %v", target, err)
		}
		if _, err := c.Follow(context.Background(), redirecting.URL, func(string) bool { return false }); err == nil {
			t.Errorf("Follow went to %s", target)
		}
	}
	if reached {
		t.Error("the server inside was reached")
	}
}

func TestGetAndLimits(t *testing.T) {
	var zipped bytes.Buffer
	z := gzip.NewWriter(&zipped)
	_, _ = z.Write(bytes.Repeat([]byte("a"), 1<<20))
	_ = z.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<p>hello")) })
	mux.HandleFunc("/bomb", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(zipped.Bytes())
	})
	mux.HandleFunc("/short", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/post/1?x=1", http.StatusFound) })
	mux.HandleFunc("/post/1", func(http.ResponseWriter, *http.Request) { t.Error("Follow opened the page itself") })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	s := httptest.NewServer(mux)
	defer s.Close()
	c := New()
	c.allowed = func(netip.AddrPort) bool { return true }
	ctx := context.Background()

	f, err := c.Get(ctx, s.URL+"/page", 100)
	if err != nil || string(f.Data) != "<p>hello" || f.URL != s.URL+"/page" {
		t.Errorf("%+v %v", f, err)
	}
	if _, err := c.Get(ctx, s.URL+"/bomb", 10_000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("small download, large page: %v", err)
	}
	var status StatusError
	if _, err := c.Get(ctx, s.URL+"/nope", 100); !errors.As(err, &status) || status.Code != 404 {
		t.Errorf("missing page: %v", err)
	}
	if _, err := c.Get(ctx, s.URL+"/loop", 100); err == nil || strings.Contains(err.Error(), s.URL) {
		t.Errorf("endless redirect: %v", err)
	}
	if at, err := c.Follow(ctx, s.URL+"/short", func(l string) bool { return strings.Contains(l, "/post/") }); at != s.URL+"/post/1?x=1" || err != nil {
		t.Errorf("short link: %q %v", at, err)
	}
}
