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
