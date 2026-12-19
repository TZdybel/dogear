package tlsserve

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	// helloTime is how long a connection may stay silent at the start.
	helloTime = 10 * time.Second
	// tlsHandshake is the first byte of every TLS connection.
	tlsHandshake = 0x16
)

// RedirectPlain returns a listener for a server with HTTPS. It passes on
// connections that begin with TLS. One that speaks plain HTTP is sent to
// https://<domain> on the same port, whatever it asked for.
//
// Home Assistant can open an app only at its own address, for which there is
// no certificate. This is how its button still ends up in the right place.
func RedirectPlain(ln net.Listener, domain string) net.Listener {
	s := &splitter{Listener: ln, domain: domain, ready: make(chan net.Conn), done: make(chan struct{})}
	go s.run()
	return s
}

type splitter struct {
	net.Listener
	domain string
	ready  chan net.Conn
	done   chan struct{} // closed when no more connections come
	once   sync.Once
}

func (s *splitter) run() {
	defer s.once.Do(func() { close(s.done) })
	for {
		conn, err := s.Listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // such as too many open files: it passes
			select {
			case <-s.done:
				return
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}
		go s.sort(conn)
	}
}

// Accept returns the next connection that begins with TLS.
func (s *splitter) Accept() (net.Conn, error) {
	select {
	case conn := <-s.ready:
		return conn, nil
	case <-s.done:
		return nil, net.ErrClosed
	}
}

// Close stops listening. Connections that were passed on stay open.
func (s *splitter) Close() error {
	s.once.Do(func() { close(s.done) })
	return s.Listener.Close()
}

// sort waits for the first byte of a connection. It runs beside the others,
// so that a silent one keeps nobody waiting.
func (s *splitter) sort(conn net.Conn) {
	_ = conn.SetDeadline(time.Now().Add(helloTime))
	in := bufio.NewReader(conn)
	first, err := in.Peek(1)
	if err != nil {
		_ = conn.Close()
		return
	}
	if first[0] != tlsHandshake {
		s.redirect(conn, in)
		_ = conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{}) // the server has its own limits
	select {
	case s.ready <- &begun{Conn: conn, in: in}:
	case <-s.done:
		_ = conn.Close()
	}
}

// redirect answers one plain request. Nothing of it but the port is used.
func (s *splitter) redirect(conn net.Conn, in io.Reader) {
	r, err := http.ReadRequest(bufio.NewReader(io.LimitReader(in, 16<<10)))
	if err != nil {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		_, _ = io.WriteString(conn, "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	address := "https://" + s.domain
	if _, port, err := net.SplitHostPort(r.Host); err == nil {
		if n, err := strconv.ParseUint(port, 10, 16); err == nil && n != 443 && n != 0 {
			address += ":" + strconv.FormatUint(n, 10)
		}
	}
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 302 Found\r\nLocation: %s/\r\nCache-Control: no-store\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", address)
}

// begun is a connection whose first bytes were read already.
type begun struct {
	net.Conn
	in *bufio.Reader
}

func (c *begun) Read(b []byte) (int, error) { return c.in.Read(b) }
