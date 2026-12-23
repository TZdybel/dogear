package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log/slog"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// safeLog can be read while Dogear writes to it.
type safeLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *safeLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(b)
}

func (l *safeLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// app is Dogear while it runs.
type app struct {
	t       *testing.T
	address string // host and port
	log     *safeLog
	client  *http.Client
	stop    context.CancelFunc
	ended   chan error
}

// start runs Dogear with these environment variables and waits for an answer.
func start(t *testing.T, scheme string, env map[string]string) *app {
	t.Helper()
	env = maps.Clone(env)
	env["DOGEAR_LISTEN"] = freeAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{t: t, address: scheme + "://" + env["DOGEAR_LISTEN"], log: &safeLog{}, stop: cancel, ended: make(chan error, 1)}
	a.client = &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: env["DOGEAR_DOMAIN"]}},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	go func() {
		a.ended <- run(ctx, func(key string) string { return env[key] }, slog.New(slog.NewTextHandler(a.log, nil)))
	}()
	t.Cleanup(cancel)
	for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		select {
		case err := <-a.ended:
			t.Fatalf("Dogear ended: %v\n%s", err, a.log)
		default:
		}
		if conn, err := net.DialTimeout("tcp", env["DOGEAR_LISTEN"], time.Second); err == nil {
			_ = conn.Close()
			return a
		}
	}
	t.Fatalf("Dogear does not listen\n%s", a.log)
	return nil
}

func freeAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

// end stops Dogear as Docker does, and waits until it is gone.
func (a *app) end() {
	a.t.Helper()
	a.stop()
	select {
	case err := <-a.ended:
		if err != nil {
			a.t.Errorf("ended with %v", err)
		}
	case <-time.After(20 * time.Second):
		a.t.Fatal("does not end")
	}
	if strings.Contains(a.log.String(), "level=ERROR") {
		a.t.Errorf("errors in the log:\n%s", a.log)
	}
}

// ask sends a request, with a form if there is one.
func (a *app) ask(host, path string, form url.Values) (status int, header http.Header, text string) {
	a.t.Helper()
	method, body := http.MethodGet, ""
	if form != nil {
		method, body = http.MethodPost, form.Encode()
	}
	req, err := http.NewRequestWithContext(context.Background(), method, a.address+path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if host != "" {
		req.Host = host
	}
	resp, err := a.client.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	all, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(all)
}

// TestStartAndStop runs the whole program twice on the same folder.
func TestStartAndStop(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	env := map[string]string{"DOGEAR_DATA_DIR": dir}
	a := start(t, "http", env)
	if status, _, _ := a.ask("", "/", nil); status != http.StatusOK {
		t.Errorf("first page: %d", status)
	}
	if status, _, _ := a.ask("evil.example", "/", nil); status != http.StatusMisdirectedRequest {
		t.Errorf("foreign host: %d", status)
	}
	status, header, _ := a.ask("", "/recipes", url.Values{"title": {"Carrot soup"}, "row_kind": {"ingredient"}, "row_id": {""}, "row_text": {"2 carrots"}})
	at := strings.TrimSuffix(header.Get("Location"), "?saved=1")
	if status != http.StatusSeeOther || at == "" {
		t.Fatalf("saving: %d to %q", status, at)
	}
	a.end()

	for _, name := range []string{"dogear.db", "pictures", "videos", "snapshots"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
	a = start(t, "http", env)
	if _, _, page := a.ask("", at, nil); !strings.Contains(page, "Carrot soup") || !strings.Contains(page, "carrots") {
		t.Errorf("the recipe is gone:\n%s", page)
	}
	a.end()
}

// TestStartWithKeyAndCertificate has the import worker and HTTPS as well. No
// link is imported, so nothing goes to Google.
func TestStartWithKeyAndCertificate(t *testing.T) {
	const domain, key = "dogear.example.com", "not-a-real-key-0123456789"
	cert, private := certificate(t, domain)
	a := start(t, "https", map[string]string{
		"DOGEAR_DATA_DIR": t.TempDir(), "DOGEAR_DOMAIN": domain, "DOGEAR_TLS_CERT_FILE": cert, "DOGEAR_TLS_KEY_FILE": private,
		"DOGEAR_GEMINI_API_KEY": key, "DOGEAR_HA_TOKEN": key, "DOGEAR_LANGUAGE": "pl",
	})
	status, header, page := a.ask(domain, "/add", nil)
	if status != http.StatusOK || header.Get("Strict-Transport-Security") == "" || !strings.Contains(page, `lang="pl"`) || !strings.Contains(page, `name="video"`) {
		t.Errorf("%d %v\n%s", status, header, page)
	}
	a.end()
	if strings.Contains(a.log.String(), key) {
		t.Error("a key is in the log")
	}
}

// TestCannotStart: a mistake ends the program with a reason.
func TestCannotStart(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for want, env := range map[string]map[string]string{
		"domain is required": {"DOGEAR_TLS": "true"},
		"data folder":        {"DOGEAR_DATA_DIR": filepath.Join(file, "data")},
		"listening on":       {"DOGEAR_LISTEN": taken.Addr().String()},
		"setting up HTTPS":   {"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS_CERT_FILE": file, "DOGEAR_TLS_KEY_FILE": file},
	} {
		all := map[string]string{"DOGEAR_DATA_DIR": t.TempDir(), "DOGEAR_LISTEN": "127.0.0.1:0"}
		maps.Copy(all, env)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := run(ctx, func(key string) string { return all[key] }, slog.New(slog.DiscardHandler))
		cancel()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// certificate writes a certificate and its key for a test.
func certificate(t *testing.T, name string) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, &c, &c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	for file, block := range map[string]*pem.Block{certFile: {Type: "CERTIFICATE", Bytes: der}, keyFile: {Type: "PRIVATE KEY", Bytes: private}} {
		if err := os.WriteFile(file, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return certFile, keyFile
}
