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
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/homeassistant"
)

// Secret holds a value that must never appear in logs or error messages.
// Every formatting path prints a placeholder; call Reveal to get the value.
type Secret string

const redacted = "[redacted]"

// certFolder is where the image expects Home Assistant's folder for
// certificates. The folder above it is closed to other users, so that yt-dlp
// can't read a private key in it, whatever the file's own permissions are.
const certFolder = "/private/ssl"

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
	// only accepted Host header. It is empty in browser-only mode: Dogear is
	// then opened at the computer's address, without HTTPS.
	Domain string
	// TLS turns on the built-in HTTPS.
	TLS bool
	// CloudflareToken or DuckDNSToken is the API token for the DNS-01
	// challenge. At most one of them is set.
	CloudflareToken Secret
	DuckDNSToken    Secret
	// CertFile and KeyFile are the user's own certificate with its full chain
	// and its private key. Without them, CertMagic gets a certificate.
	CertFile string
	KeyFile  string
	// ACMEEmail is an optional contact address for the ACME account.
	ACMEEmail string
	// GeminiKey is the key for the AI that reads recipes. Without it, links
	// are only saved.
	GeminiKey Secret
	// GeminiModel is the AI model, or "" for the one Dogear was tested with.
	GeminiModel string
	// Language is the interface language code, such as "en" or "pl".
	Language string
	// Location is the time zone used to show times.
	Location *time.Location
	// Listen is the address the server listens on, such as ":8443".
	Listen string
	// DataDir is the one folder where Dogear stores everything.
	DataDir string
	// ShoppingListButton shows the shopping list under a recipe's
	// ingredients. Off, there is neither the button nor the page.
	ShoppingListButton bool
	// ShoppingList is the script or to-do list in Home Assistant that
	// ingredients can be sent to, such as todo.shopping_list, or "".
	ShoppingList string
	// HomeAssistantURL and HomeAssistantToken reach Home Assistant's API.
	// The token is always one that the user made and gave to Dogear.
	HomeAssistantURL   string
	HomeAssistantToken Secret
}

