package social

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TZdybel/dogear/internal/importer"
)

func TestAddress(t *testing.T) {
	for link, want := range map[string]string{
		"https://www.tiktok.com/@a.b_c/video/7706154029876808993":          "https://www.tiktok.com/@a.b_c/video/7706154029876808993",
		"https://m.tiktok.com/v/7706154029876808993.html":                  "https://www.tiktok.com/@/video/7706154029876808993",
		"https://www.tiktok.com/@a/photo/7706154029876808993":              "https://www.tiktok.com/@a/video/7706154029876808993",
		"https://www.instagram.com/p/DVRa0nUjBex/":                         "https://www.instagram.com/p/DVRa0nUjBex/",
		"https://www.instagram.com/reel/DVRa0nUjBex/?igsh=x":               "https://www.instagram.com/p/DVRa0nUjBex/",
		"https://www.instagram.com/some.one/reel/DVRa0nUjBex":              "https://www.instagram.com/p/DVRa0nUjBex/",
		"https://vm.tiktok.com/ZNdAbC123/":                                 "",
		"https://www.tiktok.com/@a":                                        "",
		"https://www.tiktok.com/":                                          "",
		"https://www.instagram.com/share/reel/BAabc123/":                   "",
		"https://www.instagram.com/accounts/login/":                        "",
		"https://www.tiktok.com:8080/@a/video/7706154029876808993":         "",
		"https://www.tiktok.com.evil.example/@a/video/7706154029876808993": "",
		"file:///etc/passwd":                                               "", "--exec=x": "", "": "",
	} {
		if got, ok := address(link); got != want || ok != (want != "") {
			t.Errorf("address(%q) = %q, want %q", link, got, want)
		}
	}
}

type web struct {
	to  string
	err error
}

func (w web) Follow(_ context.Context, _ string, final func(string) bool) (string, error) {
	return w.to, w.err
}

func reason(err error) (string, bool) {
	var p *importer.Problem
	if !errors.As(err, &p) {
		return "", false
	}
	return p.Reason, p.Retry
}

func TestResolve(t *testing.T) {
	at, err := New(web{to: "https://www.tiktok.com/@a/video/7706154029876808993?_r=1"}).Resolve(context.Background(), "https://vm.tiktok.com/x/")
	if at != "https://www.tiktok.com/@a/video/7706154029876808993" || err != nil {
		t.Errorf("%q %v", at, err)
	}
	_, err = New(web{to: "https://www.tiktok.com/"}).Resolve(context.Background(), "https://vm.tiktok.com/x/")
	if r, _ := reason(err); r != importer.Gone {
		t.Errorf("link to the front page: %v", err)
	}
	_, err = New(web{err: errors.New("no route")}).Resolve(context.Background(), "https://vm.tiktok.com/x/")
	if r, retry := reason(err); r != importer.Unreachable || !retry {
		t.Errorf("no connection: %v", err)
	}
}

// fake puts a script in the place of yt-dlp.
func fake(t *testing.T, script string) *Reader {
	t.Helper()
	path := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return &Reader{program: path}
}

const post = "https://www.tiktok.com/@a/video/7706154029876808993"

func TestRead(t *testing.T) {
	t.Setenv("DOGEAR_GEMINI_API_KEY", "very-secret")
	dir := t.TempDir()
	r := fake(t, `env > `+dir+`/env; echo "$@" > `+dir+`/args
cat <<'J'
{"description":"Zupa krem 🍲 #zupa #obiad\n2 ziemniaki","uploader":"ola","thumbnail":"https://cdn.example/a.jpg","title":"Video by ola"}
J`)
	p, err := r.Read(context.Background(), post)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Zupa krem 🍲" || p.Author != "ola" || p.Image != "https://cdn.example/a.jpg" || !strings.Contains(p.Text, "2 ziemniaki") {
		t.Errorf("%+v", p)
	}
	env, _ := os.ReadFile(filepath.Join(dir, "env"))
	if strings.Contains(string(env), "very-secret") || strings.Contains(string(env), "DOGEAR") {
		t.Errorf("yt-dlp sees our settings:\n%s", env)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	if !strings.HasSuffix(strings.TrimSpace(string(args)), "-- "+post) || !strings.Contains(string(args), "--ignore-config") || !strings.Contains(string(args), "TikTok,Instagram") {
		t.Errorf("arguments: %s", args)
	}
	if _, err := r.Read(context.Background(), "https://evil.example/"); err == nil {
		t.Error("another website was given to yt-dlp")
	}
}

func TestSeveralPictures(t *testing.T) {
	p, err := parse([]byte(`{"description":"","uploader":null,"entries":[{"description":"Ciasto","uploader":"ola"},{"thumbnail":"https://cdn.example/b.jpg"}]}`))
	if err != nil || p.Text != "Ciasto" || p.Author != "ola" || p.Image != "https://cdn.example/b.jpg" {
		t.Errorf("%+v %v", p, err)
	}
}

// TestReasons uses messages that yt-dlp has in its source or that it gave
// for the test links.
func TestReasons(t *testing.T) {
	for message, want := range map[string]struct {
		reason string
		retry  bool
	}{
		"[TikTok] 7233826492197637402: This post may not be comfortable for some audiences. Log in for access. Use --cookies": {importer.Login, false},
		"[TikTok] 1: Your IP address is blocked from accessing this post":                                                     {importer.Blocked, true},
		"[TikTok] 1: Video not available, status code 10204":                                                                  {importer.Gone, false},
		"[TikTok] 1: Unable to extract universal data for rehydration; please report this issue":                              {importer.Blocked, true},
		"[Instagram] X: Requested content is not available, rate-limit reached or login required":                             {importer.Blocked, true},
		"[Instagram] X: This content is only available for registered users who follow this account; private":                 {importer.Private, false},
		"[Instagram] X: Unable to download webpage: HTTP Error 404: Not Found":                                                {importer.Gone, false},
		"[Instagram] X: Unable to download JSON metadata: HTTP Error 429: Too Many Requests":                                  {importer.Blocked, true},
		"Unable to download webpage: <urlopen error timed out>":                                                               {importer.Unreachable, true},
	} {
		r := fake(t, "echo 'WARNING: login is recommended' >&2; echo \"ERROR: "+message+"\" >&2; exit 1")
		_, err := r.Read(context.Background(), post)
		if got, retry := reason(err); got != want.reason || retry != want.retry {
			t.Errorf("%q: %s %v, want %v", message, got, retry, want)
		}
	}
	if r, _ := reason(func() error {
		_, err := (&Reader{program: "no-such-program"}).Read(context.Background(), post)
		return err
	}()); r == "" {
		t.Error("a missing yt-dlp has no reason")
	}
	if _, err := fake(t, "echo '<html>'").Read(context.Background(), post); err == nil {
		t.Error("an unreadable answer was accepted")
	}
}
