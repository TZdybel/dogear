// Package social reads TikTok and Instagram posts with yt-dlp, a separate
// program: the description, and the video if that is needed. yt-dlp talks to
// strangers all day, so it is kept away from everything that is ours.
package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/importer"
	"github.com/TZdybel/dogear/internal/video"
)

const (
	readTime  = 90 * time.Second
	videoTime = 4 * time.Minute
	maxOutput = 8 << 20
	// maxRead limits what yt-dlp downloads to find the description.
	maxRead = 50 << 20
	// maxLength is the longest video, in seconds.
	maxLength = 20 * 60
	// nobody is the user yt-dlp runs as, if Dogear may choose one. It can't
	// read Dogear's data folder or its environment.
	nobody = 65534
)

// CheckKey returns an error if yt-dlp could read a file with a key in it. Only
// root can ask.
func CheckKey(ctx context.Context, path string) error {
	return checkKey(path, func(file string) bool { return canRead(ctx, file) })
}

// checkKey tries the file that the links in path lead to. A closed folder
// around a link doesn't protect a file that is somewhere else.
func checkKey(path string, canRead func(file string) bool) error {
	file, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("finding the file with a key %s: %w", path, err)
	}
	if !canRead(file) {
		return nil
	}
	if file != filepath.Clean(path) {
		path += " (a link to " + file + ")"
	}
	return fmt.Errorf("yt-dlp could read the key in %s. Mount the folder that holds this file inside /private, which is closed to yt-dlp, such as /private/keys", path)
}

// canRead tries a file as the user that yt-dlp runs as. The image can't rely
// on the file's permissions, because files from outside may be readable for
// everyone.
func canRead(ctx context.Context, path string) bool {
	cmd := exec.CommandContext(ctx, "head", "-c", "1", "--", path) //nolint:gosec // no shell, and the path is from the settings
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobody, Gid: nobody}}
	return cmd.Run() == nil
}

// Web follows short links, and lets yt-dlp reach public addresses only.
type Web interface {
	Follow(ctx context.Context, link string, final func(string) bool) (string, error)
	Proxy(ctx context.Context, limit int64) (*fetch.Proxy, error)
}

// tempName begins the names of the folders that yt-dlp works in.
const tempName = "dogear-ytdlp-"

// CleanTemp deletes what a crash left of downloads. In the image nobody else
// uses the folder; elsewhere another Dogear could be running.
func CleanTemp(logger *slog.Logger) {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), tempName+"*"))
	for _, dir := range old {
		info, err := os.Lstat(dir)
		if err != nil || os.Geteuid() != 0 && time.Since(info.ModTime()) < time.Hour {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			logger.Warn("deleting an old download", "err", err)
		}
	}
}

// Reader reads posts.
type Reader struct {
	web     Web
	logger  *slog.Logger
	program string // yt-dlp
}

// New returns a reader that uses the yt-dlp on the PATH.
func New(web Web, logger *slog.Logger) *Reader {
	return &Reader{web: web, logger: logger, program: "yt-dlp"}
}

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
	run, err := r.run(ctx, link, readTime, maxRead, "--skip-download", "--ignore-no-formats-error", "--no-playlist", "--dump-single-json")
	if err != nil {
		return nil, err
	}
	defer run.close()
	if run.err != nil {
		return nil, run.explain()
	}
	return parse(run.out.buf.Bytes())
}

// Video downloads the video of a post and hands it to save. A video in which
// picture and sound already are in one file needs no other program.
func (r *Reader) Video(ctx context.Context, link string, save func(io.Reader) error) error {
	run, err := r.run(ctx, link, videoTime, video.Limit,
		"--format", "b[width<=720]/b/bv*[width<=720]/bv*", "--fixup", "never",
		"--match-filters", "duration <=? "+strconv.Itoa(maxLength), "--max-filesize", strconv.Itoa(video.Limit),
		// Of a post with several pictures and videos, the first video.
		"--no-playlist", "--playlist-items", "1:10", "--ignore-errors", "--max-downloads", "1",
		"--no-progress", "--output", "video.%(ext)s")
	if err != nil {
		return err
	}
	defer run.close()
	// Anything could be in the folder now. A root can't be left through a
	// link, and only an ordinary file is opened.
	root, err := os.OpenRoot(run.home)
	if err != nil {
		return &importer.Problem{Reason: importer.Internal, Err: err}
	}
	defer func() { _ = root.Close() }()
	name := ""
	entries, _ := os.ReadDir(run.home)
	for _, e := range entries { // an unfinished download ends with ".part"
		if strings.HasPrefix(e.Name(), "video.") && !strings.Contains(e.Name(), ".part") && e.Type().IsRegular() {
			name = e.Name()
		}
	}
	if name == "" || run.ended != nil {
		return run.explain()
	}
	file, err := root.Open(name)
	if err != nil {
		return &importer.Problem{Reason: importer.Internal, Err: err}
	}
	defer func() { _ = file.Close() }()
	return save(file)
}

