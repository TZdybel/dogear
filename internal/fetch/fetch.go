// Package fetch downloads what links point to. Anyone can share any link,
// so it never reaches devices on the home network, and what it downloads is
// limited in size and time.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

var (
	// ErrForbiddenAddress means that a link leads to an address that is not
	// on the public internet.
	ErrForbiddenAddress = errors.New("address is not on the public internet")
	// ErrTooLarge means that there is more to download than allowed.
	ErrTooLarge = errors.New("download too large")
)

// StatusError is an answer other than success.
type StatusError struct{ Code int }

func (e StatusError) Error() string { return fmt.Sprintf("server answered %d", e.Code) }

const (
	maxRedirects = 5
	timeout      = 20 * time.Second
	// Some websites refuse clients that don't name a browser.
	userAgent = "Mozilla/5.0 (compatible; Dogear; +https://github.com/TZdybel/dogear)"
)

// Client downloads from the public internet only.
type Client struct {
	http *http.Client
	dial func(ctx context.Context, address string) (net.Conn, error)
	// allowed decides about every address that is about to be connected to.
	allowed func(netip.AddrPort) bool
}

// New returns a client with all protections.
func New() *Client {
	c := &Client{allowed: public}
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// This runs after the name was resolved and before the connection is
		// made, for every redirect too. So a name that points into the home
		// network, or changes between two look-ups, doesn't get through.
		Control: func(_, address string, _ syscall.RawConn) error {
			at, err := netip.ParseAddrPort(address)
			if err != nil || !c.allowed(at) {
				return ErrForbiddenAddress
			}
			return nil
		},
	}
	c.dial = func(ctx context.Context, address string) (net.Conn, error) {
		// IPv4 only: home devices can have public IPv6 addresses, which
		// nothing tells apart from those of websites.
		return dialer.DialContext(ctx, "tcp4", address)
	}
	c.http = &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: nil, // a proxy would make the connection instead of us
			DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
				return c.dial(ctx, address)
			},
			TLSHandshakeTimeout:    10 * time.Second,
			ResponseHeaderTimeout:  15 * time.Second,
			MaxResponseHeaderBytes: 256 << 10,
			MaxIdleConns:           4,
			IdleConnTimeout:        30 * time.Second,
			ForceAttemptHTTP2:      true,
		},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			return checkURL(r.URL)
		},
	}
	adapt(c)
	return c
}

// special are ranges that are global by their form but lead elsewhere.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // shared by providers, also used by VPNs
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), // with 255.255.255.255
}

func public(at netip.AddrPort) bool {
	if at.Port() != 80 && at.Port() != 443 {
		return false
	}
	a := at.Addr().Unmap()
	if !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range special {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func checkURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ErrForbiddenAddress
	}
	return nil
}

// File is something downloaded.
type File struct {
	URL  string // after redirects
	Type string // as the server calls it
	Data []byte
}

// Get downloads at most limit bytes.
func (c *Client) Get(ctx context.Context, link string, limit int64) (*File, error) {
	resp, err := c.do(ctx, c.http, link)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, StatusError{resp.StatusCode}
	}
	// The limit counts after decompression.
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, plain(err)
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return &File{URL: resp.Request.URL.String(), Type: resp.Header.Get("Content-Type"), Data: data}, nil
}

// Follow returns the address a short link leads to. It stops at the first
// address that is final and downloads no page.
func (c *Client) Follow(ctx context.Context, link string, final func(string) bool) (string, error) {
	follower := *c.http
	reached := ""
	follower.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if err := c.http.CheckRedirect(r, via); err != nil {
			return err
		}
		if reached = r.URL.String(); final(reached) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := c.do(ctx, &follower, link)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if reached == "" {
		return link, nil
	}
	return reached, nil
}

func (c *Client) do(ctx context.Context, client *http.Client, link string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, ErrForbiddenAddress
	}
	if err := checkURL(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "pl,en;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, plain(err)
	}
	return resp, nil
}

// plain keeps the address out of an error, because links can be private.
func plain(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}
