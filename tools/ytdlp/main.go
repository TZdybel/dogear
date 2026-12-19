// Command ytdlp writes the newest yt-dlp version and its checksums into the
// Dockerfile: go run ./tools/ytdlp
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
)

const repository = "https://github.com/yt-dlp/yt-dlp/releases"

func main() {
	if err := run("Dockerfile"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path string) error {
	var latest struct {
		Tag string `json:"tag_name"`
	}
	data, err := get("https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &latest); err != nil {
		return err
	}
	if !regexp.MustCompile(`^[0-9.]+$`).MatchString(latest.Tag) {
		return fmt.Errorf("unexpected version %q", latest.Tag)
	}
	sums, err := get(repository + "/download/" + latest.Tag + "/SHA2-256SUMS")
	if err != nil {
		return err
	}
	file, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := update(string(file), latest.Tag, string(sums))
	if err != nil {
		return err
	}
	if out == string(file) {
		fmt.Println("yt-dlp", latest.Tag, "is already the newest")
		return nil
	}
	fmt.Println("yt-dlp is now", latest.Tag)
	return os.WriteFile(path, []byte(out), 0o644)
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
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}
