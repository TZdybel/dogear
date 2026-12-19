// Command ytdlp keeps the yt-dlp in the Dockerfile up to date. It takes only
// releases signed with yt-dlp's key (yt-dlp.asc), and only after three days,
// in which others would have noticed that something is wrong with them.
//
//	go run ./tools/ytdlp            # put the newest such version into the Dockerfile
//	go run ./tools/ytdlp -now       # without the three days
//	go run ./tools/ytdlp -next      # print the app version that comes next
//	go run ./tools/ytdlp -release   # write that version into config.yaml and the changelog
package main

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	repository = "https://github.com/yt-dlp/yt-dlp/releases"
	wait       = 3 * 24 * time.Hour

	dockerfile = "Dockerfile"
	appConfig  = "dogear/config.yaml"
	changelog  = "dogear/CHANGELOG.md"
)

//go:embed yt-dlp.asc
var publicKey []byte

func main() {
	now := flag.Bool("now", false, "don't wait until a release is three days old")
	next := flag.Bool("next", false, "print the next version of the app")
	release := flag.Bool("release", false, "write the next version of the app into its files")
	flag.Parse()
	var err error
	switch {
	case *next:
		err = printNext()
	case *release:
		err = writeRelease()
	default:
		age := wait
		if *now {
			age = 0
		}
		err = run(age)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(age time.Duration) error {
	file, err := os.ReadFile(dockerfile)
	if err != nil {
		return err
	}
	current, err := pinned(string(file))
	if err != nil {
		return err
	}
	data, err := get("https://api.github.com/repos/yt-dlp/yt-dlp/releases?per_page=30")
	if err != nil {
		return err
	}
	version, err := choose(data, current, time.Now().Add(-age))
	if err != nil {
		return err
	}
	if version == "" {
		fmt.Println("yt-dlp", current, "stays: there is nothing newer, or it is not old enough")
		return nil
	}
	sums, err := get(repository + "/download/" + version + "/SHA2-256SUMS")
	if err != nil {
		return err
	}
	signature, err := get(repository + "/download/" + version + "/SHA2-256SUMS.sig")
	if err != nil {
		return err
	}
	if err := verify(sums, signature); err != nil {
		return err
	}
	out, err := update(string(file), version, string(sums))
	if err != nil {
		return err
	}
	fmt.Println("yt-dlp", current, "becomes", version)
	return os.WriteFile(dockerfile, []byte(out), 0o644)
}

func pinned(dockerfile string) (string, error) {
	m := regexp.MustCompile(`(?m)^ARG YTDLP_VERSION=([0-9.]+)$`).FindStringSubmatch(dockerfile)
	if m == nil {
		return "", errors.New("the Dockerfile names no yt-dlp version")
	}
	return m[1], nil
}

// choose returns the newest release that came out before the given time, or
// "" if the current one is just as new.
func choose(releases []byte, current string, before time.Time) (string, error) {
	var all []struct {
		Tag        string    `json:"tag_name"`
		Published  time.Time `json:"published_at"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
	}
	if err := json.Unmarshal(releases, &all); err != nil {
		return "", err
	}
	best := current
	for _, r := range all {
		if r.Draft || r.Prerelease || r.Published.After(before) {
			continue
		}
		if !regexp.MustCompile(`^\d{4}(\.\d{1,6}){2,3}$`).MatchString(r.Tag) {
			return "", fmt.Errorf("unexpected version %q", r.Tag)
		}
		if compare(r.Tag, best) > 0 {
			best = r.Tag
		}
	}
	if best == current {
		return "", nil
	}
	return best, nil
}

// compare orders versions such as 2026.12.6 and 2026.12.12 by their numbers.
func compare(a, b string) int {
	numbers := func(s string) (out []int) {
		for part := range strings.SplitSeq(s, ".") {
			n, _ := strconv.Atoi(part)
			out = append(out, n)
		}
		return out
	}
	return slices.Compare(numbers(a), numbers(b))
}

// verify checks the signature with yt-dlp's key, and no other.
func verify(sums, signature []byte) error {
	home, err := os.MkdirTemp("", "gpg-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(home) }()
	key, signed, sig := filepath.Join(home, "key"), filepath.Join(home, "sums"), filepath.Join(home, "sig")
	if err := errors.Join(os.WriteFile(key, publicKey, 0o600), os.WriteFile(signed, sums, 0o600), os.WriteFile(sig, signature, 0o600)); err != nil {
		return err
	}
	for _, args := range [][]string{{"--import", key}, {"--verify", sig, signed}} {
		cmd := exec.CommandContext(context.Background(), "gpg", append([]string{"--batch", "--no-autostart", "--homedir", home}, args...)...) //nolint:gosec // our own files
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("the checksums are not signed by yt-dlp: %w\n%s", err, out)
		}
	}
	return nil
}

// update replaces the version and both checksums.
func update(dockerfile, version, sums string) (string, error) {
	values := map[string]string{"YTDLP_VERSION": version}
	for line := range strings.Lines(sums) {
		sum, name, _ := strings.Cut(strings.TrimSpace(line), "  ")
		switch name {
		case "yt-dlp_linux.zip":
			values["YTDLP_SHA256_AMD64"] = sum
		case "yt-dlp_linux_aarch64.zip":
			values["YTDLP_SHA256_ARM64"] = sum
		}
	}
	for _, name := range []string{"YTDLP_VERSION", "YTDLP_SHA256_AMD64", "YTDLP_SHA256_ARM64"} {
		value := values[name]
		if value == "" || name != "YTDLP_VERSION" && !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(value) {
			return "", fmt.Errorf("no value for %s", name)
		}
		line := regexp.MustCompile(`(?m)^ARG ` + name + `=.*$`)
		if len(line.FindAllString(dockerfile, -1)) != 1 {
			return "", fmt.Errorf("the Dockerfile must have one line with %s", name)
		}
		dockerfile = line.ReplaceAllString(dockerfile, "ARG "+name+"="+value)
	}
	return dockerfile, nil
}

// ---- The app's own version ----

var appVersion = regexp.MustCompile(`(?m)^version: "(\d+)\.(\d+)\.(\d+)"$`)

// nextVersion is the patch version after the one in config.yaml.
func nextVersion(config string) (string, error) {
	m := appVersion.FindStringSubmatch(config)
	if m == nil {
		return "", errors.New(appConfig + " has no version like \"1.2.3\"")
	}
	patch, err := strconv.Atoi(m[3])
	return m[1] + "." + m[2] + "." + strconv.Itoa(patch+1), err
}

func printNext() error {
	config, err := os.ReadFile(appConfig)
	if err != nil {
		return err
	}
	next, err := nextVersion(string(config))
	if err == nil {
		fmt.Println(next)
	}
	return err
}

func writeRelease() error {
	config, err1 := os.ReadFile(appConfig)
	log, err2 := os.ReadFile(changelog)
	docker, err3 := os.ReadFile(dockerfile)
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	ytdlp, err := pinned(string(docker))
	if err != nil {
		return err
	}
	newConfig, newLog, err := bump(string(config), string(log), ytdlp)
	if err != nil {
		return err
	}
	return cmp.Or(os.WriteFile(appConfig, []byte(newConfig), 0o644), os.WriteFile(changelog, []byte(newLog), 0o644))
}

func bump(config, log, ytdlp string) (newConfig, newLog string, err error) {
	next, err := nextVersion(config)
	if err != nil {
		return "", "", err
	}
	const title = "# Changelog\n\n"
	if !strings.HasPrefix(log, title) || strings.Contains(log, "## "+next+"\n") {
		return "", "", fmt.Errorf("%s does not begin as expected, or has version %s already", changelog, next)
	}
	entry := "## " + next + "\n\n- yt-dlp " + ytdlp + ", so that imports from TikTok and Instagram keep working.\n\n"
	return appVersion.ReplaceAllString(config, `version: "`+next+`"`), title + entry + strings.TrimPrefix(log, title), nil
}

func get(url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
