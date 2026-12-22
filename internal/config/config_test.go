package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/settings"
)

const fakeToken = "cf-test-token-1234567890"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func files(m map[string]string) func(string) ([]byte, error) {
	return func(p string) ([]byte, error) {
		if v, ok := m[p]; ok {
			return []byte(v), nil
		}
		return nil, errors.New("no such file")
	}
}

func TestLoadFromEnv(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DOGEAR_DOMAIN":               "Dogear.Example.com",
		"DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken,
		"DOGEAR_LANGUAGE":             "pl",
	}), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Domain != "dogear.example.com" || !cfg.TLS || cfg.Start[settings.Language] != "pl" ||
		cfg.Listen != ":8443" || cfg.DataDir != "/data" {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if cfg.CloudflareToken.Reveal() != fakeToken {
		t.Error("token not loaded")
	}
}

func TestOptionsFileAndEnvPrecedence(t *testing.T) {
	opts := `{"domain":"from-file.example.com","builtin_https":true,"cloudflare_api_token":"` + fakeToken + `","acme_email":"file@example.com"}`
	cfg, err := Load(env(map[string]string{
		"DOGEAR_OPTIONS_FILE": "/data/options.json",
		"DOGEAR_ACME_EMAIL":   "env@example.com",
	}), files(map[string]string{"/data/options.json": opts}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Domain != "from-file.example.com" {
		t.Errorf("domain = %q", cfg.Domain)
	}
	if cfg.ACMEEmail != "env@example.com" {
		t.Errorf("env should win over file, e-mail = %q", cfg.ACMEEmail)
	}
}

// TestOldOptionsFile: an options file from before the settings moved into the
// app still loads. What moved is ignored, whatever it holds.
func TestOldOptionsFile(t *testing.T) {
	for _, moved := range []string{
		`"gemini_model":"gemini-x","language":"pl","timezone":"Europe/Warsaw","shopping_list_button":true,"shopping_list":"todo.list","ha_url":"http://192.168.1.10:8123"`,
		`"gemini_model":"","language":"xx","timezone":"Mars/Base","shopping_list_button":false,"shopping_list":"light.kitchen","ha_url":"ha.local"`,
		`"gemini_model":null,"language":5,"shopping_list_button":"maybe"`,
	} {
		cfg, err := Load(env(map[string]string{"DOGEAR_OPTIONS_FILE": "/o.json", "TZ": "Europe/Berlin"}),
			files(map[string]string{"/o.json": `{"domain":"dogear.example.com","builtin_https":false,"ha_token":"ha-token",` + moved + `}`}))
		if err != nil {
			t.Errorf("%s: %v", moved, err)
			continue
		}
		if cfg.Domain != "dogear.example.com" || cfg.HomeAssistantToken.Reveal() != "ha-token" || len(cfg.Start) != 0 {
			t.Errorf("%s: %+v", moved, cfg)
		}
	}
}

// TestStartValues: the environment gives the settings of the app their first
// values, checked and in the form in which they are stored.
func TestStartValues(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DOGEAR_LANGUAGE": " PL ", "DOGEAR_GEMINI_MODEL": "gemini-x",
		"DOGEAR_SHOPPING_LIST_BUTTON": "0", "DOGEAR_SHOPPING_LIST": "script.list", "DOGEAR_HA_URL": "http://ha.local:8123",
	}), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[settings.Key]string{
		settings.Language: "pl", settings.GeminiModel: "gemini-x",
		settings.ShoppingListButton: "false", settings.ShoppingList: "script.list", settings.HomeAssistantURL: "http://ha.local:8123",
	}
	if !maps.Equal(cfg.Start, want) {
		t.Errorf("%+v", cfg)
	}
	cfg, err = Load(env(map[string]string{"DOGEAR_LANGUAGE": "", "DOGEAR_GEMINI_MODEL": " "}), files(nil))
	if err != nil || len(cfg.Start) != 0 {
		t.Errorf("without variables: %+v %v", cfg, err)
	}
	for variable, value := range map[string]string{
		"DOGEAR_LANGUAGE": "xx", "DOGEAR_GEMINI_MODEL": "../other?x",
		"DOGEAR_SHOPPING_LIST_BUTTON": "maybe", "DOGEAR_SHOPPING_LIST": "light.kitchen", "DOGEAR_HA_URL": "http://me:pass-word@ha.local",
	} {
		if _, err := Load(env(map[string]string{variable: strings.Repeat("a", 60_000)}), files(nil)); err == nil || !strings.HasPrefix(err.Error(), variable+": longer than 300") {
			t.Errorf("a long %s: %.200v", variable, err)
		}
		_, err := Load(env(map[string]string{variable: value}), files(nil))
		if err == nil || !strings.Contains(err.Error(), variable) || strings.Contains(err.Error(), "pass-word") {
			t.Errorf("%s=%s: %v", variable, value, err)
		}
	}
}

