package fetch

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Proxy lets another program download under the rules of Client: only from
// public addresses, only over HTTPS, and not more than a limit in all. It
// listens on this machine only and wants a password, which changes each time.
type Proxy struct {
	// URL is the proxy's address with the password, for the other program.
	URL string

	client   *Client
	password string
	server   *http.Server
	left     atomic.Int64 // bytes that may still be downloaded
	refused  atomic.Bool

	mu     sync.Mutex
	open   map[net.Conn]bool
	closed bool
}

// Proxy starts a proxy that passes on at most limit bytes. Close ends it.
func (c *Client) Proxy(ctx context.Context, limit int64) (*Proxy, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &Proxy{client: c, password: rand.Text(), open: map[net.Conn]bool{}}
	p.left.Store(limit)
	p.URL = "http://dogear:" + p.password + "@" + ln.Addr().String()
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() { _ = p.server.Serve(ln) }()
	return p, nil
}

// TooLarge reports whether the limit was reached.
func (p *Proxy) TooLarge() bool { return p.left.Load() < 0 }

// Refused reports whether an address was asked for that is not allowed.
func (p *Proxy) Refused() bool { return p.refused.Load() }

// Close ends the proxy and every connection through it.
func (p *Proxy) Close() {
	_ = p.server.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for c := range p.open {
		_ = c.Close()
	}
}

// keep remembers a connection, so that Close can end it. It returns false if
// the proxy has ended already.
func (p *Proxy) keep(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.open[c] = true
	}
	return !p.closed
}

func (p *Proxy) drop(c net.Conn) {
	_ = c.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.open, c)
}

// ServeHTTP connects the program to a server. It knows only CONNECT, which
// is how clients ask a proxy for HTTPS.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("dogear:"+p.password))
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(want)) != 1 {
		w.Header().Set("Proxy-Authenticate", `Basic realm="dogear"`)
		w.WriteHeader(http.StatusProxyAuthRequired)
		return
	}
	_, port, err := net.SplitHostPort(r.Host)
	if r.Method != http.MethodConnect || err != nil || port != "443" {
		p.refused.Store(true)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	out, err := p.client.dial(r.Context(), r.Host)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, ErrForbiddenAddress) {
			p.refused.Store(true)
			status = http.StatusForbidden
		}
		w.WriteHeader(status)
		return
	}
	defer p.drop(out)
	in, early, err := http.NewResponseController(w).Hijack()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer p.drop(in)
	if !p.keep(out) || !p.keep(in) {
		return
	}
	if _, err := io.WriteString(in, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	go func() {
		_, _ = io.Copy(out, early) // what the program sends, also before our answer
		if half, ok := out.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
	}()
	_, _ = io.Copy(in, &counted{out, &p.left})
}

// counted stops reading when nothing is left of the limit.
type counted struct {
	r    io.Reader
	left *atomic.Int64
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	if c.left.Add(-int64(n)) < 0 {
		return 0, ErrTooLarge
	}
	return n, err
}
