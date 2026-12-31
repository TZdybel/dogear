//go:build e2e

package fetch

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
)

// adapt leads all names to the made-up websites of the end-to-end tests, so that
// these never reach the internet. Only a build with the tag "e2e" has this file.
//
// DOGEAR_E2E_WEB holds two addresses, for HTTP and for HTTPS:
// "127.0.0.1:1234,127.0.0.1:1235". Addresses in numbers and "localhost" go the
// usual way, so that the tests can see them refused.
func adapt(c *Client) {
	slog.Warn("this build is only for tests: links lead to made-up websites")
	plain, secure, _ := strings.Cut(os.Getenv("DOGEAR_E2E_WEB"), ",")
	usual, dialer := c.dial, &net.Dialer{}
	c.dial = func(ctx context.Context, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if at, err := netip.ParseAddrPort(address); err == nil && public(at) {
			return nil, ErrForbiddenAddress // it would be a real one
		} else if err == nil || host == "localhost" {
			return usual(ctx, address)
		}
		to := map[string]string{"80": plain, "443": secure}[port]
		if to == "" {
			return nil, ErrForbiddenAddress
		}
		return dialer.DialContext(ctx, "tcp4", to)
	}
	c.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
}