func TestTokenFile(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DOGEAR_DOMAIN":                    "dogear.example.com",
		"DOGEAR_CLOUDFLARE_API_TOKEN_FILE": "/run/secrets/cf",
	}), files(map[string]string{"/run/secrets/cf": fakeToken + "\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CloudflareToken.Reveal() != fakeToken {
		t.Error("token file not read or not trimmed")
	}
}

// TestKeyFiles: Dogear checks that yt-dlp can't read any of these.
func TestKeyFiles(t *testing.T) {
	read := files(map[string]string{"/k/cf": fakeToken, "/k/both": "key", "/keys.json": `{"ha_token":"x"}`, "/none.json": `{"domain":"","ha_token":" "}`})
	for name, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"none":              {map[string]string{"DOGEAR_GEMINI_API_KEY": "key", "DOGEAR_OPTIONS_FILE": "/none.json"}, nil},
		"files":             {map[string]string{"DOGEAR_DOMAIN": "a.example", "DOGEAR_CLOUDFLARE_API_TOKEN_FILE": "/k/cf", "DOGEAR_GEMINI_API_KEY_FILE": "/k/both", "DOGEAR_HA_TOKEN_FILE": "/k/both"}, []string{"/k/both", "/k/cf"}},
		"DuckDNS":           {map[string]string{"DOGEAR_DOMAIN": "a.duckdns.org", "DOGEAR_DUCKDNS_TOKEN_FILE": "/k/cf"}, []string{"/k/cf"}},
		"options file":      {map[string]string{"DOGEAR_OPTIONS_FILE": "/keys.json"}, []string{"/keys.json"}},
		"the variable wins": {map[string]string{"DOGEAR_GEMINI_API_KEY": "key", "DOGEAR_GEMINI_API_KEY_FILE": "/gone"}, nil},
	} {
		cfg, err := Load(env(c.env), read)
		if err != nil || !slices.Equal(cfg.KeyFiles, c.want) {
			t.Errorf("%s: %q %v, want %q", name, cfg.KeyFiles, err, c.want)
		}
	}
}

func TestTimeZone(t *testing.T) {
	for tz, ok := range map[string]bool{"": true, "UTC": true, "Europe/Warsaw": true, ":Europe/Warsaw": true, "/etc/localtime": true, "Mars/Base": false} {
		if _, err := Load(env(map[string]string{"TZ": tz}), files(nil)); (err == nil) != ok {
			t.Errorf("TZ=%s: %v", tz, err)
		}
	}
}

func TestTLSOffNeedsNoToken(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "false"}), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLS {
		t.Error("TLS should be off")
	}
}