// finished is what yt-dlp left behind.
type finished struct {
	home     string // its folder; close deletes it
	out      *limited
	said     *limited
	err      error // how it ended
	ended    error // it was stopped from outside, or took too long
	tooLarge bool  // it was stopped because it downloaded too much
}

func (f *finished) close() { _ = os.RemoveAll(f.home) }

// run starts yt-dlp for one post and waits for it.
func (r *Reader) run(ctx context.Context, link string, limit time.Duration, size int64, options ...string) (*finished, error) {
	link, ok := address(link)
	if !ok {
		return nil, &importer.Problem{Reason: importer.NotPage, Err: errors.New("not a post")}
	}
	internal := func(err error) error { return &importer.Problem{Reason: importer.Internal, Err: err} }
	home, err := os.MkdirTemp("", tempName)
	if err != nil {
		return nil, internal(err)
	}
	f := &finished{home: home, out: &limited{max: maxOutput}, said: &limited{max: 64 << 10}}
	proxy, err := r.web.Proxy(ctx, size)
	if err != nil {
		f.close()
		return nil, internal(err)
	}
	defer proxy.Close()

	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	args := append([]string{
		"-n", "10", r.program,
		"--ignore-config", "--no-plugin-dirs", "--no-cache-dir", "--no-update",
		"--use-extractors", "TikTok,Instagram", // never the one for any website
		"--proxy", proxy.URL,
		"--socket-timeout", "20", "--retries", "2", "--extractor-retries", "1",
	}, options...)
	// No shell. The address was put together by us, from a checked number.
	cmd := exec.CommandContext(ctx, "nice", append(args, "--", link)...) //nolint:gosec // see above
	// Our own environment holds secrets that yt-dlp must not see.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home, "LANG=C.UTF-8"}
	cmd.Dir = home
	cmd.Stdout, cmd.Stderr = f.out, f.said
	// A group of its own, to stop everything it started as well.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if os.Geteuid() == 0 { // in the image
		if err := os.Chown(home, nobody, nobody); err != nil {
			f.close()
			return nil, internal(err)
		}
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: nobody, Gid: nobody}
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second

	started := time.Now()
	f.err = cmd.Run()
	f.ended, f.tooLarge = ctx.Err(), proxy.TooLarge()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // whatever it left running
	}
	if cmd.ProcessState == nil { // it did not even start
		f.close()
		return nil, internal(f.err)
	}
	if use, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
		memory := int64(use.Maxrss) //nolint:unconvert // the type differs between systems
		if runtime.GOOS == "linux" {
			memory <<= 10 // in kilobytes there
		}
		r.logger.Info("yt-dlp finished", "took", time.Since(started).Round(time.Millisecond), "memory_mb", memory>>20, "exit", cmd.ProcessState.ExitCode())
	}
	if proxy.Refused() {
		r.logger.Warn("yt-dlp asked for an address that is not allowed")
	}
	return f, nil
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
	{"no video in this post", importer.NoVideo, false},
	{"no video formats", importer.NoVideo, false},
	{"requested format is not available", importer.NoVideo, false}, // a post with pictures and music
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

// explain turns yt-dlp's words into a Problem.
func (f *finished) explain() error {
	message := ""
	for line := range strings.Lines(f.said.String()) {
		if strings.HasPrefix(line, "ERROR:") {
			message = strings.TrimSpace(line)
		}
	}
	said := f.out.String()
	switch {
	case f.tooLarge, strings.Contains(said, "larger than max-filesize"):
		return &importer.Problem{Reason: importer.VideoLarge, Err: errors.New("more than the limit")}
	case f.ended != nil:
		return &importer.Problem{Reason: importer.Unreachable, Retry: true, Err: f.ended}
	case strings.Contains(said, "does not pass filter"):
		return &importer.Problem{Reason: importer.VideoLong, Err: errors.New("longer than the limit")}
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

// limited keeps only the beginning of what is written to it. The buffer is a
// field and not embedded: its ReadFrom would go around the limit.
type limited struct {
	buf bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (l *limited) String() string { return l.buf.String() }
