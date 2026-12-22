package tlsserve

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/caddyserver/certmagic"
	"github.com/libdns/cloudflare"
	"github.com/libdns/duckdns"
	"github.com/libdns/libdns"
)

// DNS is a service that manages the domain's DNS. Dogear proves there that
// the domain is its own. Another one needs its libdns module, a function like
// these two, and a setting for its token.
type DNS struct {
	name     string // for messages
	provider certmagic.DNSProvider
}

// Cloudflare is for a domain whose DNS is at Cloudflare.
func Cloudflare(token string) DNS {
	return DNS{"Cloudflare", quiet{&cloudflare.Provider{APIToken: token}, token}}
}

// DuckDNS is for a free name that ends in .duckdns.org.
func DuckDNS(token string) DNS {
	return DNS{"DuckDNS", quiet{&duckdns.Provider{APIToken: token}, token}}
}

// quiet keeps the token out of errors, because CertMagic logs them. The one
// for DuckDNS puts the token into them, as a part of the address it asked.
type quiet struct {
	certmagic.DNSProvider
	token string
}

func (q quiet) AppendRecords(ctx context.Context, zone string, records []libdns.Record) ([]libdns.Record, error) {
	done, err := q.DNSProvider.AppendRecords(ctx, zone, records)
	return done, q.hide(err)
}

func (q quiet) DeleteRecords(ctx context.Context, zone string, records []libdns.Record) ([]libdns.Record, error) {
	done, err := q.DNSProvider.DeleteRecords(ctx, zone, records)
	return done, q.hide(err)
}

// hide returns a new error, because the old one would still hold the token.
func (q quiet) hide(err error) error {
	if err == nil || q.token == "" {
		return err
	}
	return errors.New(strings.NewReplacer(q.token, "[redacted]", url.QueryEscape(q.token), "[redacted]").Replace(err.Error()))
}
