package tlsserve

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testDomain = "dogear.example.com"

// pair is a certificate made for a test, as PEM.
type pair struct{ cert, key []byte }

func newPair(t *testing.T, name string, until time.Time) pair {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	c := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: until.Add(-90 * 24 * time.Hour), NotAfter: until}
	der, err := x509.CreateCertificate(rand.Reader, &c, &c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pair{
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}),
	}
}

// certFiles are files in a temporary folder and a clock that a test moves.
type certFiles struct {
	t    *testing.T
	opts FileOptions
	log  bytes.Buffer
	now  time.Time
}

func newCertFiles(t *testing.T) *certFiles {
	dir := t.TempDir()
	c := &certFiles{t: t, now: time.Now()}
	c.opts = FileOptions{
		Domain: testDomain, CertFile: filepath.Join(dir, "fullchain.pem"), KeyFile: filepath.Join(dir, "privkey.pem"),
		Logger: slog.New(slog.NewTextHandler(&c.log, nil)),
	}
	return c
}

func (c *certFiles) write(name string, data []byte) {
	c.t.Helper()
	if err := os.WriteFile(name, data, 0o600); err != nil {
		c.t.Fatal(err)
	}
	// Two writes in one tick of the file system's clock must still differ.
	c.now = c.now.Add(time.Second)
	if err := os.Chtimes(name, c.now, c.now); err != nil {
		c.t.Fatal(err)
	}
}

func (c *certFiles) open() *files {
	c.t.Helper()
	f, err := openFiles(c.opts)
	if err != nil {
		c.t.Fatal(err)
	}
	f.now = func() time.Time { return c.now }
	f.checked = c.now
	return f
}

// serves returns the certificate that a new connection would get, as PEM.
func (c *certFiles) serves(f *files) []byte {
	c.t.Helper()
	cert, err := f.certificate(nil)
	if err != nil {
		c.t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
}

func (c *certFiles) warnings() int { return strings.Count(c.log.String(), "level=WARN") }

func TestFilesServe(t *testing.T) {
	c := newCertFiles(t)
	p := newPair(t, testDomain, time.Now().Add(time.Hour))
	c.write(c.opts.CertFile, p.cert)
	c.write(c.opts.KeyFile, p.key)
	config, err := Files(c.opts)
	if err != nil {
		t.Fatal(err)
	}

	// As in main: behind RedirectPlain, with the server's own HTTP/2.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{TLSConfig: config, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "the app") })}
	go func() { _ = srv.ServeTLS(RedirectPlain(ln, testDomain), "", "") }()
	defer func() { _ = srv.Close() }()

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(p.cert)
	client := http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: testDomain}, ForceAttemptHTTP2: true}}
	res, err := client.Get("https://" + ln.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(body) != "the app" || res.ProtoMajor != 2 {
		t.Errorf("%s %q", res.Proto, body)
	}
	if conn, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{RootCAs: roots, ServerName: testDomain, MaxVersion: tls.VersionTLS11}); err == nil {
		_ = conn.Close()
		t.Error("TLS 1.1 was accepted")
	}
	if c.warnings() != 0 || strings.Contains(c.log.String(), "PRIVATE") {
		t.Errorf("log: %s", &c.log)
	}
}

