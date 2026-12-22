package social

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TZdybel/dogear/internal/fetch"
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

func (w web) Proxy(ctx context.Context, limit int64) (*fetch.Proxy, error) {
	return fetch.New().Proxy(ctx, limit)
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func reason(err error) (string, bool) {
	var p *importer.Problem
	if !errors.As(err, &p) {
		return "", false
	}
	return p.Reason, p.Retry
}

func TestResolve(t *testing.T) {
	at, err := New(web{to: "https://www.tiktok.com/@a/video/7706154029876808993?_r=1"}, quiet()).Resolve(context.Background(), "https://vm.tiktok.com/x/")
	if at != "https://www.tiktok.com/@a/video/7706154029876808993" || err != nil {
		t.Errorf("%q %v", at, err)
	}
	_, err = New(web{to: "https://www.tiktok.com/"}, quiet()).Resolve(context.Background(), "https://vm.tiktok.com/x/")
	if r, _ := reason(err); r != importer.Gone {
		t.Errorf("link to the front page: %v", err)
	}
	_, err = New(web{err: errors.New("no route")}, quiet()).Resolve(context.Background(), "https://vm.tiktok.com/x/")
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
	return &Reader{web: web{}, logger: quiet(), program: path}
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
	if !strings.HasSuffix(strings.TrimSpace(string(args)), "-- "+post) || !strings.Contains(string(args), "--ignore-config") || !strings.Contains(string(args), "TikTok,Instagram") || !strings.Contains(string(args), "--proxy http://dogear:") {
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
		_, err := (&Reader{web: web{}, logger: quiet(), program: "no-such-program"}).Read(context.Background(), post)
		return err
	}()); r == "" {
		t.Error("a missing yt-dlp has no reason")
	}
	if _, err := fake(t, "echo '<html>'").Read(context.Background(), post); err == nil {
		t.Error("an unreadable answer was accepted")
	}
}

func TestVideo(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(secret, []byte("very-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		script string
		got    string
		reason string
		retry  bool
	}{
		"fine": {script: "echo film > video.mp4", got: "film\n"},
		// After the first video, yt-dlp ends with an error on purpose.
		"first of several": {script: "echo film > video.mp4; exit 101", got: "film\n"},
		"half a video":     {script: "echo film > video.mp4.part; echo 'ERROR: Got error: timed out' >&2; exit 1", reason: importer.Unreachable, retry: true},
		"blocked":          {script: "echo 'ERROR: [TikTok] 1: Unable to extract webpage video data' >&2; exit 1", reason: importer.Blocked, retry: true},
		"pictures only":    {script: "echo 'ERROR: [TikTok] 1: Requested format is not available. Use --list-formats' >&2; exit 1", reason: importer.NoVideo},
		"no video":         {script: "echo 'ERROR: [Instagram] X: There is no video in this post' >&2; exit 1", reason: importer.NoVideo},
		"too long":         {script: "echo '[download] x does not pass filter (duration <=? 1200), skipping ..'", reason: importer.VideoLong},
		"too large":        {script: "echo '[download] File is larger than max-filesize (300000000 bytes > 209715200 bytes). Aborting.'", reason: importer.VideoLarge},
		"login":            {script: "echo 'ERROR: [TikTok] 1: This post may not be comfortable for some audiences. Log in for access.' >&2; exit 1", reason: importer.Login},
		"a trap":           {script: "ln -s " + secret + " video.mp4", reason: importer.Blocked, retry: true},
	} {
		t.Run(name, func(t *testing.T) {
			got := ""
			err := fake(t, c.script).Video(context.Background(), post, func(r io.Reader) error {
				data, err := io.ReadAll(r)
				got = string(data)
				return err
			})
			why, retry := reason(err)
			if got != c.got || why != c.reason || retry != c.retry || (err != nil) != (c.reason != "") {
				t.Errorf("got %q, %s %v (%v)", got, why, retry, err)
			}
		})
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := fake(t, "echo film > video.mp4").Video(ctx, post, func(io.Reader) error { return nil }); err == nil {
		t.Error("went on after the app was stopped")
	}
}

// TestOutputLimit: whatever yt-dlp says, only the beginning is kept.
func TestOutputLimit(t *testing.T) {
	out := &limited{max: 1000}
	cmd := exec.Command("sh", "-c", "head -c 5000000 /dev/zero")
	cmd.Stdout = out
	if err := cmd.Run(); err != nil || out.buf.Len() != 1000 {
		t.Errorf("kept %d bytes, want 1000 (%v)", out.buf.Len(), err)
	}
}

func TestCleanTemp(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for name, age := range map[string]time.Duration{tempName + "old": 2 * time.Hour, "other": 2 * time.Hour} {
		dir := filepath.Join(os.TempDir(), name)
		if err := os.MkdirAll(filepath.Join(dir, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, time.Time{}, time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	CleanTemp(quiet())
	if left, _ := os.ReadDir(os.TempDir()); len(left) != 1 || left[0].Name() != "other" {
		t.Errorf("left %v", left)
	}
}

// TestCheckKey: what counts is the file itself, not where a link to it is.
func TestCheckKey(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir()) // on a Mac it is behind a link
	if err != nil {
		t.Fatal(err)
	}
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, folder := range []string{"open", "private/live/dogear", "private/archive/dogear", "private/tls/..2026"} {
		if err := os.MkdirAll(at(folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"open/key.pem", "private/archive/dogear/privkey1.pem", "private/tls/..2026/tls.key"} {
		if err := os.WriteFile(at(name), []byte("key"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{
		"private/leads-out":               at("open"),
		"private/live/dogear/privkey.pem": "../../archive/dogear/privkey1.pem", // certbot
		"private/tls/..data":              "..2026",                            // Kubernetes
		"private/tls/tls.key":             "..data/tls.key",
	} {
		if err := os.Symlink(to, at(link)); err != nil {
			t.Fatal(err)
		}
	}
	// As yt-dlp's user: nothing inside "private".
	canRead := func(file string) bool { return !strings.HasPrefix(file, at("private")) }
	for name, want := range map[string]string{
		"private/archive/dogear/privkey1.pem": "",
		"private/live/dogear/privkey.pem":     "",
		"private/tls/tls.key":                 "",
		"open/key.pem":                        "yt-dlp could read the private key " + at("open/key.pem") + ". ",
		"private/leads-out/key.pem":           "(a link to " + at("open/key.pem") + ")",
		"private/missing.pem":                 "finding the private key",
	} {
		err := checkKey(at(name), canRead)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
	}
}