// options mirrors the JSON options file. Pointers tell "unset" from "empty".
type options struct {
	Domain             *string `json:"domain"`
	BuiltinHTTPS       *bool   `json:"builtin_https"`
	CloudflareAPIToken *string `json:"cloudflare_api_token"`
	DuckDNSToken       *string `json:"duckdns_token"`
	CertFile           *string `json:"certfile"`
	KeyFile            *string `json:"keyfile"`
	ACMEEmail          *string `json:"acme_email"`
	GeminiAPIKey       *string `json:"gemini_api_key"`
	GeminiModel        *string `json:"gemini_model"`
	Language           *string `json:"language"`
	Timezone           *string `json:"timezone"`
	ShoppingList       *string `json:"shopping_list"`
	ShoppingListButton *bool   `json:"shopping_list_button"`
	HAURL              *string `json:"ha_url"`
	HAToken            *string `json:"ha_token"`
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
		GeminiModel: strings.TrimSpace(pick("DOGEAR_GEMINI_MODEL", opts.GeminiModel, "")),
		Domain:      strings.ToLower(strings.TrimSpace(pick("DOGEAR_DOMAIN", opts.Domain, ""))),
		ACMEEmail:   strings.TrimSpace(pick("DOGEAR_ACME_EMAIL", opts.ACMEEmail, "")),
		Language:    strings.ToLower(strings.TrimSpace(pick("DOGEAR_LANGUAGE", opts.Language, "en"))),
		Listen:      pick("DOGEAR_LISTEN", nil, ":8443"),
		DataDir:     pick("DOGEAR_DATA_DIR", nil, "/data"),

		ShoppingList:     strings.TrimSpace(pick("DOGEAR_SHOPPING_LIST", opts.ShoppingList, "")),
		HomeAssistantURL: strings.TrimSpace(pick("DOGEAR_HA_URL", opts.HAURL, "")),
	}

	var err error
	if cfg.CertFile, err = certPath(getenv, "DOGEAR_TLS_CERT_FILE", "certfile", opts.CertFile); err != nil {
		return Config{}, err
	}
	if cfg.KeyFile, err = certPath(getenv, "DOGEAR_TLS_KEY_FILE", "keyfile", opts.KeyFile); err != nil {
		return Config{}, err
	}

	cfg.TLS = true
	askedForTLS := false
	if opts.BuiltinHTTPS != nil {
		cfg.TLS = *opts.BuiltinHTTPS
	}
	if v, ok := lookup(getenv, "DOGEAR_TLS"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("DOGEAR_TLS must be true or false, got %q", v)
		}
		cfg.TLS, askedForTLS = b, b
	}

	cfg.ShoppingListButton = true
	if opts.ShoppingListButton != nil {
		cfg.ShoppingListButton = *opts.ShoppingListButton
	}
	if v, ok := lookup(getenv, "DOGEAR_SHOPPING_LIST_BUTTON"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("DOGEAR_SHOPPING_LIST_BUTTON must be true or false, got %q", v)
		}
		cfg.ShoppingListButton = b
	}

	if cfg.CloudflareToken, err = loadSecret(getenv, readFile, "DOGEAR_CLOUDFLARE_API_TOKEN", opts.CloudflareAPIToken); err != nil {
		return Config{}, err
	}
	if cfg.DuckDNSToken, err = loadSecret(getenv, readFile, "DOGEAR_DUCKDNS_TOKEN", opts.DuckDNSToken); err != nil {
		return Config{}, err
	}
	// Without a domain, Dogear runs in browser-only mode, but only if nothing
	// asks for HTTPS: an installation that loses its domain must not quietly
	// go on without it. builtin_https doesn't count, because it is on by
	// default in Home Assistant.
	if cfg.Domain == "" && !askedForTLS && !cfg.hasCertSource() &&
		getenv("DOGEAR_CLOUDFLARE_API_TOKEN_FILE") == "" && getenv("DOGEAR_DUCKDNS_TOKEN_FILE") == "" {
		cfg.TLS = false
	} else if cfg.Domain == "" {
		return Config{}, errors.New("domain is required for HTTPS: set DOGEAR_DOMAIN or the domain option. To use Dogear only in a browser, without HTTPS, leave out every setting for certificates and DOGEAR_TLS")
	}
	if cfg.GeminiKey, err = loadSecret(getenv, readFile, "DOGEAR_GEMINI_API_KEY", opts.GeminiAPIKey); err != nil {
		return Config{}, err
	}
	if cfg.HomeAssistantToken, err = loadSecret(getenv, readFile, "DOGEAR_HA_TOKEN", opts.HAToken); err != nil {
		return Config{}, err
	}
	// The Supervisor's own token is never used for this: Dogear's app doesn't
	// ask for Home Assistant's API, so that nothing reaches it unless the
	// user makes a token. Inside Home Assistant, its address is known.
	if cfg.HomeAssistantToken != "" && cfg.HomeAssistantURL == "" && getenv("SUPERVISOR_TOKEN") != "" {
		cfg.HomeAssistantURL = homeassistant.AppURL
	}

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

// loadSecret reads a secret from the variable env, from the file that
// env+"_FILE" names, or from the options file.
func loadSecret(getenv func(string) string, readFile func(string) ([]byte, error), env string, opt *string) (Secret, error) {
	if v := getenv(env); v != "" {
		return Secret(strings.TrimSpace(v)), nil
	}
	if path := getenv(env + "_FILE"); path != "" {
		data, err := readFile(path)
		if err != nil {
			return "", fmt.Errorf("reading %s_FILE: %w", env, err)
		}
		return Secret(strings.TrimSpace(string(data))), nil
	}
	if opt != nil {
		return Secret(strings.TrimSpace(*opt)), nil
	}
	return "", nil
}

// certPath reads the name of a certificate file. The option in Home Assistant
// names a file in its folder for certificates, and must not lead out of it.
func certPath(getenv func(string) string, env, option string, opt *string) (string, error) {
	if v := strings.TrimSpace(getenv(env)); v != "" {
		return v, nil
	}
	if opt == nil || strings.TrimSpace(*opt) == "" {
		return "", nil
	}
	name := strings.TrimSpace(*opt)
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("%s %q must be the name of a file in Home Assistant's ssl folder, such as fullchain.pem", option, name)
	}
	return filepath.Join(certFolder, name), nil
}

// BrowserOnly reports whether Dogear runs without a domain and without HTTPS.
func (c Config) BrowserOnly() bool { return c.Domain == "" }

// OwnCert reports whether the certificate comes from the user's own files.
func (c Config) OwnCert() bool { return c.CertFile != "" || c.KeyFile != "" }

func (c Config) hasCertSource() bool {
	return c.OwnCert() || c.CloudflareToken != "" || c.DuckDNSToken != ""
}