func TestFilesReplaced(t *testing.T) {
	c := newCertFiles(t)
	until := time.Now().Add(1000 * time.Hour)
	old, renewed := newPair(t, testDomain, until), newPair(t, testDomain, until)
	c.write(c.opts.CertFile, old.cert)
	c.write(c.opts.KeyFile, old.key)
	f := c.open()

	// A renewal writes one file after the other.
	c.write(c.opts.CertFile, renewed.cert)
	if !bytes.Equal(c.serves(f), old.cert) || c.warnings() != 0 {
		t.Error("the files were looked at again before a minute had passed")
	}
	for range 3 {
		c.now = c.now.Add(checkEvery)
		if !bytes.Equal(c.serves(f), old.cert) {
			t.Fatal("half of a renewal was used")
		}
	}
	if c.warnings() != 1 {
		t.Errorf("want one warning, not one a minute: %s", &c.log)
	}
	c.write(c.opts.KeyFile, renewed.key)
	c.now = c.now.Add(checkEvery)
	if !bytes.Equal(c.serves(f), renewed.cert) {
		t.Errorf("the renewed certificate is not served: %s", &c.log)
	}

	// Broken, then gone: the last good pair stays.
	c.write(c.opts.KeyFile, []byte("nonsense"))
	c.now = c.now.Add(checkEvery)
	if !bytes.Equal(c.serves(f), renewed.cert) || c.warnings() != 2 {
		t.Errorf("after a broken key: %s", &c.log)
	}
	if err := os.Remove(c.opts.KeyFile); err != nil {
		t.Fatal(err)
	}
	c.now = c.now.Add(checkEvery)
	if !bytes.Equal(c.serves(f), renewed.cert) || c.warnings() != 3 {
		t.Errorf("after the key was deleted: %s", &c.log)
	}

	// A key that must not be read is not used either.
	f.Check = func(string) error { return errors.New("open to others") }
	c.write(c.opts.CertFile, old.cert)
	c.write(c.opts.KeyFile, old.key)
	c.now = c.now.Add(checkEvery)
	if !bytes.Equal(c.serves(f), renewed.cert) || !strings.Contains(c.log.String(), "open to others") {
		t.Errorf("a refused key was used: %s", &c.log)
	}
	if strings.Contains(c.log.String(), "nonsense") || strings.Contains(c.log.String(), "PRIVATE") {
		t.Errorf("the key's content is in the log: %s", &c.log)
	}
}

func TestFilesWarn(t *testing.T) {
	for name, c := range map[string]struct {
		domain string
		until  time.Duration
		want   string
	}{
		"right":       {testDomain, time.Hour, ""},
		"wildcard":    {"*.example.com", time.Hour, ""},
		"wrong name":  {"other.example.com", time.Hour, "not for Dogear's domain"},
		"expired":     {testDomain, -time.Hour, "expired on"},
		"expires now": {testDomain, 30 * time.Second, "expired on"}, // while Dogear runs
	} {
		t.Run(name, func(t *testing.T) {
			files := newCertFiles(t)
			p := newPair(t, c.domain, files.now.Add(c.until))
			files.write(files.opts.CertFile, p.cert)
			files.write(files.opts.KeyFile, p.key)
			f := files.open()
			if name == "expires now" && files.warnings() != 0 {
				t.Errorf("too early: %s", &files.log)
			}
			for range 2 {
				files.now = files.now.Add(checkEvery)
				if !bytes.Equal(files.serves(f), p.cert) {
					t.Error("the certificate is not served")
				}
			}
			if c.want == "" && files.warnings() != 0 || c.want != "" && (files.warnings() != 1 || !strings.Contains(files.log.String(), c.want)) {
				t.Errorf("want one warning with %q: %s", c.want, &files.log)
			}
		})
	}
}

func TestFilesRefusedAtStart(t *testing.T) {
	good, other := newPair(t, testDomain, time.Now().Add(time.Hour)), newPair(t, testDomain, time.Now().Add(time.Hour))
	for name, c := range map[string]struct {
		cert, key []byte // nil for no file
		check     error
	}{
		"no certificate": {nil, good.key, nil},
		"no key":         {good.cert, nil, nil},
		"not a pair":     {good.cert, other.key, nil},
		"files swapped":  {good.key, good.cert, nil},
		"empty":          {[]byte{}, []byte{}, nil},
		"open to others": {good.cert, good.key, errors.New("open to others")},
		"broken key":     {good.cert, []byte("nonsense"), nil},
	} {
		t.Run(name, func(t *testing.T) {
			files := newCertFiles(t)
			if c.cert != nil {
				files.write(files.opts.CertFile, c.cert)
			}
			if c.key != nil {
				files.write(files.opts.KeyFile, c.key)
			}
			if c.check != nil {
				files.opts.Check = func(string) error { return c.check }
			}
			_, err := Files(files.opts)
			if err == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(err.Error(), "nonsense") || strings.Contains(err.Error(), "BEGIN") {
				t.Errorf("the error shows the key: %v", err)
			}
		})
	}
}
