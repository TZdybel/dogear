// Package config loads Dogear's settings from environment variables and,
// optionally, from a JSON options file (Home Assistant writes one to
// /data/options.json). Environment variables win over the file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
)

// Secret holds a value that must never appear in logs or error messages.
// Every formatting path prints a placeholder; call Reveal to get the value.
type Secret string

const redacted = "[redacted]"

// Reveal returns the secret value. Use it only where the value is needed.
func (s Secret) Reveal() string { return string(s) }

// String implements fmt.Stringer.
func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return redacted
}

// GoString implements fmt.GoStringer, so %#v is redacted too.
func (s Secret) GoString() string { return strconv.Quote(s.String()) }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(s.String()) }

// MarshalJSON keeps the secret out of any JSON output.
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(s.String()) }

// Config is the validated configuration of one Dogear instance.
type Config struct {
	// Domain is the public host name, used for the certificate and as the
	// only accepted Host header.
	Domain string
	// TLS turns on the built-in HTTPS with a CertMagic certificate.
	TLS bool
	// CloudflareToken is the API token for the DNS-01 challenge.
	CloudflareToken Secret
	// ACMEEmail is an optional contact address for the ACME account.
	ACMEEmail string
	// Language is the interface language code, such as "en" or "pl".
	Language string
	// Location is the time zone used to show times.
	Location *time.Location
	// Listen is the address the server listens on, such as ":8443".
	Listen string
	// DataDir is the one folder where Dogear stores everything.
	DataDir string
}

// options mirrors the JSON options file. Pointers tell "unset" from "empty".
type options struct {
	Domain             *string `json:"domain"`
	BuiltinHTTPS       *bool   `json:"builtin_https"`
	CloudflareAPIToken *string `json:"cloudflare_api_token"`
	ACMEEmail          *string `json:"acme_email"`
	Language           *string `json:"language"`
	Timezone           *string `json:"timezone"`
}

// Load reads the configuration. getenv and readFile are injected for tests;
// pass os.Getenv and os.ReadFile in production.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	var opts options
	if path := getenv("DOGEAR_OPTIONS_FILE"); path != "" {
		data, err := readFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("reading options file: %w", err)
		}
		if err := json.Unmarshal(data, &opts); err != nil {
			// The error text could quote file content; keep it out.
			return Config{}, fmt.Errorf("options file %s is not valid JSON", path)
		}
	}

	pick := func(env string, opt *string, def string) string {
		if v, ok := lookup(getenv, env); ok {
			return v
		}
		if opt != nil && *opt != "" {
			return *opt
		}
		return def
	}

	cfg := Config{
		Domain:    strings.ToLower(strings.TrimSpace(pick("DOGEAR_DOMAIN", opts.Domain, ""))),
		ACMEEmail: strings.TrimSpace(pick("DOGEAR_ACME_EMAIL", opts.ACMEEmail, "")),
		Language:  strings.ToLower(strings.TrimSpace(pick("DOGEAR_LANGUAGE", opts.Language, "en"))),
		Listen:    pick("DOGEAR_LISTEN", nil, ":8443"),
		DataDir:   pick("DOGEAR_DATA_DIR", nil, "/data"),
	}

	cfg.TLS = true
	if opts.BuiltinHTTPS != nil {
		cfg.TLS = *opts.BuiltinHTTPS
	}
	if v, ok := lookup(getenv, "DOGEAR_TLS"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("DOGEAR_TLS must be true or false, got %q", v)
		}
		cfg.TLS = b
	}

	token, err := loadToken(getenv, readFile, opts.CloudflareAPIToken)
	if err != nil {
		return Config{}, err
	}
	cfg.CloudflareToken = token

	tz := pick("DOGEAR_TIMEZONE", opts.Timezone, getenv("TZ"))
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return Config{}, fmt.Errorf("unknown time zone %q", tz)
	}
	cfg.Location = loc

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func lookup(getenv func(string) string, key string) (string, bool) {
	v := getenv(key)
	return v, v != ""
}

func loadToken(getenv func(string) string, readFile func(string) ([]byte, error), opt *string) (Secret, error) {
	if v := getenv("DOGEAR_CLOUDFLARE_API_TOKEN"); v != "" {
		return Secret(strings.TrimSpace(v)), nil
	}
	if path := getenv("DOGEAR_CLOUDFLARE_API_TOKEN_FILE"); path != "" {
		data, err := readFile(path)
		if err != nil {
			return "", fmt.Errorf("reading DOGEAR_CLOUDFLARE_API_TOKEN_FILE: %w", err)
		}
		return Secret(strings.TrimSpace(string(data))), nil
	}
	if opt != nil {
		return Secret(strings.TrimSpace(*opt)), nil
	}
	return "", nil
}

func (c Config) validate() error {
	if c.Domain == "" {
		return errors.New("domain is required: set DOGEAR_DOMAIN or the domain option")
	}
	if !validHostname(c.Domain) {
		return fmt.Errorf("domain %q must be a plain host name such as dogear.example.com, without scheme or port", c.Domain)
	}
	if c.TLS && c.CloudflareToken == "" {
		return errors.New("built-in HTTPS needs a Cloudflare API token: set DOGEAR_CLOUDFLARE_API_TOKEN or the cloudflare_api_token option, or turn built-in HTTPS off")
	}
	if c.Listen == "" {
		return errors.New("DOGEAR_LISTEN must not be empty")
	}
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return fmt.Errorf("DOGEAR_LISTEN %q must look like :8443 or 0.0.0.0:8443", c.Listen)
	}
	if c.DataDir == "" {
		return errors.New("DOGEAR_DATA_DIR must not be empty")
	}
	return nil
}

// validHostname accepts DNS names made of letters, digits and hyphens,
// with at least one dot, as required for a public certificate.
func validHostname(h string) bool {
	if len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for label := range strings.SplitSeq(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

// LogAttrs describes the configuration for the start-up log line.
// It never includes the token, only whether one is set.
func (c Config) LogAttrs() []any {
	return []any{
		"domain", c.Domain,
		"builtin_https", c.TLS,
		"cloudflare_token_set", c.CloudflareToken != "",
		"language", c.Language,
		"timezone", c.Location.String(),
		"listen", c.Listen,
		"data_dir", c.DataDir,
	}
}
