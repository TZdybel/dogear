package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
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
		"DOGEAR_TIMEZONE":             "Europe/Warsaw",
	}), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Domain != "dogear.example.com" || !cfg.TLS || cfg.Language != "pl" ||
		cfg.Location.String() != "Europe/Warsaw" || cfg.Listen != ":8443" || cfg.DataDir != "/data" {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if cfg.CloudflareToken.Reveal() != fakeToken {
		t.Error("token not loaded")
	}
}

func TestOptionsFileAndEnvPrecedence(t *testing.T) {
	opts := `{"domain":"from-file.example.com","builtin_https":true,"cloudflare_api_token":"` + fakeToken + `","language":"pl","timezone":"Europe/Warsaw","acme_email":""}`
	cfg, err := Load(env(map[string]string{
		"DOGEAR_OPTIONS_FILE": "/data/options.json",
		"DOGEAR_LANGUAGE":     "en", // env wins
		"TZ":                  "UTC",
	}), files(map[string]string{"/data/options.json": opts}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Domain != "from-file.example.com" {
		t.Errorf("domain = %q", cfg.Domain)
	}
	if cfg.Language != "en" {
		t.Errorf("env should win over file, language = %q", cfg.Language)
	}
	if cfg.Location.String() != "Europe/Warsaw" {
		t.Errorf("file timezone should win over TZ, got %q", cfg.Location)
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

func TestTLSOffNeedsNoToken(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "false"}), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLS {
		t.Error("TLS should be off")
	}
	if cfg.Location.String() != "UTC" {
		t.Errorf("default time zone = %q", cfg.Location)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := map[string]map[string]string{
		"missing domain":   {"DOGEAR_TLS": "false"},
		"domain with port": {"DOGEAR_DOMAIN": "dogear.example.com:443", "DOGEAR_TLS": "false"},
		"domain with url":  {"DOGEAR_DOMAIN": "https://dogear.example.com", "DOGEAR_TLS": "false"},
		"single label":     {"DOGEAR_DOMAIN": "localhost", "DOGEAR_TLS": "false"},
		"tls without key":  {"DOGEAR_DOMAIN": "dogear.example.com"},
		"bad tls value":    {"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "maybe"},
		"bad time zone":    {"DOGEAR_DOMAIN": "dogear.example.com", "DOGEAR_TLS": "false", "DOGEAR_TIMEZONE": "Mars/Base"},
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
	files := map[string]string{"/key": " from-file\n", "/options": `{"domain":"a.example.com","builtin_https":false,"gemini_api_key":"from-options","gemini_model":""}`}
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
	if _, err := load(map[string]string{"DOGEAR_GEMINI_MODEL": "../other?x"}); err == nil {
		t.Error("a model name that changes the address was accepted")
	}
}

func TestShoppingList(t *testing.T) {
	const haToken = "ha-test-token-0987654321"
	base := func(m map[string]string) map[string]string {
		m["DOGEAR_DOMAIN"], m["DOGEAR_TLS"] = "dogear.example.com", "false"
		return m
	}
	cfg, err := Load(env(base(map[string]string{
		"DOGEAR_SHOPPING_LIST": "todo.shopping_list", "DOGEAR_HA_URL": "http://192.168.1.10:8123", "DOGEAR_HA_TOKEN": haToken,
	})), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ShoppingList != "todo.shopping_list" || cfg.HomeAssistantURL != "http://192.168.1.10:8123" || cfg.HomeAssistantToken.Reveal() != haToken {
		t.Errorf("unexpected config: %+v", cfg)
	}
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("start", cfg.LogAttrs()...)
	if strings.Contains(log.String(), haToken) || strings.Contains(fmt.Sprintf("%+v %#v", cfg, cfg), haToken) {
		t.Error("the Home Assistant token was printed")
	}

	// Inside Home Assistant, the user's token is enough: the address is known.
	const supervisorToken = "supervisor-token-never-used"
	app := func(opts string) (Config, error) {
		return Load(env(map[string]string{"DOGEAR_OPTIONS_FILE": "/data/options.json", "SUPERVISOR_TOKEN": supervisorToken}),
			files(map[string]string{"/data/options.json": `{"domain":"dogear.example.com","builtin_https":false` + opts + `}`}))
	}
	cfg, err = app(`,"shopping_list":"script.dogear","ha_token":"` + haToken + `"`)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ShoppingList != "script.dogear" || cfg.HomeAssistantURL != "http://homeassistant:8123" || cfg.HomeAssistantToken.Reveal() != haToken {
		t.Errorf("inside Home Assistant: %+v", cfg)
	}
	cfg, err = app(`,"shopping_list":"todo.list","ha_token":"` + haToken + `","ha_url":"https://ha.example.com"`)
	if err != nil || cfg.HomeAssistantURL != "https://ha.example.com" {
		t.Errorf("inside Home Assistant, own address: %+v %v", cfg, err)
	}
	// Without the user's token, the Supervisor's is never taken instead.
	cfg, err = app(``)
	if err != nil || cfg.HomeAssistantURL != "" || cfg.HomeAssistantToken != "" {
		t.Errorf("no token: %+v %v", cfg, err)
	}
	if _, err := app(`,"shopping_list":"todo.list"`); err == nil {
		t.Error("a shopping list without a token was accepted")
	}

	if !cfg.ShoppingListButton {
		t.Error("the button should be on by default")
	}
	cfg, err = Load(env(base(map[string]string{"DOGEAR_SHOPPING_LIST_BUTTON": "false"})), files(nil))
	if err != nil || cfg.ShoppingListButton {
		t.Errorf("button off: %+v %v", cfg, err)
	}
	cfg, err = app(`,"shopping_list_button":false`)
	if err != nil || cfg.ShoppingListButton {
		t.Errorf("button off in Home Assistant: %+v %v", cfg, err)
	}

	for name, e := range map[string]map[string]string{
		"button off":        {"DOGEAR_SHOPPING_LIST_BUTTON": "false", "DOGEAR_SHOPPING_LIST": "todo.list", "DOGEAR_HA_URL": "http://ha.local:8123", "DOGEAR_HA_TOKEN": haToken},
		"bad button":        {"DOGEAR_SHOPPING_LIST_BUTTON": "maybe"},
		"not an entity":     {"DOGEAR_SHOPPING_LIST": "light.kitchen", "DOGEAR_HA_URL": "http://ha.local:8123", "DOGEAR_HA_TOKEN": haToken},
		"no Home Assistant": {"DOGEAR_SHOPPING_LIST": "todo.list"},
		"no token":          {"DOGEAR_SHOPPING_LIST": "todo.list", "DOGEAR_HA_URL": "http://ha.local:8123"},
		"bad address":       {"DOGEAR_SHOPPING_LIST": "todo.list", "DOGEAR_HA_URL": "ha.local:8123", "DOGEAR_HA_TOKEN": haToken},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(env(base(e)), files(nil))
			if err == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(err.Error(), haToken) {
				t.Error("the error shows the token")
			}
		})
	}
}
