// Command licenses writes THIRD_PARTY_LICENSES.txt: the licences of everything
// that Dogear is built from. With -check it only tells whether the file is up to
// date. Run it in the root of the repository after changing go.mod.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const output = "THIRD_PARTY_LICENSES.txt"

//go:embed others.txt
var others string

// bundled are files of others in this repository.
var bundled = map[string]string{
	"htmx":                       "web/static/htmx-LICENSE.txt",
	"Figtree (font)":             "web/static/fonts/figtree-OFL.txt",
	"Bricolage Grotesque (font)": "web/static/fonts/bricolage-OFL.txt",
}

// sameAsGo is a module by the authors of Go with the licence of Go itself. Not
// every installation of Go has that file.
const sameAsGo = "golang.org/x/sys"

// platforms are those of the image. Some modules are needed on one only.
var platforms = []string{"amd64", "arm64"}

func main() {
	check := flag.Bool("check", false, "only tell whether the file is up to date")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool) error {
	texts, err := collect()
	if err != nil {
		return err
	}
	want := write(texts)
	if !check {
		return os.WriteFile(output, want, 0o644)
	}
	have, err := os.ReadFile(output)
	if err != nil {
		return err
	}
	if !bytes.Equal(have, want) {
		return errors.New(output + " is out of date: go run ./tools/licenses")
	}
	return nil
}

// text is a licence and what it is for.
type text struct {
	content string
	names   []string
}

// collect finds the licences of the bundled files and of all modules in the
// program. Equal ones are one text.
func collect() ([]*text, error) {
	byContent := map[string]*text{}
	add := func(name, file string) error {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		content := tidy(string(data))
		t := byContent[content]
		if t == nil {
			t = &text{content: content}
			byContent[content] = t
		}
		if !slices.Contains(t.names, name) {
			t.names = append(t.names, name)
		}
		return nil
	}
	for name, file := range bundled {
		if err := add(name, file); err != nil {
			return nil, err
		}
	}
	for _, platform := range platforms {
		list, err := goCommand(platform, "list", "-deps", "-json=Dir,Module", "./cmd/dogear")
		if err != nil {
			return nil, err
		}
		found := map[string]bool{}
		for d := json.NewDecoder(bytes.NewReader(list)); ; {
			var p struct {
				Dir    string
				Module *struct {
					Path, Dir string
					Main      bool
				}
			}
			if err := d.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, err
			}
			if p.Module == nil || p.Module.Main {
				continue
			}
			files, err := licencesAbove(p.Dir, p.Module.Dir)
			if err != nil {
				return nil, err
			}
			found[p.Module.Path] = found[p.Module.Path] || len(files) > 0
			for _, file := range files {
				if err := add(p.Module.Path, file); err != nil {
					return nil, err
				}
				if p.Module.Path == sameAsGo && filepath.Base(file) == "LICENSE" {
					if err := add("Go and its standard library", file); err != nil {
						return nil, err
					}
				}
			}
		}
		for module, ok := range found {
			if !ok {
				return nil, fmt.Errorf("%s has no licence", module)
			}
		}
	}
	var out []*text
	for _, t := range byContent {
		slices.Sort(t.names)
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b *text) int {
		if n := strings.Compare(a.names[0], b.names[0]); n != 0 {
			return n
		}
		return strings.Compare(a.content, b.content)
	})
	return out, nil
}

// goCommand runs go for the image's system.
func goCommand(arch string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(context.Background(), "go", args...)
	cmd.Env = os.Environ()
	if arch != "" {
		cmd.Env = append(cmd.Env, "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0")
	}
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

var licence = regexp.MustCompile(`(?i)^(licen[cs]e|copying|copyright|notice|unlicen[cs]e|patents)([-_.].*)?$`)

// licencesAbove finds the licences in the folder of a package and in all above it,
// up to that of its module. A part of a module can have one of its own.
func licencesAbove(dir, module string) (files []string, err error) {
	for ; ; dir = filepath.Dir(dir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Type().IsRegular() && licence.MatchString(e.Name()) && filepath.Ext(e.Name()) != ".go" {
				files = append(files, filepath.Join(dir, e.Name()))
			}
		}
		if dir == module || len(dir) <= len(module) {
			return files, nil
		}
	}
}

// tidy makes texts comparable that differ only in spaces at the ends of lines.
func tidy(s string) string {
	var out strings.Builder
	for line := range strings.Lines(strings.ReplaceAll(s, "\r\n", "\n")) {
		out.WriteString(strings.TrimRight(line, " \t\n") + "\n")
	}
	return strings.Trim(out.String(), "\n") + "\n"
}

func write(texts []*text) []byte {
	var out bytes.Buffer
	out.WriteString(others)
	line := strings.Repeat("=", 80)
	for _, t := range texts {
		fmt.Fprintf(&out, "\n\n%s\n%s\n%s\n\n%s", line, strings.Join(t.names, "\n"), line, t.content)
	}
	return out.Bytes()
}