// modelName allows what names of models are made of, because the name
// becomes part of an address.
var modelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func (c Config) validate() error {
	if err := c.validateCert(); err != nil {
		return err
	}
	if c.Domain != "" && !validHostname(c.Domain) {
		return fmt.Errorf("domain %q must be a plain host name such as dogear.example.com, without scheme or port", c.Domain)
	}
	if c.GeminiModel != "" && !modelName.MatchString(c.GeminiModel) {
		return fmt.Errorf("gemini_model %q must be a model name such as gemini-3.5-flash-lite", c.GeminiModel)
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
	if c.HomeAssistantURL != "" {
		if err := homeassistant.CheckURL(c.HomeAssistantURL); err != nil {
			return fmt.Errorf("DOGEAR_HA_URL %w", err)
		}
		if c.HomeAssistantToken == "" {
			return errors.New("DOGEAR_HA_URL needs a token: set DOGEAR_HA_TOKEN or the ha_token option to a long-lived access token from Home Assistant")
		}
	}
	if c.ShoppingList != "" {
		if !homeassistant.ValidEntity(c.ShoppingList) {
			return fmt.Errorf("shopping list %q must be script.<name> or todo.<name>, as Home Assistant shows it", c.ShoppingList)
		}
		if !c.ShoppingListButton {
			return errors.New("a shopping list in Home Assistant needs the shopping list button: turn DOGEAR_SHOPPING_LIST_BUTTON or the shopping_list_button option on, or leave the shopping list empty")
		}
		if c.HomeAssistantURL == "" {
			return errors.New("a shopping list needs a token from Home Assistant: set DOGEAR_HA_TOKEN or the ha_token option, and DOGEAR_HA_URL outside Home Assistant")
		}
	}
	return nil
}

// validateCert checks that there is exactly one source for the certificate.
// A token that is left over while HTTPS is off does no harm.
func (c Config) validateCert() error {
	switch {
	case c.CloudflareToken != "" && c.DuckDNSToken != "":
		return errors.New("there are tokens for both Cloudflare and DuckDNS: keep only the one that manages the domain's DNS")
	case c.OwnCert() && c.CloudflareToken != "":
		return errors.New("there are both certificate files and a Cloudflare API token: keep only one of them")
	case c.OwnCert() && c.DuckDNSToken != "":
		return errors.New("there are both certificate files and a DuckDNS token: keep only one of them")
	case c.OwnCert() && !c.TLS:
		return errors.New("there are certificate files, but built-in HTTPS is off: remove DOGEAR_TLS=false or turn the builtin_https option on, or remove the certificate files")
	case c.CertFile != "" && c.KeyFile == "":
		return errors.New("the certificate needs its private key: set DOGEAR_TLS_KEY_FILE or the keyfile option")
	case c.KeyFile != "" && c.CertFile == "":
		return errors.New("the private key needs its certificate: set DOGEAR_TLS_CERT_FILE or the certfile option to the file with the full chain")
	case c.TLS && c.DuckDNSToken != "" && !strings.HasSuffix(c.Domain, ".duckdns.org"):
		return fmt.Errorf("a DuckDNS token needs the whole DuckDNS name as the domain, such as dogear.duckdns.org, not %q", c.Domain)
	case c.TLS && !c.hasCertSource():
		return errors.New("built-in HTTPS needs a certificate. Set one of these: " +
			"a Cloudflare API token (DOGEAR_CLOUDFLARE_API_TOKEN or the cloudflare_api_token option), " +
			"a DuckDNS token (DOGEAR_DUCKDNS_TOKEN or the duckdns_token option), " +
			"or your own certificate files (DOGEAR_TLS_CERT_FILE and DOGEAR_TLS_KEY_FILE, or the certfile and keyfile options). " +
			"If a reverse proxy handles HTTPS, set DOGEAR_TLS=false or turn the builtin_https option off")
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
// It never includes a secret, only whether it is set.
func (c Config) LogAttrs() []any {
	return []any{
		"domain", c.Domain,
		"browser_only", c.BrowserOnly(),
		"builtin_https", c.TLS,
		"cloudflare_token_set", c.CloudflareToken != "",
		"duckdns_token_set", c.DuckDNSToken != "",
		"cert_file", c.CertFile,
		"key_file", c.KeyFile,
		"gemini_key_set", c.GeminiKey != "",
		"language", c.Language,
		"timezone", c.Location.String(),
		"listen", c.Listen,
		"data_dir", c.DataDir,
		"shopping_list_button", c.ShoppingListButton,
		"shopping_list", c.ShoppingList,
		"home_assistant", c.HomeAssistantURL,
		"home_assistant_token_set", c.HomeAssistantToken != "",
	}
}
