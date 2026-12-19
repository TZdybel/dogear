package main

import (
	"os"
	"strings"
	"testing"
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
