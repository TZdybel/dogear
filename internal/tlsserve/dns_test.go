package tlsserve

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/libdns/libdns"
)

type reply func() (*http.Response, error)

func (f reply) RoundTrip(*http.Request) (*http.Response, error) { return f() }

// TestDuckDNSHidesToken: the module puts the token into its errors, and
// CertMagic logs them.
func TestDuckDNSHidesToken(t *testing.T) {
	const token = "6a5b4c3d-0000-4000-8000-1234567890ab"
	before := http.DefaultClient.Transport
	defer func() { http.DefaultClient.Transport = before }()
	for name, c := range map[string]struct {
		token string
		reply reply
	}{
		"refused": {token, func() (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("KO"))}, nil
		}},
		"unreachable": {token, func() (*http.Response, error) { return nil, errors.New("no route") }},
		"wrong form":  {"short/token+", func() (*http.Response, error) { return nil, errors.New("not reached") }},
	} {
		http.DefaultClient.Transport = c.reply
		records := []libdns.Record{libdns.TXT{Name: "_acme-challenge.dogear", Text: "x"}}
		dns := DuckDNS(c.token)
		_, bare := dns.provider.(quiet).DNSProvider.AppendRecords(t.Context(), "duckdns.org.", records)
		if bare == nil || !strings.Contains(bare.Error(), c.token) {
			t.Errorf("%s: the module doesn't show the token any more, so this test proves nothing: %v", name, bare)
		}
		_, add := dns.provider.AppendRecords(t.Context(), "duckdns.org.", records)
		_, remove := dns.provider.DeleteRecords(t.Context(), "duckdns.org.", records)
		for _, err := range []error{add, remove} {
			if err == nil || strings.Contains(err.Error(), c.token) || !strings.Contains(err.Error(), "[redacted]") {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// syncBuffer is a log that another goroutine writes to.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestFailureNamesProvider: the line in the log names the service that the
// token is for.
func TestFailureNamesProvider(t *testing.T) {
	for want, dns := range map[string]DNS{"Cloudflare": Cloudflare("token"), "DuckDNS": DuckDNS("token")} {
		var log syncBuffer
		config, err := Config(t.Context(), Options{
			Domain: "dogear.duckdns.org", DNS: dns, DataDir: t.TempDir(),
			CA:     "http://127.0.0.1:1/directory", // nobody listens there
			Logger: slog.New(slog.NewTextHandler(&log, nil)),
		})
		if err != nil {
			t.Fatal(err)
		}
		if config.MinVersion == 0 || config.GetCertificate == nil {
			t.Errorf("%+v", config)
		}
		for end := time.Now().Add(20 * time.Second); log.String() == "" && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		if !strings.Contains(log.String(), "Check the "+want+" token") {
			t.Errorf("want %s in the log: %s", want, log.String())
		}
	}
}
