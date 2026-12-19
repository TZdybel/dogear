package fetch

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

// through returns a client that uses the proxy, like yt-dlp does.
func through(t *testing.T, server *httptest.Server, address string) *http.Client {
	t.Helper()
	at, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	transport := server.Client().Transport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(at)
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

func TestProxy(t *testing.T) {
	reached := 0
	inside := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached++
		_, _ = w.Write(bytes.Repeat([]byte("x"), 100_000))
	}))
	defer inside.Close()

	// The real rules: nothing on this computer or in the home network.
	c := New()
	p, err := c.Proxy(context.Background(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !strings.Contains(p.URL, "@127.0.0.1:") {
		t.Errorf("listens on %s", p.URL)
	}
	browser := through(t, inside, p.URL)
	for _, link := range []string{inside.URL, "https://localhost/", "https://127.0.0.1/", "https://192.168.1.1/", "https://10.0.0.1/", "https://[::1]/", "http://example.com/", "http://127.0.0.1/"} {
		resp, err := browser.Get(link)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 400 {
				t.Errorf("%s was opened", link)
			}
		}
	}
	if reached != 0 || !p.Refused() {
		t.Errorf("reached %d times, refused %v", reached, p.Refused())
	}

	// Without the password nobody gets through.
	open, _ := url.Parse(p.URL)
	open.User = nil
	if resp, err := through(t, inside, open.String()).Get("https://example.com/"); err == nil {
		_ = resp.Body.Close()
		t.Error("worked without a password")
	}
}

// TestProxyLimit lets one address through and counts.
func TestProxyLimit(t *testing.T) {
	outside := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), 100_000))
	}))
	defer outside.Close()
	c := New()
	server := netip.MustParseAddrPort(strings.TrimPrefix(outside.URL, "https://"))
	c.allowed = func(netip.AddrPort) bool { return true }
	dial := c.dial
	c.dial = func(ctx context.Context, _ string) (net.Conn, error) { return dial(ctx, server.String()) }
	p, err := c.Proxy(context.Background(), 250_000)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	browser := through(t, outside, p.URL)
	get := func() error {
		resp, err := browser.Get("https://example.com/")
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	for range 2 {
		if err := get(); err != nil || p.TooLarge() {
			t.Fatalf("within the limit: %v, too large %v", err, p.TooLarge())
		}
	}
	if err := get(); err == nil || !p.TooLarge() {
		t.Errorf("above the limit: %v, too large %v", err, p.TooLarge())
	}
}
