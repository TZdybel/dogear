// Package social reads the descriptions of TikTok and Instagram posts with
// yt-dlp, a separate program. The video itself is not downloaded.
package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/importer"
)

const (
	timeout   = 90 * time.Second
	maxOutput = 8 << 20
)

// Web follows short links.
type Web interface {
	Follow(ctx context.Context, link string, final func(string) bool) (string, error)
}

// Reader reads posts.
type Reader struct {
	web     Web
	program string // yt-dlp
}

// New returns a reader that uses the yt-dlp on the PATH.
func New(web Web) *Reader { return &Reader{web: web, program: "yt-dlp"} }

var (
	tiktokPost    = regexp.MustCompile(`^/(?:@([\w.-]*)/(?:video|photo)|v|embed(?:/v2)?)/(\d{5,25})(?:\.html)?/?$`)
	instagramPost = regexp.MustCompile(`^/(?:[\w.]+/)?(?:p|reel|reels|tv)/([\w-]{5,40})/?$`)
)

// address returns the one address of a post, whichever way it was shared.
// Only such addresses are ever given to yt-dlp.
func address(link string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Port() != "" {
		return "", false
	}
	switch strings.ToLower(u.Hostname()) {
	case "tiktok.com", "www.tiktok.com", "m.tiktok.com":
		if m := tiktokPost.FindStringSubmatch(u.Path); m != nil {
			return "https://www.tiktok.com/@" + m[1] + "/video/" + m[2], true
		}
	case "instagram.com", "www.instagram.com", "m.instagram.com":
		// The code in /share/reel/… is another one: such links are followed.
		if m := instagramPost.FindStringSubmatch(u.Path); m != nil && !strings.HasPrefix(u.Path, "/share/") {
			return "https://www.instagram.com/p/" + m[1] + "/", true
		}
	}
	return "", false
}

// Resolve returns the post's own address for a short link.
func (r *Reader) Resolve(ctx context.Context, link string) (string, error) {
	if at, ok := address(link); ok {
		return at, nil
	}
	reached, err := r.web.Follow(ctx, link, func(l string) bool { _, ok := address(l); return ok })
	if err != nil {
		if errors.Is(err, fetch.ErrForbiddenAddress) {
			return "", &importer.Problem{Reason: importer.Forbidden, Err: err}
		}
		return "", &importer.Problem{Reason: importer.Unreachable, Retry: true, Err: err}
	}
	at, ok := address(reached)
	if !ok {
		// Short links of deleted posts lead to the front page.
		return "", &importer.Problem{Reason: importer.Gone, Err: errors.New("the link does not lead to a post")}
	}
	return at, nil
}

// Read returns the description and cover of a post. link must come from
// Resolve.
func (r *Reader) Read(ctx context.Context, link string) (*importer.Post, error) {
	link, ok := address(link)
	if !ok {
		return nil, &importer.Problem{Reason: importer.NotPage, Err: errors.New("not a post")}
	}
	home, err := os.MkdirTemp("", "dogear-ytdlp-")
	if err != nil {
		return nil, &importer.Problem{Reason: importer.Internal, Err: err}
	}
	defer func() { _ = os.RemoveAll(home) }()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// No shell. The address was put together by us, from a checked number.
	cmd := exec.CommandContext(ctx, "nice", "-n", "10", r.program, //nolint:gosec // see above
		"--ignore-config", "--no-plugin-dirs", "--no-cache-dir", "--no-update",
		"--use-extractors", "TikTok,Instagram", // never the one for any website
		"--no-playlist", "--skip-download", "--ignore-no-formats-error",
		"--socket-timeout", "20", "--retries", "2", "--extractor-retries", "1",
		"--dump-single-json", "--", link)
	// Our own environment holds secrets that yt-dlp must not see.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home, "LANG=C.UTF-8"}
	cmd.Dir = home
	out, said := &limited{max: maxOutput}, &limited{max: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, said
	// Stop everything it started as well.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second

	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || ctx.Err() == nil && said.String() == "" {
			return nil, &importer.Problem{Reason: importer.Internal, Err: err}
		}
		return nil, explain(said.String(), ctx.Err())
	}
	return parse(out.Bytes())
}