func TestLoadErrors(t *testing.T) {
	tests := map[string]map[string]string{
		"missing domain":   {"DOGEAR_TLS": "true"},
		"domain with port": {"DOGEAR_DOMAIN": "dogear.example.com:443", "DOGEAR_TLS": "false"},
		"domain with url":  {"DOGEAR_DOMAIN": "https://dogear.example.com", "DOGEAR_TLS": "false"},
		"single label":     {"DOGEAR_DOMAIN": "localhost", "DOGEAR_TLS": "false"},
		"tls without key":  {"DOGEAR_DOMAIN": "dogear.example.com"},
		"bad tls value":    {"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "maybe"},
		"bad time zone":    {"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "false", "TZ": "Mars/Base"},
		"bad listen":       {"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "false", "DOGEAR_LISTEN": "8443"},
		"options missing":  {"DOGEAR_OPTIONS_FILE": "/nope"},
	}
	for name, e := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(env(e), files(nil)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

const duckToken = "6a5b4c3d-0000-4000-8000-1234567890ab"

// TestBrowserOnly: Dogear runs without a domain only if nothing asks for
// HTTPS.
func TestBrowserOnly(t *testing.T) {
	load := func(e map[string]string, options string) (Config, error) {
		if options != "" {
			e["DOGEAR_OPTIONS_FILE"] = "/data/options.json"
		}
		return Load(env(e), files(map[string]string{"/data/options.json": options, "/empty": "\n", "/token": duckToken}))
	}
	for name, c := range map[string]struct {
		env     map[string]string
		options string
	}{
		"nothing set": {env: map[string]string{}},
		"TLS off":     {env: map[string]string{"DOGEAR_TLS": "false"}},
		"defaults in Home Assistant": {env: map[string]string{},
			options: `{"domain":"","builtin_https":true,"cloudflare_api_token":"","gemini_api_key":"","language":"en","shopping_list_button":true}`},
		"empty new options": {env: map[string]string{}, options: `{"domain":"","builtin_https":true,"duckdns_token":"","certfile":"","keyfile":""}`},
	} {
		cfg, err := load(c.env, c.options)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !cfg.BrowserOnly() || cfg.TLS {
			t.Errorf("%s: browser only %v, TLS %v", name, cfg.BrowserOnly(), cfg.TLS)
		}
	}
	for name, c := range map[string]struct {
		env     map[string]string
		options string
	}{
		"TLS on":                  {env: map[string]string{"DOGEAR_TLS": "true"}},
		"Cloudflare":              {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken}},
		"Cloudflare, TLS off":     {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken, "DOGEAR_TLS": "false"}},
		"Cloudflare in the file":  {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN_FILE": "/token"}},
		"Cloudflare file empty":   {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN_FILE": "/empty"}},
		"DuckDNS":                 {env: map[string]string{"DOGEAR_DUCKDNS_TOKEN": duckToken}},
		"DuckDNS in a file":       {env: map[string]string{"DOGEAR_DUCKDNS_TOKEN_FILE": "/token"}},
		"DuckDNS file empty":      {env: map[string]string{"DOGEAR_DUCKDNS_TOKEN_FILE": "/empty"}},
		"certificate files":       {env: map[string]string{"DOGEAR_TLS_CERT_FILE": "/c", "DOGEAR_TLS_KEY_FILE": "/k"}},
		"only a certificate":      {env: map[string]string{"DOGEAR_TLS_CERT_FILE": "/c"}},
		"only a key":              {env: map[string]string{"DOGEAR_TLS_KEY_FILE": "/k"}},
		"Cloudflare in HA":        {env: map[string]string{}, options: `{"domain":"","builtin_https":true,"cloudflare_api_token":"` + fakeToken + `"}`},
		"DuckDNS in HA":           {env: map[string]string{}, options: `{"domain":"","duckdns_token":"` + duckToken + `"}`},
		"certificate files in HA": {env: map[string]string{}, options: `{"domain":"","certfile":"c.pem","keyfile":"k.pem"}`},
	} {
		if _, err := load(c.env, c.options); err == nil || !strings.Contains(err.Error(), "domain is required") {
			t.Errorf("%s: got %v, want an error about the domain", name, err)
		}
	}
}

// TestCertificateSource: exactly one source, and errors that name the conflict.
func TestCertificateSource(t *testing.T) {
	const certs, key = "/certs/fullchain.pem", "/certs/privkey.pem"
	for name, c := range map[string]struct {
		env     map[string]string
		options string
		want    string // in the error, or "" if it loads
	}{
		"own files":             {env: map[string]string{"DOGEAR_TLS_CERT_FILE": certs, "DOGEAR_TLS_KEY_FILE": key}},
		"own files, TLS on":     {env: map[string]string{"DOGEAR_TLS_CERT_FILE": certs, "DOGEAR_TLS_KEY_FILE": key, "DOGEAR_TLS": "true"}},
		"own files, TLS off":    {env: map[string]string{"DOGEAR_TLS_CERT_FILE": certs, "DOGEAR_TLS_KEY_FILE": key, "DOGEAR_TLS": "false"}, want: "HTTPS is off"},
		"own files, HTTPS off":  {options: `,"builtin_https":false,"certfile":"c.pem","keyfile":"k.pem"`, want: "HTTPS is off"},
		"no key":                {env: map[string]string{"DOGEAR_TLS_CERT_FILE": certs}, want: "DOGEAR_TLS_KEY_FILE"},
		"no certificate":        {env: map[string]string{"DOGEAR_TLS_KEY_FILE": key}, want: "DOGEAR_TLS_CERT_FILE"},
		"files and Cloudflare":  {env: map[string]string{"DOGEAR_TLS_CERT_FILE": certs, "DOGEAR_TLS_KEY_FILE": key, "DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken}, want: "Cloudflare"},
		"files and DuckDNS":     {env: map[string]string{"DOGEAR_TLS_CERT_FILE": certs, "DOGEAR_TLS_KEY_FILE": key, "DOGEAR_DUCKDNS_TOKEN": duckToken}, want: "DuckDNS"},
		"two tokens":            {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken, "DOGEAR_DUCKDNS_TOKEN": duckToken}, want: "both Cloudflare and DuckDNS"},
		"nothing":               {want: "needs a certificate"},
		"Cloudflare":            {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken}},
		"token left, TLS off":   {env: map[string]string{"DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken, "DOGEAR_TLS": "false"}},
		"DuckDNS, other domain": {env: map[string]string{"DOGEAR_DUCKDNS_TOKEN": duckToken}, want: ".duckdns.org"},
		"DuckDNS, short name":   {env: map[string]string{"DOGEAR_DUCKDNS_TOKEN": duckToken, "DOGEAR_DOMAIN": "dogear"}, want: "dogear.duckdns.org"},
		"DuckDNS":               {env: map[string]string{"DOGEAR_DUCKDNS_TOKEN": duckToken, "DOGEAR_DOMAIN": "dogear.duckdns.org"}},
		"DuckDNS in HA":         {options: `,"domain":"dogear.duckdns.org","duckdns_token":"` + duckToken + `"`},
		"files in HA":           {options: `,"certfile":"live/fullchain.pem","keyfile":"privkey.pem"`},
		"leads out of ssl":      {options: `,"certfile":"fullchain.pem","keyfile":"../data/privkey.pem"`, want: "keyfile"},
		"absolute path in HA":   {options: `,"certfile":"/ssl/fullchain.pem","keyfile":"privkey.pem"`, want: "certfile"},
	} {
		e := map[string]string{"DOGEAR_OPTIONS_FILE": "/o.json"}
		for k, v := range c.env {
			e[k] = v
		}
		cfg, err := Load(env(e), files(map[string]string{"/o.json": `{"domain":"dogear.example.com"` + c.options + `}`}))
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		case err != nil && (strings.Contains(err.Error(), fakeToken) || strings.Contains(err.Error(), duckToken)):
			t.Errorf("%s: the error shows a token", name)
		case name == "files in HA" && (cfg.CertFile != "/private/ssl/live/fullchain.pem" || cfg.KeyFile != "/private/ssl/privkey.pem"):
			t.Errorf("%s: %q %q", name, cfg.CertFile, cfg.KeyFile)
		case strings.HasPrefix(name, "DuckDNS") && err == nil && cfg.DuckDNSToken.Reveal() != duckToken:
			t.Errorf("%s: token not loaded", name)
		}
		if shown := fmt.Sprintf("%+v %#v %v", cfg, cfg, cfg.LogAttrs()); strings.Contains(shown, duckToken) {
			t.Errorf("%s: the token is visible", name)
		}
	}
}

func TestBadOptionsFileDoesNotLeakContent(t *testing.T) {
	_, err := Load(env(map[string]string{"DOGEAR_OPTIONS_FILE": "/o.json"}),
		files(map[string]string{"/o.json": `{"cloudflare_api_token": "` + fakeToken}))
	if err == nil || strings.Contains(err.Error(), fakeToken) {
		t.Errorf("error should exist and not contain the token: %v", err)
	}
}

func TestTokenNeverPrinted(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_CLOUDFLARE_API_TOKEN": fakeToken}), files(nil))
	if err != nil {
		t.Fatal(err)
	}

	var outputs []string
	outputs = append(outputs,
		fmt.Sprint(cfg), fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg),
		fmt.Sprint(cfg.CloudflareToken), fmt.Sprintf("%q", cfg.CloudflareToken))
	j, _ := json.Marshal(cfg)
	outputs = append(outputs, string(j))

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Info("config", "cfg", cfg, "token", cfg.CloudflareToken)
	logger.Info("start", cfg.LogAttrs()...)
	jbuf := &bytes.Buffer{}
	slog.New(slog.NewJSONHandler(jbuf, nil)).Info("config", "token", cfg.CloudflareToken, "cfg", cfg)
	outputs = append(outputs, buf.String(), jbuf.String())

	for _, out := range outputs {
		if strings.Contains(out, fakeToken) {
			t.Errorf("token leaked in output: %s", out)
		}
	}
}

func TestGeminiSettings(t *testing.T) {
	files := map[string]string{"/key": " from-file\n", "/options": `{"domain":"a.example.com","builtin_https":false,"gemini_api_key":"from-options"}`}
	read := func(name string) ([]byte, error) { return []byte(files[name]), nil }
	load := func(env map[string]string) (Config, error) {
		env["DOGEAR_DOMAIN"], env["DOGEAR_TLS"] = "a.example.com", "false"
		return Load(func(k string) string { return env[k] }, read)
	}
	for want, env := range map[string]map[string]string{
		"":             {},
		"from-env":     {"DOGEAR_GEMINI_API_KEY": "from-env", "DOGEAR_GEMINI_API_KEY_FILE": "/key"},
		"from-file":    {"DOGEAR_GEMINI_API_KEY_FILE": "/key", "DOGEAR_OPTIONS_FILE": "/options"},
		"from-options": {"DOGEAR_OPTIONS_FILE": "/options"},
	} {
		c, err := load(env)
		if err != nil || c.GeminiKey.Reveal() != want {
			t.Errorf("key %q, want %q (%v)", c.GeminiKey.Reveal(), want, err)
		}
		if shown := fmt.Sprintf("%v %+v %#v %v", c, c, c, c.LogAttrs()); want != "" && strings.Contains(shown, want) {
			t.Errorf("the key is visible: %s", shown)
		}
	}
}

// TestHomeAssistant: the token is the user's own, and the usual address is
// known only inside Home Assistant.
func TestHomeAssistant(t *testing.T) {
	const haToken, supervisorToken = "ha-test-token-0987654321", "supervisor-token-never-used"
	cfg, err := Load(env(map[string]string{"DOGEAR_HA_TOKEN": haToken}), files(nil))
	if err != nil || cfg.HomeAssistantToken.Reveal() != haToken || cfg.UsualHomeAssistant != "" {
		t.Fatalf("%+v %v", cfg, err)
	}
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("start", cfg.LogAttrs()...)
	if strings.Contains(log.String(), haToken) || strings.Contains(fmt.Sprintf("%+v %#v", cfg, cfg), haToken) {
		t.Error("the Home Assistant token was printed")
	}
	for options, want := range map[string]string{`{"ha_token":"` + haToken + `"}`: haToken, `{}`: ""} {
		cfg, err = Load(env(map[string]string{"DOGEAR_OPTIONS_FILE": "/o.json", "SUPERVISOR_TOKEN": supervisorToken}), files(map[string]string{"/o.json": options}))
		if err != nil || cfg.UsualHomeAssistant != "http://homeassistant:8123" || cfg.HomeAssistantToken.Reveal() != want {
			t.Errorf("inside Home Assistant with %s: %+v %v", options, cfg, err)
		}
	}
	// These say something only together, and in the app they can change one by
	// one. So none of them stops Dogear.
	for name, e := range map[string]map[string]string{
		"button off":          {"DOGEAR_SHOPPING_LIST_BUTTON": "false", "DOGEAR_SHOPPING_LIST": "todo.list", "DOGEAR_HA_URL": "http://ha.local:8123", "DOGEAR_HA_TOKEN": haToken},
		"only a list":         {"DOGEAR_SHOPPING_LIST": "todo.list"},
		"only an address":     {"DOGEAR_HA_URL": "http://ha.local:8123"},
		"no token":            {"DOGEAR_SHOPPING_LIST": "todo.list", "DOGEAR_HA_URL": "http://ha.local:8123"},
		"a token, no address": {"DOGEAR_SHOPPING_LIST": "todo.list", "DOGEAR_HA_TOKEN": haToken},
	} {
		if _, err := Load(env(e), files(nil)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
