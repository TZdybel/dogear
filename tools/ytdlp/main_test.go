package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestUpdate(t *testing.T) {
	file, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	out, err := update(string(file), "2099.01.02", a+"  yt-dlp_linux.zip\n"+b+"  yt-dlp_linux_aarch64.zip\nffff  yt-dlp.exe\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ARG YTDLP_VERSION=2099.01.02\n", "ARG YTDLP_SHA256_AMD64=" + a + "\n", "ARG YTDLP_SHA256_ARM64=" + b + "\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("Dockerfile lacks %q", want)
		}
	}
	if _, err := update(string(file), "2099.01.02", "x  yt-dlp_linux.zip\n"); err == nil {
		t.Error("missing checksums were accepted")
	}
}

func TestChoose(t *testing.T) {
	releases := []byte(`[
		{"tag_name":"2026.12.12","published_at":"2026-12-13T00:00:00Z"},
		{"tag_name":"2026.12.6","published_at":"2026-12-06T00:00:00Z"},
		{"tag_name":"2026.12.11","published_at":"2026-12-11T00:00:00Z","prerelease":true},
		{"tag_name":"2026.11.23","published_at":"2026-11-23T00:00:00Z"}]`)
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, c := range []struct{ current, before, want string }{
		{"2026.11.23", "2026-12-14", "2026.12.12"},
		{"2026.11.23", "2026-12-12", "2026.12.6"}, // the newest is not old enough
		{"2026.12.6", "2026-12-12", ""},
		{"2026.12.12", "2026-12-20", ""},
		{"2027.1.1", "2027-01-05", ""}, // never backwards
	} {
		if got, err := choose(releases, c.current, day(c.before)); got != c.want || err != nil {
			t.Errorf("%+v: %q %v", c, got, err)
		}
	}
	if _, err := choose([]byte(`[{"tag_name":"$(rm -rf)","published_at":"2026-01-01T00:00:00Z"}]`), "2025.1.1", day("2026-12-01")); err == nil {
		t.Error("a strange version was accepted")
	}
}

// TestVerify uses the checksums of a real release.
func TestVerify(t *testing.T) {
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("gpg is not installed")
	}
	sums, err1 := os.ReadFile("testdata/SHA2-256SUMS")
	signature, err2 := os.ReadFile("testdata/SHA2-256SUMS.sig")
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	if err := verify(sums, signature); err != nil {
		t.Errorf("a real release: %v", err)
	}
	changed := bytes.Replace(sums, []byte("a"), []byte("b"), 1)
	if verify(changed, signature) == nil {
		t.Error("changed checksums were accepted")
	}
	if verify(sums, []byte("nothing")) == nil {
		t.Error("a missing signature was accepted")
	}
}

func TestBump(t *testing.T) {
	config, err1 := os.ReadFile("../../" + appConfig)
	log, err2 := os.ReadFile("../../" + changelog)
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	next, err := nextVersion(string(config))
	if err != nil {
		t.Fatal(err)
	}
	newConfig, newLog, err := bump(string(config), string(log), "2099.1.2")
	if err != nil || !strings.Contains(newConfig, "\nversion: \""+next+"\"\n") || !strings.HasPrefix(newLog, "# Changelog\n\n## "+next+"\n\n- yt-dlp 2099.1.2") || len(newConfig) != len(config) {
		t.Errorf("%v\n%.200s\n%.200s", err, newConfig, newLog)
	}
	if got, _ := nextVersion("version: \"1.2.9\"\n"); got != "1.2.10" {
		t.Errorf("after 1.2.9: %q", got)
	}
}