// info is the part of yt-dlp's answer that matters here.
type info struct {
	Description string `json:"description"`
	Uploader    string `json:"uploader"`
	Channel     string `json:"channel"`
	Thumbnail   string `json:"thumbnail"`
	Entries     []info `json:"entries"` // of a post with several pictures or videos
}

func parse(data []byte) (*importer.Post, error) {
	var i info
	if err := json.Unmarshal(data, &i); err != nil {
		return nil, &importer.Problem{Reason: importer.Blocked, Retry: true, Err: errors.New("unreadable answer from yt-dlp")}
	}
	p := &importer.Post{Text: i.Description, Author: first(i.Uploader, i.Channel), Image: i.Thumbnail}
	for _, e := range i.Entries {
		p.Text = first(p.Text, e.Description)
		p.Author = first(p.Author, e.Uploader, e.Channel)
		p.Image = first(p.Image, e.Thumbnail)
	}
	p.Title = title(p.Text)
	return p, nil
}

// title is the beginning of the description: what the platforms call the
// title is only that, or "Video by …".
func title(text string) string {
	for line := range strings.Lines(text) {
		words := strings.Fields(line)
		for n, w := range words {
			if strings.HasPrefix(w, "#") {
				words = words[:n]
				break
			}
		}
		if line = strings.Join(words, " "); line == "" {
			continue
		}
		if r := []rune(line); len(r) > 80 {
			cut := string(r[:80])
			if at := strings.LastIndex(cut, " "); at > 40 {
				cut = cut[:at]
			}
			return cut + "…"
		}
		return line
	}
	return ""
}

// reasons finds out from yt-dlp's words why a post can't be read. The first
// that fits wins.
var reasons = []struct {
	said   string
	reason string
	retry  bool
}{
	{"may not be comfortable", importer.Login, false},
	{"account is private", importer.Private, false},
	{"private", importer.Private, false},
	{"rate-limit", importer.Blocked, true},
	{"rate limit", importer.Blocked, true},
	{"ip address is blocked", importer.Blocked, true},
	{"log in", importer.Login, false},
	{"login required", importer.Login, false},
	{"login", importer.Login, false},
	{"age-restricted", importer.Login, false},
	{"http error 404", importer.Gone, false},
	{"not available", importer.Gone, false},
	{"unavailable", importer.Gone, false},
	{"has been removed", importer.Gone, false},
	{"unsupported url", importer.NotPage, false},
	{"no suitable extractor", importer.NotPage, false},
	{"timed out", importer.Unreachable, true},
	{"failed to resolve", importer.Unreachable, true},
}

func explain(said string, ended error) error {
	message := ""
	for line := range strings.Lines(said) {
		if strings.HasPrefix(line, "ERROR:") {
			message = strings.TrimSpace(line)
		}
	}
	if ended != nil {
		return &importer.Problem{Reason: importer.Unreachable, Retry: true, Err: ended}
	}
	low := strings.ToLower(message)
	for _, r := range reasons {
		if strings.Contains(low, r.said) {
			return &importer.Problem{Reason: r.reason, Retry: r.retry, Err: errors.New(clip(message))}
		}
	}
	return &importer.Problem{Reason: importer.Blocked, Retry: true, Err: errors.New(clip(message))}
}

func clip(s string) string {
	if r := []rune(s); len(r) > 300 {
		return string(r[:300])
	}
	return s
}

func first(all ...string) string {
	for _, s := range all {
		if s != "" {
			return s
		}
	}
	return ""
}

// limited keeps only the beginning of what is written to it.
type limited struct {
	bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.Len(); room > 0 {
		l.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
