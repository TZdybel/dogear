package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// The Content-Security-Policy blocks styles in attributes, and browsers only say so
// in the console: the page would just look wrong.
func TestNoStyleAttributes(t *testing.T) {
	names, err := fs.Glob(Templates, "templates/*.html")
	if err != nil || len(names) == 0 {
		t.Fatalf("templates: %v, %v", names, err)
	}
	style := regexp.MustCompile(`(?i)[\s"']style\s*=|<style`)
	for _, name := range names {
		text, err := fs.ReadFile(Templates, name)
		if err != nil {
			t.Fatal(err)
		}
		if at := style.FindIndex(text); at != nil {
			t.Errorf("%s has a style: …%s…", name, text[max(0, at[0]-40):min(len(text), at[1]+40)])
		}
	}
}
